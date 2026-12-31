package syncengine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/upca/cricketsummary/internal/store"
)

// Tables the server can deliver, in BE snapshot order (BE §8.3). A test
// asserts the server's snapshot list matches this constant.
var SnapshotOrder = []string{
	"zones", "districts", "competition_categories", "player_types",
	"batting_styles", "bowling_types", "dismissal_types", "result_types",
	"tournaments", "grounds", "umpires", "referees", "scorers",
	"players", "player_bowling_types", "teams", "team_players",
	"matches", "match_squads", "innings", "batting_entries",
	"batting_milestones", "bowling_entries", "fall_of_wickets",
	"innings_milestones", "innings_overs",
}

// mirrored is every table pull may write (snapshot types plus conflicts).
var mirrored = func() map[string]bool {
	m := map[string]bool{"sync_conflicts": true}
	for _, t := range SnapshotOrder {
		m[t] = true
	}
	return m
}()

// referenceTables are global lookups: always read-only on the device.
var referenceTables = map[string]bool{"zones": true, "districts": true, "competition_categories": true, "player_types": true,
	"batting_styles": true, "bowling_types": true, "dismissal_types": true, "result_types": true}

// scopedRoots carry owner_user_id and decide edit access.
var scopedRoots = map[string]bool{"tournaments": true, "grounds": true, "umpires": true, "referees": true, "scorers": true,
	"players": true, "teams": true, "matches": true}

// nameColumn is the display column a stub keeps.
var nameColumn = map[string]string{"players": "name", "teams": "team_name", "tournaments": "name", "grounds": "name",
	"umpires": "name", "referees": "name", "scorers": "name"}

// schema caches column, unique-index and foreign-key metadata per table.
type schema struct {
	mu      sync.Mutex
	cols    map[string]map[string]bool
	uniques map[string][][]string
	refs    map[string][]fkRef // parent table → referencing (child, column)
}

type fkRef struct{ child, col string }

var meta = &schema{}

func (s *schema) load(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cols != nil {
		return nil
	}
	cols := map[string]map[string]bool{}
	uniques := map[string][][]string{}
	refs := map[string][]fkRef{}
	for t := range mirrored {
		rows, err := q.QueryContext(ctx, "SELECT name FROM pragma_table_info(?)", t)
		if err != nil {
			return err
		}
		cols[t] = map[string]bool{}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return err
			}
			cols[t][n] = true
		}
		rows.Close()
		idx, err := q.QueryContext(ctx, `SELECT name FROM pragma_index_list(?) WHERE "unique" = 1 AND origin IN ('c', 'u')`, t)
		if err != nil {
			return err
		}
		var names []string
		for idx.Next() {
			var n string
			if err := idx.Scan(&n); err != nil {
				idx.Close()
				return err
			}
			names = append(names, n)
		}
		idx.Close()
		for _, n := range names {
			ic, err := q.QueryContext(ctx, "SELECT name FROM pragma_index_info(?) ORDER BY seqno", n)
			if err != nil {
				return err
			}
			var cs []string
			for ic.Next() {
				var c string
				if err := ic.Scan(&c); err != nil {
					ic.Close()
					return err
				}
				cs = append(cs, c)
			}
			ic.Close()
			uniques[t] = append(uniques[t], cs)
		}
		fk, err := q.QueryContext(ctx, `SELECT "table", "from" FROM pragma_foreign_key_list(?)`, t)
		if err != nil {
			return err
		}
		for fk.Next() {
			var parent, from string
			if err := fk.Scan(&parent, &from); err != nil {
				fk.Close()
				return err
			}
			refs[parent] = append(refs[parent], fkRef{child: t, col: from})
		}
		fk.Close()
	}
	s.cols, s.uniques, s.refs = cols, uniques, refs
	return nil
}

func (s *schema) has(table, col string) bool { return s.cols[table][col] }

// ── value normalisation (MySQL rows → local STRICT columns) ────────────

var (
	reDateTime = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:?\d{2})?$`)
	reTimeSecs = regexp.MustCompile(`^\d{2}:\d{2}:\d{2}$`)
)

// timeOnly columns are HH:MM locally (rules.ParseTime).
var timeOnly = map[string]bool{"match_time": true, "started_at": true, "finished_at": true}

// dateOnly columns are YYYY-MM-DD locally.
var dateOnly = map[string]bool{"match_date": true, "date_of_birth": true, "start_date": true, "end_date": true}

func normalize(col string, v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case bool:
		if t {
			return int64(1)
		}
		return int64(0)
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1<<53 {
			return int64(t)
		}
		return t
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		return t.String()
	case string:
		switch {
		case timeOnly[col] && reTimeSecs.MatchString(t):
			return t[:5]
		case dateOnly[col] && len(t) >= 10 && reDateTime.MatchString(t):
			return t[:10]
		case reDateTime.MatchString(t) && !dateOnly[col] && !timeOnly[col]:
			return isoUTC(t)
		}
		return t
	case map[string]any, []any:
		b, _ := json.Marshal(t)
		return string(b)
	}
	return v
}

// isoUTC renders a server timestamp as the local ISO form.
func isoUTC(s string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999", "2006-01-02 15:04:05", "2006-01-02T15:04:05.999999", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format("2006-01-02T15:04:05.000000Z")
		}
	}
	return s
}

// ── applying records ────────────────────────────────────────────────────

// applier writes server state inside one transaction.
type applier struct {
	ctx     context.Context
	tx      store.Tx
	userID  string
	super   bool
	now     string
	changed map[string]map[string]bool // table → ids (for data:changed)
	notices []string
}

func newApplier(ctx context.Context, tx store.Tx, userID string, super bool) *applier {
	return &applier{ctx: ctx, tx: tx, userID: userID, super: super, now: time.Now().UTC().Format("2006-01-02T15:04:05.000000Z"),
		changed: map[string]map[string]bool{}}
}

func (a *applier) touch(table, id string) {
	if a.changed[table] == nil {
		a.changed[table] = map[string]bool{}
	}
	a.changed[table][id] = true
}

// localRow reads id, version and sync columns of a row.
type localRow struct {
	exists  bool
	version int64
	state   string
	stub    bool
	level   string
	reason  string
}

func (a *applier) local(table, id string) (localRow, error) {
	var r localRow
	var stub int
	err := a.tx.QueryRowContext(a.ctx, fmt.Sprintf(`SELECT version, l_sync_state, l_is_stub, l_access_level, l_access_reason FROM %q WHERE id = ?`, table), id).
		Scan(&r.version, &r.state, &stub, &r.level, &r.reason)
	if err == sql.ErrNoRows {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	r.exists, r.stub = true, stub == 1
	return r, nil
}

// dirtyCols returns the local columns changed by unresolved mutations, and
// by rejected ones too when withRejected is set.
func (a *applier) dirtyCols(table, id string, withRejected bool) (map[string]bool, bool, error) {
	rows, err := a.tx.QueryContext(a.ctx, `SELECT op, fields FROM outbox WHERE resource_type = ? AND resource_id = ?
		AND (status IN ('pending', 'in_flight', 'deferred') OR (? AND status = 'rejected'))`, table, id, withRejected)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	dirty := map[string]bool{}
	found := false
	for rows.Next() {
		found = true
		var op string
		var fields sql.NullString
		if err := rows.Scan(&op, &fields); err != nil {
			return nil, false, err
		}
		if op == "create" || op == "delete" {
			dirty["*"] = true
		}
		var f map[string]any
		_ = json.Unmarshal([]byte(fields.String), &f)
		for k := range f {
			dirty[localColumn(table, k)] = true
		}
	}
	return dirty, found, rows.Err()
}

// localColumn is the inverse of core.PushName for overs fields.
func localColumn(table, name string) string {
	switch {
	case name == "overs" && (table == "bowling_entries" || table == "innings"):
		return "legal_balls"
	case name == "over" && table == "fall_of_wickets":
		return "at_balls"
	}
	return name
}

// access derives l_access_* for a root the server delivered. BE does not
// send access levels (BACKEND_GAPS #16): owners and the Super Admin edit;
// other visible roots are editable optimistically and the server decides
// (a FORBIDDEN result marks the row read-only, and that is kept).
func (a *applier) access(table string, rec map[string]any, prev localRow) (string, string) {
	if referenceTables[table] {
		return "view", "dependency"
	}
	if !scopedRoots[table] {
		return "view", "dependency" // children inherit from their root
	}
	if owner, _ := rec["owner_user_id"].(string); owner != "" && owner == a.userID {
		return "edit", "owner"
	}
	if a.super {
		return "edit", "grant"
	}
	if prev.exists && !prev.stub && prev.level == "view" && prev.reason == "dependency" {
		return "view", "dependency"
	}
	return "edit", "grant"
}

// upsert applies a full server record (desktop §7.5 upsert). Rows with
// unresolved local mutations are rebased: non-dirty fields take the server
// value, dirty fields keep the local one, version moves to the server's.
func (a *applier) upsert(table string, rec map[string]any) error {
	id, _ := rec["id"].(string)
	if id == "" || !mirrored[table] {
		return nil
	}
	if table == "sync_conflicts" {
		return a.conflict(rec)
	}
	prev, err := a.local(table, id)
	if err != nil {
		return err
	}
	ver := int64(0)
	if v, ok := normalize("version", rec["version"]).(int64); ok {
		ver = v
	}
	if prev.exists && prev.version > ver && ver > 0 {
		return nil // older than what we have
	}
	// A rejected match edit is still the scorer's: Resend sends the row's
	// current values, so a download must not replace them. The server's copy
	// goes to the shadow, which is what Discard restores.
	dirty, hasMut, err := a.dirtyCols(table, id, MatchTypes[table])
	if err != nil {
		return err
	}
	level, reason := a.access(table, rec, prev)
	vals := map[string]any{}
	for k, v := range rec {
		if k == "id" || strings.HasPrefix(k, "l_") || !meta.has(table, k) {
			continue
		}
		vals[k] = normalize(k, v)
	}
	shadow := map[string]any{}
	for k, v := range vals {
		shadow[k] = v
	}
	shadow["id"] = id
	if hasMut {
		// Rebase: keep dirty local fields; the shadow becomes the server row.
		for c := range dirty {
			delete(vals, c)
		}
		if dirty["*"] {
			vals = map[string]any{"version": ver}
		}
		if err := a.saveShadow(table, id, ver, shadow); err != nil {
			return err
		}
	} else if err := a.reconcileUniques(table, id, vals); err != nil {
		return err
	}
	vals["l_is_stub"] = int64(0)
	vals["l_access_level"], vals["l_access_reason"] = level, reason
	vals["l_updated_at"] = a.now
	if !hasMut {
		vals["l_sync_state"] = "synced"
		vals["l_dirty_fields"] = "[]"
		if _, err := a.tx.ExecContext(a.ctx, "DELETE FROM row_shadows WHERE resource_type = ? AND resource_id = ?", table, id); err != nil {
			return err
		}
	}
	if err := a.write(table, id, vals, prev.exists); err != nil {
		return err
	}
	a.touch(table, id)
	return nil
}

func (a *applier) saveShadow(table, id string, ver int64, rec map[string]any) error {
	b, _ := json.Marshal(rec)
	_, err := a.tx.ExecContext(a.ctx, `INSERT INTO row_shadows (resource_type, resource_id, version, record, saved_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (resource_type, resource_id) DO UPDATE SET version = excluded.version, record = excluded.record, saved_at = excluded.saved_at`,
		table, id, ver, string(b), a.now)
	return err
}

// write inserts or updates the row with the given columns.
func (a *applier) write(table, id string, vals map[string]any, exists bool) error {
	keys := make([]string, 0, len(vals))
	for k := range vals {
		if meta.has(table, k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if exists {
		if len(keys) == 0 {
			return nil
		}
		set := make([]string, len(keys))
		args := make([]any, 0, len(keys)+1)
		for i, k := range keys {
			set[i] = fmt.Sprintf("%q = ?", k)
			args = append(args, vals[k])
		}
		args = append(args, id)
		_, err := a.tx.ExecContext(a.ctx, fmt.Sprintf("UPDATE %q SET %s WHERE id = ?", table, strings.Join(set, ", ")), args...)
		return err
	}
	cols := append([]string{"id"}, keys...)
	ph := make([]string, len(cols))
	args := make([]any, len(cols))
	args[0] = id
	for i := range cols {
		ph[i] = "?"
		if i > 0 {
			args[i] = vals[cols[i]]
		}
	}
	q := make([]string, len(cols))
	for i, c := range cols {
		q[i] = fmt.Sprintf("%q", c)
	}
	_, err := a.tx.ExecContext(a.ctx, fmt.Sprintf("INSERT INTO %q (%s) VALUES (%s)", table, strings.Join(q, ", "), strings.Join(ph, ", ")), args...)
	return err
}

// reconcileUniques removes clean local rows that hold the same unique key
// under another id. Sections the server re-creates with its own ids
// (squads, milestones, overs) replace the device's copies this way.
func (a *applier) reconcileUniques(table, id string, vals map[string]any) error {
	if dl, ok := vals["deleted_at"]; ok && dl != nil {
		return nil
	}
	for _, cols := range meta.uniques[table] {
		where := make([]string, 0, len(cols))
		args := []any{}
		complete := true
		for _, c := range cols {
			v, ok := vals[c]
			if !ok || v == nil {
				complete = false
				break
			}
			where = append(where, fmt.Sprintf("%q = ?", c))
			args = append(args, v)
		}
		if !complete {
			continue
		}
		args = append(args, id)
		rows, err := a.tx.QueryContext(a.ctx, fmt.Sprintf(`SELECT id, l_sync_state FROM %q WHERE %s AND id <> ? AND deleted_at IS NULL`,
			table, strings.Join(where, " AND ")), args...)
		if err != nil {
			return err
		}
		var clash []string
		dirtyClash := false
		for rows.Next() {
			var cid, st string
			if err := rows.Scan(&cid, &st); err != nil {
				rows.Close()
				return err
			}
			if st == "synced" {
				clash = append(clash, cid)
			} else {
				dirtyClash = true
			}
		}
		rows.Close()
		if dirtyClash {
			return fmt.Errorf("%w: %s %s", errDirtyClash, table, id)
		}
		for _, cid := range clash {
			if err := a.hardDelete(table, cid); err != nil {
				return err
			}
		}
	}
	return nil
}

var errDirtyClash = fmt.Errorf("unique key held by an unsent local row")

// referenced reports whether any live row points at table/id.
func (a *applier) referenced(table, id string) (bool, error) {
	for _, r := range meta.refs[table] {
		if r.child == table {
			continue
		}
		var n int
		err := a.tx.QueryRowContext(a.ctx, fmt.Sprintf(`SELECT count(*) FROM %q WHERE %q = ? LIMIT 1`, r.child, r.col), id).Scan(&n)
		if err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (a *applier) hardDelete(table, id string) error {
	if _, err := a.tx.ExecContext(a.ctx, fmt.Sprintf("DELETE FROM %q WHERE id = ?", table), id); err != nil {
		return err
	}
	_, err := a.tx.ExecContext(a.ctx, "DELETE FROM row_shadows WHERE resource_type = ? AND resource_id = ?", table, id)
	a.touch(table, id)
	return err
}

// remove applies delete (status "cancelled", RECORD_DELETED) or revoke
// (status "access_removed"). A row still referenced by other local rows
// becomes a stub instead, so foreign keys hold.
func (a *applier) remove(table, id, op string) error {
	prev, err := a.local(table, id)
	if err != nil || !prev.exists {
		return err
	}
	status, code := "cancelled", "RECORD_DELETED"
	if op == "revoke" {
		status, code = "access_removed", "ACCESS_REMOVED"
	}
	// Unsent mutations of this row and (for roots) its aggregate.
	res, err := a.tx.ExecContext(a.ctx, `UPDATE outbox SET status = ?, error_code = ?, updated_at = ?
		WHERE (resource_id = ? OR root_id = ?) AND status IN ('pending', 'deferred', 'rejected', 'conflict_queued')`, status, code, a.now, id, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 && op == "delete" {
		a.notices = append(a.notices, fmt.Sprintf("%s %s you changed was deleted on the server", table, id))
	}
	ref, err := a.referenced(table, id)
	if err != nil {
		return err
	}
	if ref && nameColumn[table] != "" {
		return a.stub(table, map[string]any{"id": id})
	}
	return a.hardDelete(table, id)
}

// stub keeps only id and name (desktop §7.5 stub), read-only.
func (a *applier) stub(table string, rec map[string]any) error {
	id, _ := rec["id"].(string)
	col := nameColumn[table]
	if id == "" || col == "" {
		return nil
	}
	prev, err := a.local(table, id)
	if err != nil {
		return err
	}
	name, _ := rec["display_name"].(string)
	vals := map[string]any{"l_is_stub": int64(1), "l_access_level": "view", "l_access_reason": "stub", "l_sync_state": "synced",
		"l_dirty_fields": "[]", "l_updated_at": a.now}
	if name != "" {
		vals[col] = name
		if table == "players" {
			vals["display_name"] = name
		}
	}
	if !prev.exists {
		if name == "" {
			name = "Hidden"
		}
		vals[col] = name
		if table == "players" {
			vals["display_name"] = name
		}
	}
	if err := a.write(table, id, vals, prev.exists); err != nil {
		return err
	}
	a.touch(table, id)
	return nil
}

// conflict stores a sync_conflicts row and applies review outcomes.
func (a *applier) conflict(rec map[string]any) error {
	id, _ := rec["id"].(string)
	vals := map[string]any{}
	for k, v := range rec {
		if k != "id" && meta.has("sync_conflicts", k) {
			vals[k] = normalize(k, v)
		}
	}
	prev, err := a.exists("sync_conflicts", id)
	if err != nil {
		return err
	}
	if err := a.write("sync_conflicts", id, vals, prev); err != nil {
		return err
	}
	a.touch("sync_conflicts", id)
	status, _ := rec["status"].(string)
	mutID, _ := rec["mutation_id"].(string)
	typ, _ := rec["resource_type"].(string)
	rid, _ := rec["resource_id"].(string)
	if mutID == "" || typ == "" || rid == "" || !mirrored[typ] {
		return nil
	}
	switch status {
	case "rejected":
		// Restore the server state if no newer local edit exists.
		var newer int
		if err := a.tx.QueryRowContext(a.ctx, `SELECT count(*) FROM outbox WHERE resource_type = ? AND resource_id = ?
			AND status IN ('pending', 'in_flight', 'deferred')`, typ, rid).Scan(&newer); err != nil {
			return err
		}
		if newer == 0 {
			if err := a.restoreShadow(typ, rid); err != nil {
				return err
			}
		}
		_, err = a.tx.ExecContext(a.ctx, `UPDATE outbox SET error_code = 'REVIEW_REJECTED', updated_at = ? WHERE mutation_id = ?`, a.now, mutID)
		return err
	case "accepted", "merged":
		_, err = a.tx.ExecContext(a.ctx, `UPDATE outbox SET error_code = ?, updated_at = ? WHERE mutation_id = ?`, "REVIEW_"+strings.ToUpper(status), a.now, mutID)
		if err != nil {
			return err
		}
		_, err = a.tx.ExecContext(a.ctx, fmt.Sprintf(`UPDATE %q SET l_sync_state = 'synced' WHERE id = ? AND l_sync_state = 'conflict'`, typ), rid)
		return err
	}
	return nil
}

func (a *applier) exists(table, id string) (bool, error) {
	var n int
	err := a.tx.QueryRowContext(a.ctx, fmt.Sprintf("SELECT count(*) FROM %q WHERE id = ?", table), id).Scan(&n)
	return n > 0, err
}

// restoreShadow puts the last server state back (Discard, review rejected).
// A row without a shadow was a local create: it is removed.
func (a *applier) restoreShadow(table, id string) error {
	var rec string
	err := a.tx.QueryRowContext(a.ctx, "SELECT record FROM row_shadows WHERE resource_type = ? AND resource_id = ?", table, id).Scan(&rec)
	if err == sql.ErrNoRows {
		var ver int64
		if err := a.tx.QueryRowContext(a.ctx, fmt.Sprintf("SELECT version FROM %q WHERE id = ?", table), id).Scan(&ver); err == nil && ver == 0 {
			return a.hardDelete(table, id)
		}
		_, err := a.tx.ExecContext(a.ctx, fmt.Sprintf(`UPDATE %q SET l_sync_state = 'synced', l_dirty_fields = '[]' WHERE id = ?`, table), id)
		return err
	}
	if err != nil {
		return err
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(rec), &m); err != nil {
		return err
	}
	vals := map[string]any{}
	for k, v := range m {
		if k != "id" && meta.has(table, k) && !strings.HasPrefix(k, "l_") {
			vals[k] = normalize(k, v)
		}
	}
	vals["l_sync_state"], vals["l_dirty_fields"] = "synced", "[]"
	if err := a.write(table, id, vals, true); err != nil {
		return err
	}
	_, err = a.tx.ExecContext(a.ctx, "DELETE FROM row_shadows WHERE resource_type = ? AND resource_id = ?", table, id)
	a.touch(table, id)
	return err
}

// refreshState recomputes l_sync_state from the outbox for one row.
func (a *applier) refreshState(table, id string) error {
	if !mirrored[table] {
		return nil
	}
	dirty, has, err := a.dirtyCols(table, id, false)
	if err != nil {
		return err
	}
	if !has {
		var st sql.NullString
		_ = a.tx.QueryRowContext(a.ctx, fmt.Sprintf("SELECT l_sync_state FROM %q WHERE id = ?", table), id).Scan(&st)
		if st.String == "conflict" || st.String == "rejected" {
			return nil
		}
		if _, err := a.tx.ExecContext(a.ctx, "DELETE FROM row_shadows WHERE resource_type = ? AND resource_id = ?", table, id); err != nil {
			return err
		}
		_, err := a.tx.ExecContext(a.ctx, fmt.Sprintf(`UPDATE %q SET l_sync_state = 'synced', l_dirty_fields = '[]' WHERE id = ?`, table), id)
		a.touch(table, id)
		return err
	}
	list := make([]string, 0, len(dirty))
	for c := range dirty {
		if c != "*" {
			list = append(list, c)
		}
	}
	slices.Sort(list)
	b, _ := json.Marshal(list)
	var inflight int
	_ = a.tx.QueryRowContext(a.ctx, `SELECT count(*) FROM outbox WHERE resource_type = ? AND resource_id = ? AND status IN ('pending','deferred')`, table, id).Scan(&inflight)
	state := "in_flight"
	if inflight > 0 {
		state = "pending"
	}
	_, err = a.tx.ExecContext(a.ctx, fmt.Sprintf(`UPDATE %q SET l_sync_state = ?, l_dirty_fields = ? WHERE id = ?`, table), state, string(b), id)
	a.touch(table, id)
	return err
}

// setState marks a row's sync state directly (conflict, rejected).
func (a *applier) setState(table, id, state string) error {
	if !mirrored[table] {
		return nil
	}
	_, err := a.tx.ExecContext(a.ctx, fmt.Sprintf(`UPDATE %q SET l_sync_state = ? WHERE id = ?`, table), state, id)
	a.touch(table, id)
	return err
}
