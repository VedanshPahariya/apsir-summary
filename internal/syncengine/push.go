package syncengine

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/store"
)

// pushTypes go through POST /sync/push (BE's LWW mutation handlers).
var pushTypes = map[string]bool{"tournaments": true, "grounds": true, "umpires": true, "referees": true, "scorers": true,
	"players": true, "player_bowling_types": true, "teams": true, "team_players": true}

// MatchTypes are flushed through REST (matchflush.go).
var MatchTypes = map[string]bool{"matches": true, "match_squads": true, "innings": true, "batting_entries": true,
	"batting_milestones": true, "bowling_entries": true, "fall_of_wickets": true, "innings_milestones": true, "innings_overs": true}

func sqlIn(m map[string]bool) string {
	parts := make([]string, 0, len(m))
	for k := range m {
		parts = append(parts, "'"+k+"'")
	}
	return strings.Join(parts, ",")
}

// pushAll sends batches until nothing is eligible (desktop §7.3–7.4).
func (e *Engine) pushAll(ctx context.Context) error {
	for range 1000 {
		sent, err := e.pushOnce(ctx)
		if err != nil {
			return inPhase("push", err)
		}
		if !sent {
			return nil
		}
	}
	return nil
}

type frozen struct {
	batchID string
	body    []byte
	ids     []string
}

// pushOnce resends an in-flight batch or freezes and sends a new one.
func (e *Engine) pushOnce(ctx context.Context) (bool, error) {
	b, err := e.inFlight(ctx)
	if err != nil {
		return false, err
	}
	if b == nil {
		if b, err = e.freeze(ctx); err != nil || b == nil {
			return false, err
		}
	}
	_ = e.cfg.DB.Write(ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE push_batches SET attempts = attempts + 1, last_attempt_at = ? WHERE batch_id = ?", now(), b.batchID)
		return err
	})
	results, _, err := e.cfg.API.Push(ctx, b.body)
	if err != nil {
		ae := apiclient.AsAPI(err)
		switch {
		case ae == nil:
			return false, err // transport: the batch stays in flight, resent next cycle
		case ae.Status == 400 || ae.Status == 413 || ae.Code == "CLIENT_UPGRADE_REQUIRED":
			// Certainly not processed: rebuild later under a new batch id.
			if uerr := e.unfreeze(ctx, b, ""); uerr != nil {
				return false, uerr
			}
			return false, err
		case ae.Status == 422:
			// The batch shape was refused: show it, never loop on it.
			return false, e.rejectBatch(ctx, b, ae)
		}
		return false, err
	}
	if err := e.stampPush(ctx); err != nil {
		return false, err
	}
	return true, e.applyResults(ctx, b, results)
}

// stampPush records when a push last succeeded (sync_state.last_push_at),
// for the Sync & data diagnostics.
func (e *Engine) stampPush(ctx context.Context) error {
	return e.cfg.DB.Write(ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE sync_state SET last_push_at = ? WHERE id = 1", now())
		return err
	})
}

func (e *Engine) inFlight(ctx context.Context) (*frozen, error) {
	var b frozen
	var ids string
	err := e.cfg.DB.Reader().QueryRowContext(ctx, "SELECT batch_id, body, mutation_ids FROM push_batches WHERE status = 'in_flight'").Scan(&b.batchID, &b.body, &ids)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(ids), &b.ids)
	return &b, nil
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000000Z") }

// freeze picks eligible mutations and freezes them in one transaction.
func (e *Engine) freeze(ctx context.Context) (*frozen, error) {
	var out *frozen
	err := e.commit(ctx, func(a *applier) error {
		rows, err := a.tx.QueryContext(ctx, fmt.Sprintf(`SELECT mutation_id, resource_type, resource_id, op, fields, client_changed_at, status,
			coalesce(next_attempt_at, '') FROM outbox WHERE status IN ('pending', 'in_flight', 'deferred', 'conflict_queued')
			AND resource_type IN (%s) ORDER BY seq`, sqlIn(pushTypes)))
		if err != nil {
			return err
		}
		type cand struct {
			id, typ, rid, op, changed, status, next string
			fields                                  sql.NullString
		}
		var all []cand
		for rows.Next() {
			var c cand
			if err := rows.Scan(&c.id, &c.typ, &c.rid, &c.op, &c.fields, &c.changed, &c.status, &c.next); err != nil {
				rows.Close()
				return err
			}
			all = append(all, c)
		}
		rows.Close()
		seen := map[string]bool{}
		inBatch := map[string]bool{}
		nowS := now()
		var muts []apiclient.PushMutation
		var ids []string
		type ref struct{ typ, id string }
		var touched []ref
		size := 0
		markSent := func(mid string, base *int64) error {
			_, err := a.tx.ExecContext(ctx, `UPDATE outbox SET base_version = ?, status = 'in_flight', first_sent_at = coalesce(first_sent_at, ?),
				last_attempt_at = ?, attempts = attempts + 1, updated_at = ? WHERE mutation_id = ?`, base, nowS, nowS, nowS, mid)
			return err
		}
		for _, c := range all {
			eligible := c.status == "pending" || (c.status == "deferred" && c.next <= nowS)
			// BE has no push handler that accepts player_bowling_types from
			// the desktop flow: the list travels as the player's
			// bowling_type_ids (CreatePlayerAction / UpdatePlayerAction).
			typ, rid, op := c.typ, c.rid, c.op
			if c.typ == "player_bowling_types" {
				pid := pbtPlayer(ctx, a.tx, c.rid, c.fields)
				if pid == "" {
					continue
				}
				typ, rid, op = "players", pid, "update"
				if inBatch["players:"+pid] {
					if eligible { // folded into the player's mutation in this batch
						if err := markSent(c.id, nil); err != nil {
							return err
						}
						ids = append(ids, c.id)
						touched = append(touched, ref{c.typ, c.rid})
					}
					continue
				}
			}
			key := typ + ":" + rid
			if seen[key] {
				continue // one mutation per record, after earlier ones resolve
			}
			seen[key] = true
			if !eligible {
				continue
			}
			var base *int64
			if op != "create" {
				var v int64
				if err := a.tx.QueryRowContext(ctx, fmt.Sprintf("SELECT version FROM %q WHERE id = ?", typ), rid).Scan(&v); err == nil && v > 0 {
					base = &v
				}
			}
			m := apiclient.PushMutation{MutationID: c.id, Type: typ, ID: rid, Op: op, BaseVersion: base, ClientChangedAt: c.changed}
			if c.typ == "player_bowling_types" {
				m.Fields = map[string]any{}
			} else if c.fields.Valid && c.op != "delete" {
				_ = json.Unmarshal([]byte(c.fields.String), &m.Fields)
			}
			if typ == "players" && op != "delete" && (op == "create" || c.typ == "player_bowling_types") {
				list, err := bowlingTypeIDs(ctx, a.tx, rid)
				if err != nil {
					return err
				}
				if m.Fields == nil {
					m.Fields = map[string]any{}
				}
				m.Fields["bowling_type_ids"] = list
			}
			b, _ := json.Marshal(m)
			if len(muts) > 0 && (len(muts) >= e.cfg.PushMax || size+len(b) > e.cfg.PushMaxBytes) {
				break
			}
			size += len(b)
			muts = append(muts, m)
			ids = append(ids, c.id)
			inBatch[key] = true
			touched = append(touched, ref{c.typ, c.rid})
			if err := markSent(c.id, base); err != nil {
				return err
			}
		}
		if len(muts) == 0 {
			return nil
		}
		batchID := uuid.Must(uuid.NewV7()).String()
		body, err := json.Marshal(apiclient.PushBody{BatchID: batchID, SchemaVersion: e.cfg.SchemaVersion, Mutations: muts})
		if err != nil {
			return err
		}
		for _, mid := range ids {
			if _, err := a.tx.ExecContext(ctx, "UPDATE outbox SET batch_id = ? WHERE mutation_id = ?", batchID, mid); err != nil {
				return err
			}
		}
		for _, t := range touched {
			if err := a.refreshState(t.typ, t.id); err != nil {
				return err
			}
		}
		idsJSON, _ := json.Marshal(ids)
		sum := sha256.Sum256(body)
		if _, err := a.tx.ExecContext(ctx, `INSERT INTO push_batches (batch_id, mutation_ids, body, body_sha256, status, created_at)
			VALUES (?, ?, ?, ?, 'in_flight', ?)`, batchID, string(idsJSON), body, hex.EncodeToString(sum[:]), nowS); err != nil {
			return err
		}
		out = &frozen{batchID: batchID, body: body, ids: ids}
		return nil
	})
	return out, err
}

// unfreeze puts a batch's mutations back to pending (never processed).
func (e *Engine) unfreeze(ctx context.Context, b *frozen, code string) error {
	return e.commit(ctx, func(a *applier) error {
		for _, id := range b.ids {
			var typ, rid string
			if err := a.tx.QueryRowContext(ctx, "SELECT resource_type, resource_id FROM outbox WHERE mutation_id = ?", id).Scan(&typ, &rid); err != nil {
				continue
			}
			if _, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = 'pending', batch_id = NULL, error_code = nullif(?, ''), updated_at = ?
				WHERE mutation_id = ? AND status = 'in_flight'`, code, now(), id); err != nil {
				return err
			}
			if err := a.refreshState(typ, rid); err != nil {
				return err
			}
		}
		_, err := a.tx.ExecContext(ctx, "DELETE FROM push_batches WHERE batch_id = ?", b.batchID)
		return err
	})
}

func (e *Engine) rejectBatch(ctx context.Context, b *frozen, ae *apiclient.APIError) error {
	det, _ := json.Marshal(ae.Details)
	return e.commit(ctx, func(a *applier) error {
		for _, id := range b.ids {
			var typ, rid string
			if err := a.tx.QueryRowContext(ctx, "SELECT resource_type, resource_id FROM outbox WHERE mutation_id = ?", id).Scan(&typ, &rid); err != nil {
				continue
			}
			if _, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = 'rejected', error_code = ?, error_details = ?, updated_at = ? WHERE mutation_id = ?`,
				ae.Code, string(det), now(), id); err != nil {
				return err
			}
			if err := a.setState(typ, rid, "rejected"); err != nil {
				return err
			}
		}
		_, err := a.tx.ExecContext(ctx, "UPDATE push_batches SET status = 'completed', completed_at = ? WHERE batch_id = ?", now(), b.batchID)
		return err
	})
}

// applyResults applies every result of one response in one transaction
// (desktop §7.4), then completes the batch.
func (e *Engine) applyResults(ctx context.Context, b *frozen, results []apiclient.PushResult) error {
	byID := map[string]apiclient.PushResult{}
	for _, r := range results {
		byID[r.MutationID] = r
	}
	queued := false
	err := e.commit(ctx, func(a *applier) error {
		for _, mid := range b.ids {
			var typ, rid, op string
			if err := a.tx.QueryRowContext(ctx, "SELECT resource_type, resource_id, op FROM outbox WHERE mutation_id = ?", mid).Scan(&typ, &rid, &op); err != nil {
				continue
			}
			r, ok := byID[mid]
			if typ == "player_bowling_types" {
				pid := pbtPlayer(ctx, a.tx, rid, sql.NullString{})
				if !ok && pid != "" { // folded: take the player's result
					for _, other := range b.ids {
						var ot, orid string
						if err := a.tx.QueryRowContext(ctx, "SELECT resource_type, resource_id FROM outbox WHERE mutation_id = ?", other).Scan(&ot, &orid); err == nil &&
							ot == "players" && orid == pid {
							if pr, found := byID[other]; found {
								r = apiclient.PushResult{MutationID: mid, Status: pr.Status, ErrorCode: pr.ErrorCode, Message: pr.Message, Details: pr.Details, Errors: pr.Errors}
								ok = true
							}
						}
					}
				}
				if ok && pid != "" {
					if err := e.applyResult(a, mid, "players", pid, "update", r); err != nil {
						return fmt.Errorf("result %s: %w", mid, err)
					}
					if err := a.refreshState(typ, rid); err != nil {
						return err
					}
					continue
				}
			}
			if !ok {
				if _, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = 'pending', batch_id = NULL WHERE mutation_id = ?`, mid); err != nil {
					return err
				}
				if err := a.refreshState(typ, rid); err != nil {
					return err
				}
				continue
			}
			if r.Status == "conflict_queued" {
				queued = true
			}
			if err := e.applyResult(a, mid, typ, rid, op, r); err != nil {
				return fmt.Errorf("result %s: %w", mid, err)
			}
		}
		_, err := a.tx.ExecContext(ctx, "UPDATE push_batches SET status = 'completed', completed_at = ? WHERE batch_id = ?", now(), b.batchID)
		return err
	})
	if queued {
		e.mu.Lock()
		e.needStatus = true
		e.mu.Unlock()
	}
	return err
}

func (e *Engine) applyResult(a *applier, mid, typ, rid, op string, r apiclient.PushResult) error {
	ctx := a.ctx
	setStatus := func(status, code string, details any) error {
		var det any
		if details != nil {
			b, _ := json.Marshal(details)
			det = string(b)
		}
		res, _ := json.Marshal(r)
		_, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = ?, error_code = nullif(?, ''), error_details = ?, result = ?,
			resulting_version = ?, updated_at = ? WHERE mutation_id = ?`, status, code, det, string(res), r.ResultingVersion, now(), mid)
		return err
	}
	switch r.Status {
	case "applied", "merged":
		if err := setStatus(r.Status, "", nil); err != nil {
			return err
		}
		if op == "delete" {
			if ok, _ := a.exists(typ, rid); ok {
				return a.remove(typ, rid, "delete")
			}
			return nil
		}
		if r.Record != nil {
			rec := r.Record
			if _, ok := rec["id"]; !ok {
				rec["id"] = rid
			}
			if r.ResultingVersion != nil {
				rec["version"] = float64(*r.ResultingVersion)
			}
			if err := a.upsert(typ, rec); err != nil && !errors.Is(err, errDirtyClash) {
				return err
			}
		} else if r.ResultingVersion != nil {
			if _, err := a.tx.ExecContext(ctx, fmt.Sprintf("UPDATE %q SET version = ? WHERE id = ?", typ), *r.ResultingVersion, rid); err != nil {
				return err
			}
		}
		return a.refreshState(typ, rid)
	case "conflict_queued":
		if err := setStatus("conflict_queued", "", nil); err != nil {
			return err
		}
		return a.setState(typ, rid, "conflict")
	case "deferred":
		var attempts int
		_ = a.tx.QueryRowContext(ctx, "SELECT attempts FROM outbox WHERE mutation_id = ?", mid).Scan(&attempts)
		wait := time.Duration(1<<min(attempts, 8)) * 30 * time.Second
		if _, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = 'deferred', batch_id = NULL, error_code = ?, next_attempt_at = ?, updated_at = ?
			WHERE mutation_id = ?`, codeOr(r.ErrorCode, "DEPENDENCY_MISSING"), time.Now().UTC().Add(wait).Format("2006-01-02T15:04:05.000000Z"), now(), mid); err != nil {
			return err
		}
		return a.refreshState(typ, rid)
	case "rejected":
		if op == "delete" && r.ErrorCode == "RESOURCE_IN_USE" {
			// The referencing row (e.g. a match) is deleted by the match
			// flush later in this same cycle, after this push batch. Defer
			// and retry next cycle instead of terminally rejecting. The
			// retry MUST mint a new mutation id: the server replays the
			// stored result for a known mutation id (idempotency), so the
			// same id would replay this rejection forever.
			var attempts int
			_ = a.tx.QueryRowContext(ctx, "SELECT attempts FROM outbox WHERE mutation_id = ?", mid).Scan(&attempts)
			wait := time.Duration(1<<min(attempts, 2)) * 30 * time.Second
			if _, err := a.tx.ExecContext(ctx, `UPDATE outbox SET mutation_id = ?, status = 'deferred', batch_id = NULL, error_code = ?, next_attempt_at = ?, updated_at = ?
				WHERE mutation_id = ?`, uuid.Must(uuid.NewV7()).String(), r.ErrorCode, time.Now().UTC().Add(wait).Format("2006-01-02T15:04:05.000000Z"), now(), mid); err != nil {
				return err
			}
			return a.refreshState(typ, rid)
		}
		details := map[string]any{"message": r.Message}
		if len(r.Details) > 0 {
			var d any
			_ = json.Unmarshal(r.Details, &d)
			details["details"] = d
		}
		if len(r.Errors) > 0 {
			details["errors"] = r.Errors
		}
		if err := setStatus("rejected", r.ErrorCode, details); err != nil {
			return err
		}
		switch r.ErrorCode {
		case "RECORD_DELETED":
			a.notices = append(a.notices, typ+" "+rid)
			return a.remove(typ, rid, "delete")
		case "STALE_DELETE":
			if r.Record != nil {
				r.Record["id"] = rid
				if err := a.upsert(typ, r.Record); err != nil && !errors.Is(err, errDirtyClash) {
					return err
				}
			}
			return a.refreshState(typ, rid)
		case "FORBIDDEN":
			if err := a.restoreShadow(typ, rid); err != nil {
				return err
			}
			if ok, _ := a.exists(typ, rid); ok && scopedRoots[typ] {
				_, err := a.tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %q SET l_access_level = 'view', l_access_reason = 'dependency' WHERE id = ?`, typ), rid)
				return err
			}
			return nil
		}
		return a.setState(typ, rid, "rejected")
	}
	e.cfg.Log.Warn("push: unknown result status", "status", r.Status)
	return nil
}

func codeOr(c, d string) string {
	if c == "" {
		return d
	}
	return c
}

// ── user actions on failed changes (desktop §7.4) ──────────────────────

// Discard drops a rejected (or access-removed) change and restores the
// last server state; a rejected create removes the local row and cancels
// its unsent children.
func (e *Engine) Discard(ctx context.Context, mutationID string) error {
	return e.commit(ctx, func(a *applier) error {
		var typ, rid, rootID, status string
		if err := a.tx.QueryRowContext(ctx, "SELECT resource_type, resource_id, root_id, status FROM outbox WHERE mutation_id = ?", mutationID).
			Scan(&typ, &rid, &rootID, &status); err != nil {
			return err
		}
		if status != "rejected" && status != "access_removed" && status != "conflict_queued" {
			return errf("only failed changes can be discarded")
		}
		if _, err := a.tx.ExecContext(ctx, "UPDATE outbox SET status = 'cancelled', error_code = 'DISCARDED', updated_at = ? WHERE mutation_id = ?", now(), mutationID); err != nil {
			return err
		}
		if ok, _ := a.exists(typ, rid); !ok {
			return nil
		}
		var newer int
		_ = a.tx.QueryRowContext(ctx, `SELECT count(*) FROM outbox WHERE resource_type = ? AND resource_id = ? AND status IN ('pending','in_flight','deferred')`, typ, rid).Scan(&newer)
		if newer > 0 {
			return nil
		}
		if err := a.restoreShadow(typ, rid); err != nil {
			return err
		}
		// Children of a removed create can never be sent.
		if ok, _ := a.exists(typ, rid); !ok {
			_, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = 'cancelled', error_code = 'PARENT_CANCELLED', updated_at = ?
				WHERE root_id = ? AND status IN ('pending', 'deferred', 'rejected')`, now(), rid)
			return err
		}
		return nil
	})
}

// FixAndResend queues the row's current values again under a new mutation
// id (LWW types) or retries the match flush (match aggregate).
func (e *Engine) FixAndResend(ctx context.Context, mutationID string) error {
	return e.commit(ctx, func(a *applier) error {
		var typ, rid, rootType, rootID, op, status string
		if err := a.tx.QueryRowContext(ctx, "SELECT resource_type, resource_id, root_type, root_id, op, status FROM outbox WHERE mutation_id = ?", mutationID).
			Scan(&typ, &rid, &rootType, &rootID, &op, &status); err != nil {
			return err
		}
		if status != "rejected" {
			return errf("only rejected changes can be resent")
		}
		if MatchTypes[typ] {
			if _, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = 'pending', batch_id = NULL, error_code = NULL, error_details = NULL,
				attempts = 0, next_attempt_at = NULL, updated_at = ? WHERE root_id = ? AND status = 'rejected'`, now(), rootID); err != nil {
				return err
			}
			return a.refreshState(typ, rid)
		}
		res, ok := core.Resources[typ]
		if !ok {
			return errf("unknown resource %s", typ)
		}
		cols := append([]string{"version", "deleted_at"}, res.PushFields...)
		q := make([]string, len(cols))
		for i, c := range cols {
			q[i] = fmt.Sprintf("%q", c)
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := a.tx.QueryRowContext(ctx, fmt.Sprintf("SELECT %s FROM %q WHERE id = ?", strings.Join(q, ", "), typ), rid).Scan(ptrs...); err != nil {
			return err
		}
		newOp := "update"
		if v, _ := vals[0].(int64); v == 0 {
			newOp = "create"
		}
		var fields any
		if vals[1] != nil {
			newOp = "delete"
		} else {
			f := map[string]any{}
			for i, c := range res.PushFields {
				v := vals[i+2]
				if bs, ok := v.([]byte); ok {
					v = string(bs)
				}
				f[core.PushName(typ, c)] = core.PushValue(typ, c, v)
			}
			b, _ := json.Marshal(f)
			fields = string(b)
		}
		if op == "delete" {
			newOp = "delete"
			fields = nil
		}
		var seq int64
		if err := a.tx.QueryRowContext(ctx, "SELECT coalesce(max(seq), 0) + 1 FROM outbox").Scan(&seq); err != nil {
			return err
		}
		nowS := now()
		if _, err := a.tx.ExecContext(ctx, `INSERT INTO outbox (mutation_id, seq, resource_type, resource_id, root_type, root_id, op, fields,
			client_changed_at, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?)`,
			uuid.Must(uuid.NewV7()).String(), seq, typ, rid, rootType, rootID, newOp, fields, nowS, nowS, nowS); err != nil {
			return err
		}
		if _, err := a.tx.ExecContext(ctx, "UPDATE outbox SET status = 'cancelled', error_code = 'RESENT', updated_at = ? WHERE mutation_id = ?", nowS, mutationID); err != nil {
			return err
		}
		_, err := a.tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %q SET l_sync_state = 'pending' WHERE id = ?`, typ), rid)
		return err
	})
}

// pbtPlayer is the player a player_bowling_types row belongs to (rows are
// soft-deleted, so deletes still have it; fields are the fallback).
func pbtPlayer(ctx context.Context, tx *sql.Tx, id string, fields sql.NullString) string {
	var pid string
	if err := tx.QueryRowContext(ctx, "SELECT player_id FROM player_bowling_types WHERE id = ?", id).Scan(&pid); err == nil {
		return pid
	}
	if fields.Valid {
		var f struct {
			PlayerID string `json:"player_id"`
		}
		_ = json.Unmarshal([]byte(fields.String), &f)
		return f.PlayerID
	}
	return ""
}

// bowlingTypeIDs is the player's current bowling type list, by slot.
func bowlingTypeIDs(ctx context.Context, tx *sql.Tx, playerID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT bowling_type_id FROM player_bowling_types WHERE player_id = ? AND deleted_at IS NULL ORDER BY slot`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
