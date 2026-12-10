package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/store"
)

// Writer performs the writes of one command inside its transaction.
type Writer struct {
	ctx   context.Context
	tx    store.Tx
	readQ querier // used instead of tx by read-only callers (CanEdit)
	env   *Env
	sess Session
	now  string

	changes      map[string]*Change // keyed by resource type
	dirtyInnings map[string]bool
	matches      map[string]bool
}

func newWriter(ctx context.Context, tx store.Tx, e *Env, s Session) *Writer {
	return &Writer{ctx: ctx, tx: tx, env: e, sess: s, now: ts(e.Clock.Now()),
		changes: map[string]*Change{}, dirtyInnings: map[string]bool{}, matches: map[string]bool{}}
}

// Tx exposes the transaction for command-specific reads.
func (w *Writer) Tx() store.Tx { return w.tx }

// Session is the acting user.
func (w *Writer) Session() Session { return w.sess }

// Now is the command's timestamp.
func (w *Writer) Now() string { return w.now }

// NewID returns a fresh UUIDv7.
func (w *Writer) NewID() string { return w.env.NewID() }

func (w *Writer) ready() error {
	var status string
	if err := w.tx.QueryRowContext(w.ctx, "SELECT snapshot_status FROM sync_state WHERE id = 1").Scan(&status); err != nil {
		return err
	}
	if status != "complete" {
		return errNotReady
	}
	var mustChange int
	err := w.tx.QueryRowContext(w.ctx, "SELECT must_change_password FROM local_user WHERE id = ?", w.sess.UserID).Scan(&mustChange)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if mustChange == 1 {
		return apperr.New(apperr.PasswordChangeRequired)
	}
	return nil
}

// Get loads a row by id inside the transaction (nil when absent).
func (w *Writer) Get(table, id string) (Row, error) { return loadRow(w.ctx, w.q(), table, id) }

func (w *Writer) q() querier {
	if w.tx != nil {
		return w.tx
	}
	return w.readQ
}

// Rows runs a query inside the transaction.
func (w *Writer) Rows(query string, args ...any) ([]Row, error) {
	return queryRows(w.ctx, w.q(), query, args...)
}

// Live loads a row and refuses missing or deleted rows with NOT_FOUND.
func (w *Writer) Live(table, id string) (Row, error) {
	r, err := w.Get(table, id)
	if err != nil {
		return nil, err
	}
	if r == nil || r["deleted_at"] != nil {
		return nil, apperr.New(apperr.NotFound)
	}
	return r, nil
}

func (w *Writer) track(table, id, root string) {
	c := w.changes[table]
	if c == nil {
		c = &Change{ResourceType: table, RootID: root}
		w.changes[table] = c
	}
	for _, x := range c.IDs {
		if x == id {
			return
		}
	}
	c.IDs = append(c.IDs, id)
}

func (w *Writer) changeList() []Change {
	keys := make([]string, 0, len(w.changes))
	for k := range w.changes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Change, 0, len(keys))
	for _, k := range keys {
		out = append(out, *w.changes[k])
	}
	return out
}

// rootOf resolves the aggregate root of a row by walking parent links.
func (w *Writer) rootOf(table string, row Row) (rootType, rootID string, err error) {
	for {
		r, err := resource(table)
		if err != nil {
			return "", "", err
		}
		if r.Parent == "" {
			return table, asStr(row["id"]), nil
		}
		pid := asStr(row[r.Parent])
		parent, err := w.Get(r.ParentType, pid)
		if err != nil {
			return "", "", err
		}
		if parent == nil {
			return "", "", apperr.WithMessage(apperr.NotFound, "The parent record could not be found.")
		}
		table, row = r.ParentType, parent
	}
}

func (w *Writer) markCalc(table string, row Row) error {
	switch table {
	case "innings":
		w.dirtyInnings[asStr(row["id"])] = true
	case "batting_entries", "bowling_entries", "fall_of_wickets", "innings_milestones", "innings_overs":
		w.dirtyInnings[asStr(row["innings_id"])] = true
	case "batting_milestones":
		be, err := w.Get("batting_entries", asStr(row["batting_entry_id"]))
		if err != nil {
			return err
		}
		if be != nil {
			w.dirtyInnings[asStr(be["innings_id"])] = true
		}
	}
	return nil
}

// Create inserts a new local row and its create mutation. cols holds BE
// columns only; local and audit columns are set here.
func (w *Writer) Create(table, id string, cols map[string]any) error {
	r, err := resource(table)
	if err != nil {
		return err
	}
	row := Row{}
	for k, v := range cols {
		row[k] = normalize(v)
	}
	row["id"] = id
	var device any
	if w.sess.ServerDeviceID != "" {
		device = w.sess.ServerDeviceID
	}
	row["version"] = int64(0)
	row["created_at"], row["updated_at"] = w.now, w.now
	row["created_by"], row["updated_by"] = w.sess.UserID, w.sess.UserID
	row["created_device_id"], row["updated_device_id"] = device, device
	if r.Scoped {
		row["owner_user_id"] = w.sess.UserID
	}
	row["l_sync_state"] = "pending"
	row["l_access_level"] = "edit"
	row["l_access_reason"] = "local"
	row["l_dirty_fields"] = jsonOf(r.PushFields)
	row["l_updated_at"] = w.now
	if err := w.insert(table, row); err != nil {
		return err
	}
	if err := w.env.step("rows"); err != nil {
		return err
	}
	rootType, rootID, err := w.rootOf(table, row)
	if err != nil {
		return err
	}
	fields := pushFields(table, row, r.PushFields)
	mid, err := w.newMutation(table, id, rootType, rootID, "create", fields)
	if err != nil {
		return err
	}
	if err := w.env.step("outbox"); err != nil {
		return err
	}
	if r.Match {
		if err := w.revision(rootID, table, id, "create", r.PushFields, nil, subset(row, r.PushFields), mid); err != nil {
			return err
		}
		w.matches[rootID] = true
	}
	if err := w.env.step("revision"); err != nil {
		return err
	}
	if err := w.markCalc(table, row); err != nil {
		return err
	}
	w.track(table, id, rootID)
	return nil
}

func (w *Writer) insert(table string, row Row) error {
	cols := make([]string, 0, len(row))
	for k := range row {
		cols = append(cols, ident(k))
	}
	sort.Strings(cols)
	args := make([]any, len(cols))
	for i, c := range cols {
		args[i] = row[c]
	}
	q := "INSERT INTO " + ident(table) + " (" + strings.Join(cols, ", ") + ") VALUES (" +
		strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ") + ")"
	_, err := w.tx.ExecContext(w.ctx, q, args...)
	return err
}

func (w *Writer) setCols(table, id string, vals map[string]any) error {
	if len(vals) == 0 {
		return nil
	}
	keys := sortedKeys(vals)
	sets := make([]string, len(keys))
	args := make([]any, 0, len(keys)+1)
	for i, k := range keys {
		sets[i] = ident(k) + " = ?"
		args = append(args, normalize(vals[k]))
	}
	args = append(args, id)
	_, err := w.tx.ExecContext(w.ctx, "UPDATE "+ident(table)+" SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...)
	return err
}

// Update changes BE columns of an existing row. Only columns whose value
// differs are written and queued. It returns the changed columns.
func (w *Writer) Update(table, id string, cols map[string]any) ([]string, error) {
	r, err := resource(table)
	if err != nil {
		return nil, err
	}
	cur, err := w.Live(table, id)
	if err != nil {
		return nil, err
	}
	if asInt(cur["l_is_stub"]) == 1 {
		return nil, apperr.New(apperr.ReadOnly)
	}
	var changed []string
	for k, v := range cols {
		if !equalValues(cur[k], v) {
			changed = append(changed, k)
		}
	}
	if len(changed) == 0 {
		return nil, nil
	}
	sort.Strings(changed)
	unsent, err := w.unsentMutation(table, id)
	if err != nil {
		return nil, err
	}
	if unsent != nil && unsent.Op == "delete" {
		return nil, apperr.WithMessage(apperr.ReadOnly, "This record is being deleted.")
	}
	if err := w.saveShadowIfClean(table, cur); err != nil {
		return nil, err
	}
	next := Row{}
	for k, v := range cur {
		next[k] = v
	}
	upd := map[string]any{"updated_at": w.now, "updated_by": w.sess.UserID, "l_updated_at": w.now}
	for _, k := range changed {
		next[k] = normalize(cols[k])
		upd[k] = cols[k]
	}
	if err := w.setCols(table, id, upd); err != nil {
		return nil, err
	}
	if err := w.env.step("rows"); err != nil {
		return nil, err
	}
	rootType, rootID, err := w.rootOf(table, next)
	if err != nil {
		return nil, err
	}
	var push []string
	for _, c := range changed {
		if isPushField(r, c) {
			push = append(push, c)
		}
	}
	mid := ""
	if len(push) > 0 {
		if mid, err = w.coalesceUpdate(table, id, rootType, rootID, unsent, next, push); err != nil {
			return nil, err
		}
	}
	if err := w.env.step("outbox"); err != nil {
		return nil, err
	}
	if r.Match {
		if err := w.revision(rootID, table, id, "update", changed, subset(cur, changed), subset(next, changed), mid); err != nil {
			return nil, err
		}
		w.matches[rootID] = true
	}
	if err := w.markCalc(table, next); err != nil {
		return nil, err
	}
	if err := w.refreshSyncState(table, id); err != nil {
		return nil, err
	}
	w.track(table, id, rootID)
	return changed, nil
}

// Delete deletes a row locally (Section 6.2): a never-sent create is
// cancelled and the row hard-deleted with its children; otherwise the row is
// soft-deleted and a delete mutation is queued.
func (w *Writer) Delete(table, id string) error {
	r, err := resource(table)
	if err != nil {
		return err
	}
	cur, err := w.Live(table, id)
	if err != nil {
		return err
	}
	if asInt(cur["l_is_stub"]) == 1 {
		return apperr.New(apperr.ReadOnly)
	}
	rootType, rootID, err := w.rootOf(table, cur)
	if err != nil {
		return err
	}
	unsent, err := w.unsentMutation(table, id)
	if err != nil {
		return err
	}
	if err := w.markCalc(table, cur); err != nil {
		return err
	}
	var mid string
	switch {
	case unsent != nil && unsent.Op == "delete":
		return apperr.WithMessage(apperr.ReadOnly, "This record is being deleted.")
	case unsent != nil && unsent.Op == "create":
		if err := w.cancel(unsent.ID, "LOCAL_DELETE"); err != nil {
			return err
		}
		if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM "+ident(table)+" WHERE id = ?", id); err != nil {
			return err
		}
		if err := w.cancelOrphans(rootID); err != nil {
			return err
		}
		if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM row_shadows WHERE resource_type = ? AND resource_id = ?", table, id); err != nil {
			return err
		}
		mid = unsent.ID
		if table == "innings" {
			delete(w.dirtyInnings, id)
		}
	default:
		if err := w.saveShadowIfClean(table, cur); err != nil {
			return err
		}
		if err := w.setCols(table, id, map[string]any{"deleted_at": w.now, "updated_at": w.now, "updated_by": w.sess.UserID, "l_updated_at": w.now}); err != nil {
			return err
		}
		if unsent != nil { // update → delete
			if _, err := w.tx.ExecContext(w.ctx, `UPDATE outbox SET op = 'delete', fields = NULL, client_changed_at = ?, updated_at = ?
				WHERE mutation_id = ?`, w.now, w.now, unsent.ID); err != nil {
				return err
			}
			mid = unsent.ID
		} else if mid, err = w.newMutation(table, id, rootType, rootID, "delete", nil); err != nil {
			return err
		}
		if err := w.refreshSyncState(table, id); err != nil {
			return err
		}
	}
	if r.Match {
		if err := w.revision(rootID, table, id, "delete", nil, subset(cur, r.PushFields), nil, mid); err != nil {
			return err
		}
		if table != "matches" {
			w.matches[rootID] = true
		}
	}
	w.track(table, id, rootID)
	return nil
}

// HardDeleteLocalOnly removes a row that never reached the server; used for
// discarding rejected creates.
func (w *Writer) hardDelete(table, id string) error {
	_, err := w.tx.ExecContext(w.ctx, "DELETE FROM "+ident(table)+" WHERE id = ?", id)
	return err
}

func (w *Writer) saveShadowIfClean(table string, cur Row) error {
	if asStr(cur["l_sync_state"]) != "synced" {
		return nil
	}
	_, err := w.tx.ExecContext(w.ctx, `INSERT OR IGNORE INTO row_shadows (resource_type, resource_id, version, record, saved_at)
		VALUES (?, ?, ?, ?, ?)`, table, cur["id"], cur["version"], recordJSON(cur), w.now)
	return err
}

func (w *Writer) revision(matchID, table, id, op string, changed []string, before, after map[string]any, mutationID string) error {
	if changed == nil {
		changed = []string{}
	}
	var b, a any
	if before != nil {
		b = jsonOf(before)
	}
	if after != nil {
		a = jsonOf(after)
	}
	var device, mid any
	if w.sess.ServerDeviceID != "" {
		device = w.sess.ServerDeviceID
	}
	if mutationID != "" {
		mid = mutationID
	}
	_, err := w.tx.ExecContext(w.ctx, `INSERT INTO local_revisions
		(match_id, entity_type, entity_id, operation, changed_fields, before, after, user_id, device_id, mutation_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		matchID, table, id, op, jsonOf(changed), b, a, w.sess.UserID, device, mid, w.now)
	return err
}

// finish recomputes l_calc for touched innings and predicts match status.
func (w *Writer) finish() error {
	for id := range w.dirtyInnings {
		if err := w.recalcInnings(id); err != nil {
			return err
		}
	}
	for id := range w.matches {
		if err := w.predictStatus(id); err != nil {
			return err
		}
	}
	return w.env.step("calc")
}

func decodeFields(s any) map[string]any {
	m := map[string]any{}
	if s == nil {
		return m
	}
	_ = json.Unmarshal([]byte(asStr(s)), &m)
	return m
}
