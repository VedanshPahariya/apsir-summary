package core

import (
	"database/sql"
	"errors"
	"sort"
)

// Mutation is one outbox row as commands see it.
type Mutation struct {
	ID          string
	Op          string
	Fields      map[string]any
	Status      string
	BatchID     string
	FirstSentAt string
}

// columnFor is the inverse of PushName.
func columnFor(table, pushName string) string {
	switch {
	case pushName == "overs" && (table == "bowling_entries" || table == "innings"):
		return "legal_balls"
	case pushName == "over" && table == "fall_of_wickets":
		return "at_balls"
	}
	return pushName
}

// unsentMutation returns the record's mutation that has never been part of a
// batch (at most one exists, DA4), or nil.
func (w *Writer) unsentMutation(table, id string) (*Mutation, error) {
	var m Mutation
	var fields sql.NullString
	err := w.tx.QueryRowContext(w.ctx, `SELECT mutation_id, op, fields, status FROM outbox
		WHERE resource_type = ? AND resource_id = ? AND status = 'pending' AND batch_id IS NULL AND first_sent_at IS NULL
		ORDER BY seq DESC LIMIT 1`, table, id).Scan(&m.ID, &m.Op, &fields, &m.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if fields.Valid {
		m.Fields = decodeFields(fields.String)
	}
	return &m, nil
}

// hasSentUnresolved reports a mutation that was sent and has no final result.
func (w *Writer) hasSentUnresolved(table, id string) (bool, error) {
	var n int
	err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM outbox WHERE resource_type = ? AND resource_id = ?
		AND (status IN ('in_flight', 'deferred') OR (status = 'pending' AND first_sent_at IS NOT NULL))`, table, id).Scan(&n)
	return n > 0, err
}

func (w *Writer) newMutation(table, id, rootType, rootID, op string, fields map[string]any) (string, error) {
	mid := w.env.NewID()
	var seq int64
	if err := w.tx.QueryRowContext(w.ctx, "SELECT coalesce(max(seq), 0) + 1 FROM outbox").Scan(&seq); err != nil {
		return "", err
	}
	var f any
	if fields != nil {
		f = jsonOf(fields)
	}
	_, err := w.tx.ExecContext(w.ctx, `INSERT INTO outbox
		(mutation_id, seq, resource_type, resource_id, root_type, root_id, op, fields, client_changed_at, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?)`,
		mid, seq, table, id, rootType, rootID, op, f, w.now, w.now, w.now)
	return mid, err
}

// coalesceUpdate folds an edit into the record's unsent mutation or queues a
// new update; an update whose fields all equal the shadow again is cancelled
// (Section 6.2). It returns the mutation id ("" when cancelled).
func (w *Writer) coalesceUpdate(table, id, rootType, rootID string, unsent *Mutation, next Row, push []string) (string, error) {
	fields := map[string]any{}
	if unsent != nil {
		fields = unsent.Fields
	}
	for _, c := range push {
		fields[PushName(table, c)] = PushValue(table, c, next[c])
	}
	isCreate := unsent != nil && unsent.Op == "create"
	if !isCreate {
		sent, err := w.hasSentUnresolved(table, id)
		if err != nil {
			return "", err
		}
		if !sent {
			shadow, err := w.shadow(table, id)
			if err != nil {
				return "", err
			}
			if shadow != nil {
				for name := range fields {
					col := columnFor(table, name)
					if equalValues(shadow[col], next[col]) {
						delete(fields, name)
					}
				}
			}
			if len(fields) == 0 {
				if unsent != nil {
					if err := w.cancel(unsent.ID, "REVERTED"); err != nil {
						return "", err
					}
				}
				return "", nil
			}
		}
	}
	if unsent != nil {
		_, err := w.tx.ExecContext(w.ctx, "UPDATE outbox SET fields = ?, client_changed_at = ?, updated_at = ? WHERE mutation_id = ?",
			jsonOf(fields), w.now, w.now, unsent.ID)
		return unsent.ID, err
	}
	return w.newMutation(table, id, rootType, rootID, "update", fields)
}

func (w *Writer) shadow(table, id string) (Row, error) {
	var rec string
	err := w.tx.QueryRowContext(w.ctx, "SELECT record FROM row_shadows WHERE resource_type = ? AND resource_id = ?", table, id).Scan(&rec)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m := decodeFields(rec)
	r := Row{}
	for k, v := range m {
		if f, ok := v.(float64); ok { // JSON numbers decode as float64; stored values are integers
			r[k] = int64(f)
			continue
		}
		r[k] = normalize(v)
	}
	return r, nil
}

func (w *Writer) cancel(mutationID, reason string) error {
	_, err := w.tx.ExecContext(w.ctx, `UPDATE outbox SET status = 'cancelled', error_code = ?, updated_at = ? WHERE mutation_id = ?`,
		reason, w.now, mutationID)
	return err
}

// cancelOrphans cancels unsent mutations under rootID whose row no longer
// exists (children of a cancelled create, removed by cascade).
func (w *Writer) cancelOrphans(rootID string) error {
	rows, err := w.Rows(`SELECT mutation_id, resource_type, resource_id FROM outbox
		WHERE (root_id = ? OR resource_id = ?) AND status = 'pending' AND batch_id IS NULL AND first_sent_at IS NULL`, rootID, rootID)
	if err != nil {
		return err
	}
	for _, m := range rows {
		r, err := w.Get(asStr(m["resource_type"]), asStr(m["resource_id"]))
		if err != nil {
			return err
		}
		if r == nil {
			if err := w.cancel(asStr(m["mutation_id"]), "PARENT_CANCELLED"); err != nil {
				return err
			}
		}
	}
	return nil
}

// refreshSyncState derives l_sync_state and l_dirty_fields from the outbox
// (Section 4.4) and drops the shadow when the row is clean again.
func (w *Writer) refreshSyncState(table, id string) error {
	rows, err := w.Rows(`SELECT op, fields, status FROM outbox WHERE resource_type = ? AND resource_id = ?
		AND status IN ('pending', 'in_flight', 'deferred')`, table, id)
	if err != nil {
		return err
	}
	cur, err := w.Get(table, id)
	if err != nil || cur == nil {
		return err
	}
	if len(rows) == 0 {
		state := asStr(cur["l_sync_state"])
		if state != "conflict" && state != "rejected" {
			state = "synced"
			if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM row_shadows WHERE resource_type = ? AND resource_id = ?", table, id); err != nil {
				return err
			}
		}
		return w.setCols(table, id, map[string]any{"l_sync_state": state, "l_dirty_fields": "[]"})
	}
	dirty := map[string]bool{}
	state := "in_flight"
	r := Resources[table]
	for _, m := range rows {
		if asStr(m["status"]) != "in_flight" {
			state = "pending"
		}
		f := decodeFields(m["fields"])
		if asStr(m["op"]) == "delete" {
			dirty["deleted_at"] = true
		}
		for k := range f {
			dirty[columnFor(table, k)] = true
		}
		if asStr(m["op"]) == "create" {
			for _, c := range r.PushFields {
				dirty[c] = true
			}
		}
	}
	list := make([]string, 0, len(dirty))
	for k := range dirty {
		list = append(list, k)
	}
	sort.Strings(list)
	return w.setCols(table, id, map[string]any{"l_sync_state": state, "l_dirty_fields": jsonOf(list)})
}
