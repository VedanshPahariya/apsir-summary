package syncengine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/overs"
)

// Match aggregate flush (owner decision 1): BE push refuses section-row
// creates and squads, and CreateInningsAction checks the captain against
// the server-side squad, so every match change goes through BE's REST
// endpoints in dependency order while this device holds the match lock:
//
//	create match → lock → header → squads → innings deletes → innings
//	creates → innings updates → extras → batting → bowling → FOW →
//	milestones → overs → result
//
// Every call sends the device's current full state (PUT replaces), so a
// retry after a lost response is safe.

var (
	headerFields = map[string]bool{"match_number": true, "overs_per_innings": true, "toss_winner_team_id": true, "toss_decision": true,
		"match_date": true, "match_time": true, "ground_id": true, "umpire_1_id": true, "umpire_2_id": true, "referee_id": true, "scorer_id": true}
	resultFields = map[string]bool{"result_type_id": true, "winner_team_id": true, "win_margin": true, "win_margin_type": true,
		"result_text": true, "player_of_match_id": true}
	extrasFields  = map[string]bool{"byes": true, "leg_byes": true, "wides": true, "no_balls": true, "penalty_runs": true}
	inningsFields = []string{"started_at", "finished_at", "duration_minutes", "captain_player_id", "wicketkeeper_player_id",
		"status", "closure", "comments", "wickets"}
	sectionOf = map[string]string{"batting_entries": "batting", "batting_milestones": "batting", "bowling_entries": "bowling",
		"fall_of_wickets": "fow", "innings_milestones": "milestones", "innings_overs": "overs"}
)

type flushMut struct {
	id, typ, rid, op string
	fields           map[string]any
}

type inningsPlan struct {
	create, update, delete bool
	sections               map[string]bool // extras, batting, bowling, fow, milestones, overs
}

type matchPlan struct {
	matchID      string
	muts         []flushMut
	create, del  bool
	header       map[string]bool
	result       bool
	squads       map[string]bool
	innings      map[string]*inningsPlan
	inningsOrder []string
}

// flushMatches flushes every match with eligible changes.
func (e *Engine) flushMatches(ctx context.Context) error {
	roots, err := e.flushRoots(ctx)
	if err != nil {
		return err
	}
	for _, root := range roots {
		if err := e.flushMatch(ctx, root); err != nil {
			return inPhase("push", err)
		}
	}
	if len(roots) > 0 {
		if err := e.stampPush(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) flushRoots(ctx context.Context) ([]string, error) {
	rows, err := e.cfg.DB.Reader().QueryContext(ctx, fmt.Sprintf(`SELECT root_id, min(seq) FROM outbox
		WHERE resource_type IN (%s) AND (status = 'pending' OR (status = 'deferred' AND coalesce(next_attempt_at, '') <= ?))
		GROUP BY root_id ORDER BY min(seq)`, sqlIn(MatchTypes)), now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		var seq int64
		if err := rows.Scan(&id, &seq); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// claim marks the match's eligible mutations in flight and plans the calls.
func (e *Engine) claim(ctx context.Context, matchID string) (*matchPlan, error) {
	p := &matchPlan{matchID: matchID, header: map[string]bool{}, squads: map[string]bool{}, innings: map[string]*inningsPlan{}}
	err := e.commit(ctx, func(a *applier) error {
		rows, err := a.tx.QueryContext(ctx, fmt.Sprintf(`SELECT mutation_id, resource_type, resource_id, op, fields FROM outbox
			WHERE root_id = ? AND resource_type IN (%s) AND (status = 'pending' OR (status = 'deferred' AND coalesce(next_attempt_at, '') <= ?))
			ORDER BY seq`, sqlIn(MatchTypes)), matchID, now())
		if err != nil {
			return err
		}
		for rows.Next() {
			var m flushMut
			var f sql.NullString
			if err := rows.Scan(&m.id, &m.typ, &m.rid, &m.op, &f); err != nil {
				rows.Close()
				return err
			}
			_ = json.Unmarshal([]byte(f.String), &m.fields)
			p.muts = append(p.muts, m)
		}
		rows.Close()
		nowS := now()
		for _, m := range p.muts {
			if _, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = 'in_flight', batch_id = NULL, first_sent_at = coalesce(first_sent_at, ?),
				last_attempt_at = ?, attempts = attempts + 1, updated_at = ? WHERE mutation_id = ?`, nowS, nowS, nowS, m.id); err != nil {
				return err
			}
			if err := a.refreshState(m.typ, m.rid); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	r := e.cfg.DB.Reader()
	inn := func(id string) *inningsPlan {
		ip := p.innings[id]
		if ip == nil {
			ip = &inningsPlan{sections: map[string]bool{}}
			p.innings[id] = ip
			p.inningsOrder = append(p.inningsOrder, id)
		}
		return ip
	}
	for _, m := range p.muts {
		switch m.typ {
		case "matches":
			switch m.op {
			case "create":
				p.create = true
				var rt sql.NullString
				_ = r.QueryRowContext(ctx, "SELECT result_type_id FROM matches WHERE id = ?", m.rid).Scan(&rt)
				p.result = p.result || rt.Valid
			case "delete":
				p.del = true
			default:
				for k := range m.fields {
					if headerFields[k] {
						p.header[k] = true
					}
					if resultFields[k] {
						p.result = true
					}
				}
			}
		case "match_squads":
			var team sql.NullString
			_ = r.QueryRowContext(ctx, "SELECT team_id FROM match_squads WHERE id = ?", m.rid).Scan(&team)
			if !team.Valid {
				if t, ok := m.fields["team_id"].(string); ok {
					team = sql.NullString{String: t, Valid: true}
				}
			}
			if team.Valid {
				p.squads[team.String] = true
			} else {
				var a, b string
				_ = r.QueryRowContext(ctx, "SELECT team_a_id, team_b_id FROM matches WHERE id = ?", matchID).Scan(&a, &b)
				p.squads[a], p.squads[b] = true, true
			}
		case "innings":
			ip := inn(m.rid)
			switch m.op {
			case "create":
				ip.create = true
				ip.sections["extras"] = true
			case "delete":
				ip.delete = true
			default:
				for k := range m.fields {
					if extrasFields[k] {
						ip.sections["extras"] = true
					} else {
						ip.update = true
					}
				}
			}
		default:
			innID := e.inningsOf(ctx, m)
			if innID != "" {
				inn(innID).sections[sectionOf[m.typ]] = true
			}
		}
	}
	return p, nil
}

// inningsOf finds the innings a section row belongs to.
func (e *Engine) inningsOf(ctx context.Context, m flushMut) string {
	r := e.cfg.DB.Reader()
	var id sql.NullString
	if m.typ == "batting_milestones" {
		_ = r.QueryRowContext(ctx, `SELECT b.innings_id FROM batting_milestones m JOIN batting_entries b ON b.id = m.batting_entry_id WHERE m.id = ?`, m.rid).Scan(&id)
		if !id.Valid {
			if be, ok := m.fields["batting_entry_id"].(string); ok {
				_ = r.QueryRowContext(ctx, "SELECT innings_id FROM batting_entries WHERE id = ?", be).Scan(&id)
			}
		}
	} else {
		_ = r.QueryRowContext(ctx, fmt.Sprintf("SELECT innings_id FROM %q WHERE id = ?", m.typ), m.rid).Scan(&id)
		if !id.Valid {
			if s, ok := m.fields["innings_id"].(string); ok {
				return s
			}
		}
	}
	return id.String
}

func (e *Engine) flushMatch(ctx context.Context, matchID string) error {
	p, err := e.claim(ctx, matchID)
	if err != nil || len(p.muts) == 0 {
		return err
	}
	step, err := e.runPlan(ctx, p)
	if err == nil {
		return e.flushDone(ctx, p)
	}
	var se *staleError
	if errors.As(err, &se) {
		e.cfg.Log.Info("flush: server copy is newer; pulling before sending", "match", matchID, "why", se.why)
		e.staleFlush = true
		return e.flushRelease(ctx, p, "pending", "", nil, 0)
	}
	ae := apiclient.AsAPI(err)
	switch {
	case ae == nil || ae.Status >= 500 || ae.Status == 401 || ae.Status == 429 || ae.Code == "CLIENT_UPGRADE_REQUIRED":
		// Not a verdict on the data: back to pending, the cycle stops.
		if rerr := e.flushRelease(ctx, p, "pending", "", nil, 0); rerr != nil {
			return rerr
		}
		return err
	case ae.Code == "MATCH_LOCKED" || ae.Code == "MATCH_FINALIZED":
		msg := "Another device is scoring this match. Ask the Super Admin to transfer the lock, or wait."
		if ae.Code == "MATCH_FINALIZED" {
			msg = "This match is finalized. Ask the Super Admin to reopen it."
		}
		e.cfg.Emit("notice", map[string]any{"level": "warning", "code": ae.Code, "message": msg, "ref": matchID})
		return e.flushRelease(ctx, p, "deferred", ae.Code, map[string]any{"message": msg, "step": step, "extra": ae.Extra}, 10*time.Minute)
	default:
		return e.flushRelease(ctx, p, "rejected", ae.Code, map[string]any{"message": ae.Message, "step": step, "details": ae.Details}, 0)
	}
}

// flushRelease ends a failed flush: pending (retry), deferred (backoff,
// row shown as conflict) or rejected (shown in Failed uploads).
func (e *Engine) flushRelease(ctx context.Context, p *matchPlan, status, code string, details map[string]any, wait time.Duration) error {
	var det any
	if details != nil {
		b, _ := json.Marshal(details)
		det = string(b)
	}
	var next any
	if wait > 0 {
		next = time.Now().UTC().Add(wait).Format("2006-01-02T15:04:05.000000Z")
	}
	return e.commit(ctx, func(a *applier) error {
		for _, m := range p.muts {
			if _, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = ?, error_code = nullif(?, ''), error_details = ?, next_attempt_at = ?, updated_at = ?
				WHERE mutation_id = ? AND status = 'in_flight'`, status, code, det, next, now(), m.id); err != nil {
				return err
			}
		}
		for _, m := range p.muts {
			if ok, _ := a.exists(m.typ, m.rid); !ok {
				continue
			}
			switch status {
			case "rejected":
				if err := a.setState(m.typ, m.rid, "rejected"); err != nil {
					return err
				}
			case "deferred":
				if err := a.setState(m.typ, m.rid, "conflict"); err != nil {
					return err
				}
			default:
				if err := a.refreshState(m.typ, m.rid); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// flushDone marks the flushed mutations applied. Rows deleted on the device
// are removed now (sections the server re-creates have no shared ids).
func (e *Engine) flushDone(ctx context.Context, p *matchPlan) error {
	return e.commit(ctx, func(a *applier) error {
		for _, m := range p.muts {
			if _, err := a.tx.ExecContext(ctx, `UPDATE outbox SET status = 'applied', error_code = NULL, error_details = NULL, updated_at = ?
				WHERE mutation_id = ? AND status = 'in_flight'`, now(), m.id); err != nil {
				return err
			}
		}
		for _, m := range p.muts {
			var deleted sql.NullString
			err := a.tx.QueryRowContext(ctx, fmt.Sprintf("SELECT deleted_at FROM %q WHERE id = ?", m.typ), m.rid).Scan(&deleted)
			if err == sql.ErrNoRows {
				continue
			}
			if err != nil {
				return err
			}
			if deleted.Valid && m.typ != "matches" {
				if err := a.hardDelete(m.typ, m.rid); err != nil {
					return err
				}
				continue
			}
			if err := a.refreshState(m.typ, m.rid); err != nil {
				return err
			}
		}
		return nil
	})
}

// runPlan performs the REST calls; it returns the failing step's name.
func (e *Engine) runPlan(ctx context.Context, p *matchPlan) (string, error) {
	api := e.cfg.API
	mid := url.PathEscape(p.matchID)
	match, err := e.row(ctx, "matches", p.matchID)
	if err != nil {
		return "read", err
	}
	if match == nil {
		return "", nil // gone locally (cancelled create): nothing to send
	}
	if p.create {
		body := pick(match, "id", "tournament_id", "team_a_id", "team_b_id", "zone_id", "match_number", "overs_per_innings",
			"toss_winner_team_id", "toss_decision", "match_date", "match_time", "ground_id", "umpire_1_id", "umpire_2_id", "referee_id", "scorer_id")
		dropNil(body)
		if _, err := api.Do(ctx, apiclient.Request{Method: "POST", Path: "/matches", Auth: true, Body: body}, nil); err != nil {
			if !e.exists(ctx, "/matches/"+mid) {
				return "create_match", err
			}
		}
	}
	if p.del {
		v, _ := match["version"].(int64)
		if p.create {
			v = 0
		}
		if err := api.DeleteMatch(ctx, p.matchID, v); err != nil && !apiclient.HasCode(err, "NOT_FOUND") {
			return "delete_match", err
		}
		return "", nil
	}
	if _, err := api.AcquireLock(ctx, p.matchID); err != nil {
		return "lock", err
	}
	// Section PUTs replace whole sections and BE has no version guard on
	// them. With the lock held, refuse to overwrite a server copy that is
	// newer than ours: pull first, then retry (local edits are rebased).
	if why, err := e.serverAhead(ctx, p); err != nil {
		return "check", err
	} else if why != "" {
		return "stale", &staleError{why: why}
	}
	if len(p.header) > 0 && !p.create {
		body := map[string]any{}
		for k := range p.header {
			body[k] = match[k]
		}
		if body["match_date"] == nil {
			delete(body, "match_date")
		}
		if _, err := api.Do(ctx, apiclient.Request{Method: "PATCH", Path: "/matches/" + mid, Auth: true, Body: body}, nil); err != nil {
			return "header", err
		}
	}
	teams := keys(p.squads)
	for _, t := range teams {
		ids, err := e.column(ctx, `SELECT player_id FROM match_squads WHERE match_id = ? AND team_id = ? AND deleted_at IS NULL ORDER BY slot`, p.matchID, t)
		if err != nil {
			return "read", err
		}
		if len(ids) == 0 {
			e.cfg.Log.Warn("empty squad not sent (BE requires at least one player)", "match", p.matchID)
			continue
		}
		if _, err := api.PutSection(ctx, "/matches/"+mid+"/squads/"+url.PathEscape(t), map[string]any{"player_ids": ids}); err != nil {
			return "squads", err
		}
	}
	// Innings: deletes, then creates (lower numbers first), then updates.
	for _, id := range p.inningsOrder {
		ip := p.innings[id]
		if ip.delete && !ip.create {
			if _, err := api.Do(ctx, apiclient.Request{Method: "DELETE", Path: "/innings/" + url.PathEscape(id), Auth: true}, nil); err != nil && !apiclient.HasCode(err, "NOT_FOUND") {
				return "delete_innings", err
			}
		}
	}
	order := append([]string(nil), p.inningsOrder...)
	numbers := map[string]int64{}
	for _, id := range order {
		row, _ := e.row(ctx, "innings", id)
		if row != nil {
			numbers[id], _ = row["innings_number"].(int64)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return numbers[order[i]] < numbers[order[j]] })
	for _, id := range order {
		ip := p.innings[id]
		if ip.delete {
			continue
		}
		inn, err := e.row(ctx, "innings", id)
		if err != nil {
			return "read", err
		}
		if inn == nil || inn["deleted_at"] != nil {
			continue
		}
		iid := url.PathEscape(id)
		if ip.create {
			body := pick(inn, "id", "innings_number", "batting_team_id", "started_at", "captain_player_id", "wicketkeeper_player_id")
			dropNil(body)
			if _, err := api.Do(ctx, apiclient.Request{Method: "POST", Path: "/matches/" + mid + "/innings", Auth: true, Body: body}, nil); err != nil {
				if !e.exists(ctx, "/innings/"+iid) {
					return "create_innings", err
				}
			}
		}
		if ip.create || ip.update {
			body := pick(inn, inningsFields...)
			if lb, ok := inn["legal_balls"].(int64); ok {
				body["overs"] = overs.MustNotation(int(lb))
			} else {
				body["overs"] = nil
			}
			if _, err := api.Do(ctx, apiclient.Request{Method: "PATCH", Path: "/innings/" + iid, Auth: true, Body: body}, nil); err != nil {
				return "innings", err
			}
		}
		for _, sec := range []string{"extras", "batting", "bowling", "fow", "milestones", "overs"} {
			if !ip.sections[sec] {
				continue
			}
			body, err := e.sectionBody(ctx, sec, id)
			if err != nil {
				return "read", err
			}
			path := "/innings/" + iid + "/" + map[string]string{"extras": "extras", "batting": "batting", "bowling": "bowling",
				"fow": "fall-of-wickets", "milestones": "milestones", "overs": "overs"}[sec]
			if _, err := api.PutSection(ctx, path, body); err != nil {
				return sec, err
			}
		}
	}
	if p.result {
		body := pick(match, "result_type_id", "winner_team_id", "win_margin", "win_margin_type", "result_text", "player_of_match_id")
		if body["result_type_id"] != nil {
			if _, err := api.PutSection(ctx, "/matches/"+mid+"/result", body); err != nil {
				return "result", err
			}
		}
	}
	return "", nil
}

// sectionBody builds a REST section body from the current local rows.
func (e *Engine) sectionBody(ctx context.Context, sec, inningsID string) (map[string]any, error) {
	switch sec {
	case "extras":
		inn, err := e.row(ctx, "innings", inningsID)
		if err != nil || inn == nil {
			return nil, err
		}
		return pick(inn, "byes", "leg_byes", "wides", "no_balls", "penalty_runs"), nil
	case "batting":
		rows, err := e.rows(ctx, `SELECT * FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY batting_position`, inningsID)
		if err != nil {
			return nil, err
		}
		entries := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			en := pick(r, "id", "batting_position", "player_id", "dismissal_type_id", "fielder_player_id", "fielder_name", "bowler_player_id",
				"runs", "minutes", "balls", "fours", "sixes")
			ms, err := e.rows(ctx, `SELECT milestone_runs, minutes, balls FROM batting_milestones WHERE batting_entry_id = ? AND deleted_at IS NULL ORDER BY milestone_runs`, r["id"])
			if err != nil {
				return nil, err
			}
			en["milestones"] = ms
			entries = append(entries, en)
		}
		return map[string]any{"entries": entries}, nil
	case "bowling":
		rows, err := e.rows(ctx, `SELECT * FROM bowling_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY bowling_order`, inningsID)
		if err != nil {
			return nil, err
		}
		entries := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			en := pick(r, "id", "bowling_order", "player_id", "bowling_type_id", "maidens", "runs_conceded", "wickets", "wides", "no_balls")
			if lb, ok := r["legal_balls"].(int64); ok {
				en["overs"] = overs.MustNotation(int(lb))
			}
			entries = append(entries, en)
		}
		return map[string]any{"entries": entries}, nil
	case "fow":
		rows, err := e.rows(ctx, `SELECT * FROM fall_of_wickets WHERE innings_id = ? AND deleted_at IS NULL ORDER BY wicket_number`, inningsID)
		if err != nil {
			return nil, err
		}
		entries := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			en := pick(r, "id", "wicket_number", "score", "outgoing_batting_entry_id")
			if ab, ok := r["at_balls"].(int64); ok {
				en["over"] = overs.MustNotation(int(ab))
			}
			entries = append(entries, en)
		}
		return map[string]any{"entries": entries}, nil
	case "milestones":
		rows, err := e.rows(ctx, `SELECT milestone_runs, minutes, balls FROM innings_milestones WHERE innings_id = ? AND deleted_at IS NULL ORDER BY milestone_runs`, inningsID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": rows}, nil
	case "overs":
		rows, err := e.rows(ctx, `SELECT over_number, runs, wickets, bowler_player_id FROM innings_overs WHERE innings_id = ? AND deleted_at IS NULL ORDER BY over_number`, inningsID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"overs": rows}, nil
	}
	return nil, fmt.Errorf("unknown section %s", sec)
}

// exists asks the server whether a resource is already there (a create
// whose response was lost).
func (e *Engine) exists(ctx context.Context, path string) bool {
	_, err := e.cfg.API.Do(ctx, apiclient.Request{Method: "GET", Path: path, Auth: true, Idempotent: true}, nil)
	return err == nil
}

func (e *Engine) row(ctx context.Context, table, id string) (map[string]any, error) {
	rs, err := e.rows(ctx, fmt.Sprintf("SELECT * FROM %q WHERE id = ?", table), id)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	return rs[0], nil
}

func (e *Engine) rows(ctx context.Context, q string, args ...any) ([]map[string]any, error) {
	rows, err := e.cfg.DB.Reader().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := make(map[string]any, len(cols))
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				m[c] = string(b)
			} else {
				m[c] = vals[i]
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (e *Engine) column(ctx context.Context, q string, args ...any) ([]string, error) {
	rs, err := e.rows(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		for _, v := range r {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

func pick(m map[string]any, keys ...string) map[string]any {
	out := make(map[string]any, len(keys))
	for _, k := range keys {
		out[k] = m[k]
	}
	return out
}

func dropNil(m map[string]any) {
	for k, v := range m {
		if v == nil {
			delete(m, k)
		}
	}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		if strings.TrimSpace(k) != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// staleError: the server holds changes this device has not pulled yet.
type staleError struct{ why string }

func (e *staleError) Error() string { return "server copy is newer: " + e.why }

// sectionTables are the row tables a section PUT replaces.
var sectionTables = map[string]string{"batting": "batting_entries", "bowling": "bowling_entries", "fow": "fall_of_wickets",
	"milestones": "innings_milestones", "overs": "innings_overs"}

// serverAhead reports why the server's copy of what this flush writes is
// newer than the local one ("" when it is not): a higher version, or a row
// this device has never seen.
func (e *Engine) serverAhead(ctx context.Context, p *matchPlan) (string, error) {
	r := e.cfg.DB.Reader()
	localVersion := func(table, id string) (int64, bool) {
		var v int64
		if err := r.QueryRowContext(ctx, fmt.Sprintf("SELECT version FROM %q WHERE id = ?", table), id).Scan(&v); err != nil {
			return 0, false
		}
		return v, true
	}
	num := func(v any) int64 {
		switch x := v.(type) {
		case float64:
			return int64(x)
		case int64:
			return x
		case json.Number:
			n, _ := x.Int64()
			return n
		}
		return 0
	}
	ahead := func(table string, rec map[string]any) string {
		id, _ := rec["id"].(string)
		if id == "" {
			return ""
		}
		lv, ok := localVersion(table, id)
		if !ok {
			return table + " " + id + " is new on the server"
		}
		if sv := num(rec["version"]); sv > lv {
			return fmt.Sprintf("%s %s is at version %d on the server, %d here", table, id, sv, lv)
		}
		return ""
	}
	if !p.create && (len(p.header) > 0 || p.result) {
		var m map[string]any
		if _, err := e.cfg.API.Do(ctx, apiclient.Request{Method: "GET", Path: "/matches/" + url.PathEscape(p.matchID), Auth: true, Idempotent: true}, &m); err != nil {
			return "", err
		}
		if why := ahead("matches", m); why != "" {
			return why, nil
		}
	}
	for _, id := range p.inningsOrder {
		ip := p.innings[id]
		if ip == nil || ip.create || ip.delete {
			continue
		}
		iid := url.PathEscape(id)
		if ip.update || ip.sections["extras"] {
			var inn map[string]any
			if _, err := e.cfg.API.Do(ctx, apiclient.Request{Method: "GET", Path: "/innings/" + iid, Auth: true, Idempotent: true}, &inn); err != nil {
				if apiclient.HasCode(err, "NOT_FOUND") {
					continue
				}
				return "", err
			}
			if why := ahead("innings", inn); why != "" {
				return why, nil
			}
		}
		for sec, table := range sectionTables {
			if !ip.sections[sec] {
				continue
			}
			path := "/innings/" + iid + "/" + map[string]string{"batting": "batting", "bowling": "bowling", "fow": "fall-of-wickets",
				"milestones": "milestones", "overs": "overs"}[sec]
			rows, err := e.cfg.API.GetSection(ctx, path)
			if err != nil {
				return "", err
			}
			for _, rec := range rows {
				if why := ahead(table, rec); why != "" {
					return why, nil
				}
			}
		}
	}
	return "", nil
}
