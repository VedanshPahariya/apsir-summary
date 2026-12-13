package syncengine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/store"
)

// SnapshotProgress is the sync:snapshot payload.
type SnapshotProgress struct {
	Type       string `json:"type"`
	RowsDone   int    `json:"rows_done"`
	RowsTotal  int    `json:"rows_total"`
	TypesDone  int    `json:"types_done"`
	TypesTotal int    `json:"types_total"`
}

type typeProgress struct {
	After string `json:"after,omitempty"`
	Done  bool   `json:"done"`
	Rows  int    `json:"rows"`
	Total int    `json:"total"`
}

type snapState struct {
	status    string
	id        string
	cursor    int64
	expiresAt string
	progress  map[string]*typeProgress
}

func (e *Engine) loadSnap(ctx context.Context) (snapState, error) {
	var s snapState
	var id, exp sql.NullString
	var cur sql.NullInt64
	var prog string
	err := e.cfg.DB.Reader().QueryRowContext(ctx, `SELECT snapshot_status, snapshot_id, snapshot_cursor_seq, snapshot_expires_at, snapshot_progress
		FROM sync_state WHERE id = 1`).Scan(&s.status, &id, &cur, &exp, &prog)
	if err != nil {
		return s, err
	}
	s.id, s.cursor, s.expiresAt = id.String, cur.Int64, exp.String
	s.progress = map[string]*typeProgress{}
	_ = json.Unmarshal([]byte(prog), &s.progress)
	return s, nil
}

func (e *Engine) snapshotProgress(ctx context.Context) *SnapshotProgress {
	s, err := e.loadSnap(ctx)
	if err != nil || s.status != "running" {
		return nil
	}
	p := &SnapshotProgress{TypesTotal: len(SnapshotOrder)}
	for _, t := range SnapshotOrder {
		tp := s.progress[t]
		if tp == nil {
			continue
		}
		p.RowsDone += tp.Rows
		p.RowsTotal += tp.Total
		if tp.Done {
			p.TypesDone++
		} else if p.Type == "" {
			p.Type = t
		}
	}
	return p
}

// resetSnapshot forces a new snapshot (CURSOR_EXPIRED, "Resync everything").
func (e *Engine) resetSnapshot(ctx context.Context) error {
	return e.cfg.DB.Write(ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE sync_state SET snapshot_status = 'none', snapshot_id = NULL, snapshot_progress = '{}' WHERE id = 1`)
		return err
	})
}

// ResyncEverything starts a fresh snapshot on the next cycle; the app stays
// usable and unsent changes are kept.
func (e *Engine) ResyncEverything(ctx context.Context) error {
	var st string
	if err := e.cfg.DB.Reader().QueryRowContext(ctx, "SELECT snapshot_status FROM sync_state WHERE id = 1").Scan(&st); err != nil {
		return err
	}
	if st != "complete" {
		return nil
	}
	// Keep snapshot_status 'complete' so local work continues; the next
	// cycle notices snapshot_id = NULL and downloads again.
	return e.cfg.DB.Write(ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE sync_state SET snapshot_id = NULL, snapshot_progress = json_object('resync', 1) WHERE id = 1`)
		return err
	})
}

func (e *Engine) resyncRequested(ctx context.Context) bool {
	var v sql.NullInt64
	_ = e.cfg.DB.Reader().QueryRowContext(ctx, `SELECT json_extract(snapshot_progress, '$.resync') FROM sync_state WHERE id = 1 AND snapshot_status = 'complete'`).Scan(&v)
	return v.Valid && v.Int64 == 1
}

// snapshotIfNeeded runs or resumes the initial download (desktop §7.2).
func (e *Engine) snapshotIfNeeded(ctx context.Context) error {
	s, err := e.loadSnap(ctx)
	if err != nil {
		return err
	}
	resync := e.resyncRequested(ctx)
	if s.status == "complete" && !resync {
		return nil
	}
	for attempt := 0; attempt < 3; attempt++ {
		err := e.snapshot(ctx, s, resync)
		if errors.Is(err, errSnapshotExpired) {
			if s, err = e.loadSnap(ctx); err != nil {
				return err
			}
			s.status, s.id = "none", ""
			continue
		}
		return err
	}
	return errf("snapshot kept expiring")
}

func (e *Engine) snapshot(ctx context.Context, s snapState, resync bool) error {
	now := time.Now().UTC()
	expired := s.expiresAt != "" && func() bool {
		t, err := time.Parse(time.RFC3339, s.expiresAt)
		return err == nil && now.After(t)
	}()
	if s.id == "" || s.status == "none" || expired || resync && s.id == "" {
		st, err := e.cfg.API.StartSnapshot(ctx)
		if err != nil {
			return inPhase("snapshot", err)
		}
		var serverOrder []string
		total := map[string]int{}
		for _, t := range st.ResourceTypes {
			serverOrder = append(serverOrder, t.Type)
			total[t.Type] = t.Count
		}
		if !slices.Equal(serverOrder, SnapshotOrder) {
			e.cfg.Log.Warn("server snapshot order differs from the desktop constant", "server", serverOrder)
		}
		s.id, s.cursor, s.progress = st.SnapshotID, st.CursorSeq, map[string]*typeProgress{}
		for _, t := range SnapshotOrder {
			s.progress[t] = &typeProgress{Total: total[t]}
		}
		prog, _ := json.Marshal(s.progress)
		status := "running"
		if resync {
			status = "complete" // keep local work allowed during a resync
		}
		err = e.cfg.DB.Write(ctx, func(tx store.Tx) error {
			if _, err := tx.ExecContext(ctx, "DELETE FROM snapshot_seen"); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE sync_state SET snapshot_status = ?, snapshot_id = ?, snapshot_cursor_seq = ?,
				snapshot_progress = ?, snapshot_started_at = ?, snapshot_expires_at = ? WHERE id = 1`,
				status, s.id, s.cursor, string(prog), now.Format(time.RFC3339), st.ExpiresAt)
			return err
		})
		if err != nil {
			return err
		}
	}
	for i, t := range SnapshotOrder {
		tp := s.progress[t]
		if tp == nil {
			tp = &typeProgress{}
			s.progress[t] = tp
		}
		for !tp.Done {
			page, err := e.cfg.API.SnapshotPage(ctx, s.id, t, tp.After, e.cfg.SnapshotLimit)
			if err != nil {
				if ae := apiclient.AsAPI(err); ae != nil && (ae.Status == 410 || ae.Status == 404 || ae.Code == "SNAPSHOT_EXPIRED") {
					_ = e.resetSnapshot(ctx)
					return errSnapshotExpired
				}
				return inPhase("snapshot", err)
			}
			tp.Rows += len(page.Rows)
			if page.HasMore && page.NextAfterID != "" {
				tp.After = page.NextAfterID
			} else {
				tp.Done = true
			}
			prog, _ := json.Marshal(s.progress)
			err = e.commit(ctx, func(a *applier) error {
				for _, row := range page.Rows {
					id, _ := row["id"].(string)
					if id == "" {
						continue
					}
					if dl, ok := row["deleted_at"]; ok && dl != nil {
						continue
					}
					if err := a.upsert(t, row); err != nil {
						if errors.Is(err, errDirtyClash) {
							e.cfg.Log.Warn("snapshot row skipped: unsent local row holds its key", "type", t)
							continue
						}
						return fmt.Errorf("apply %s: %w", t, err)
					}
					if _, err := a.tx.ExecContext(ctx, "INSERT OR IGNORE INTO snapshot_seen (resource_type, resource_id) VALUES (?, ?)", t, id); err != nil {
						return err
					}
				}
				if err := a.fixMissingRefs(); err != nil {
					return err
				}
				_, err := a.tx.ExecContext(ctx, "UPDATE sync_state SET snapshot_progress = ? WHERE id = 1", string(prog))
				return err
			})
			if err != nil {
				return err
			}
			e.cfg.Emit("sync:snapshot", SnapshotProgress{Type: t, RowsDone: tp.Rows, RowsTotal: tp.Total, TypesDone: i, TypesTotal: len(SnapshotOrder)})
		}
	}
	cursor, err := e.cfg.API.CompleteSnapshot(ctx, s.id)
	if err != nil {
		if ae := apiclient.AsAPI(err); ae != nil && (ae.Status == 410 || ae.Status == 404) {
			_ = e.resetSnapshot(ctx)
			return errSnapshotExpired
		}
		return inPhase("snapshot", err)
	}
	if cursor == 0 {
		cursor = s.cursor
	}
	return e.commit(ctx, func(a *applier) error {
		// Sweep children first: rows the server no longer shows this user.
		for i := len(SnapshotOrder) - 1; i >= 0; i-- {
			t := SnapshotOrder[i]
			rows, err := a.tx.QueryContext(ctx, fmt.Sprintf(`SELECT id FROM %q WHERE l_sync_state = 'synced' AND version > 0
				AND id NOT IN (SELECT resource_id FROM snapshot_seen WHERE resource_type = ?)`, t), t)
			if err != nil {
				return err
			}
			var ids []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			rows.Close()
			for _, id := range ids {
				ref, err := a.referenced(t, id)
				if err != nil {
					return err
				}
				if ref {
					if nameColumn[t] != "" {
						if err := a.stub(t, map[string]any{"id": id}); err != nil {
							return err
						}
					}
					continue
				}
				if err := a.hardDelete(t, id); err != nil {
					return err
				}
			}
		}
		if _, err := a.tx.ExecContext(ctx, "DELETE FROM snapshot_seen"); err != nil {
			return err
		}
		_, err := a.tx.ExecContext(ctx, `UPDATE sync_state SET snapshot_status = 'complete', snapshot_completed_at = ?, snapshot_progress = '{}',
			last_pulled_seq = ?, server_seq_seen = max(server_seq_seen, ?) WHERE id = 1`, time.Now().UTC().Format(time.RFC3339), cursor, cursor)
		return err
	})
}

// fixMissingRefs turns dangling references into stub placeholders for
// stub-capable roots (desktop §4.7) and records them in missing_refs.
func (a *applier) fixMissingRefs() error {
	rows, err := a.tx.QueryContext(a.ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	type viol struct {
		table  string
		rowid  int64
		parent string
		fkid   int
	}
	var vs []viol
	for rows.Next() {
		var v viol
		var rowid sql.NullInt64
		if err := rows.Scan(&v.table, &rowid, &v.parent, &v.fkid); err != nil {
			rows.Close()
			return err
		}
		v.rowid = rowid.Int64
		vs = append(vs, v)
	}
	rows.Close()
	for _, v := range vs {
		if nameColumn[v.parent] == "" {
			continue // commit will refuse; logged by the caller
		}
		var from string
		if err := a.tx.QueryRowContext(a.ctx, `SELECT "from" FROM pragma_foreign_key_list(?) WHERE id = ?`, v.table, v.fkid).Scan(&from); err != nil {
			return err
		}
		var ref, childID sql.NullString
		if err := a.tx.QueryRowContext(a.ctx, fmt.Sprintf(`SELECT %q, id FROM %q WHERE rowid = ?`, from, v.table), v.rowid).Scan(&ref, &childID); err != nil {
			return err
		}
		if !ref.Valid {
			continue
		}
		if err := a.stub(v.parent, map[string]any{"id": ref.String}); err != nil {
			return err
		}
		if _, err := a.tx.ExecContext(a.ctx, `INSERT OR IGNORE INTO missing_refs (resource_type, resource_id, referenced_by_type, referenced_by_id, first_seen_at)
			VALUES (?, ?, ?, ?, ?)`, v.parent, ref.String, v.table, childID.String, a.now); err != nil {
			return err
		}
	}
	return nil
}
