package core

import (
	"sort"

	"github.com/upca/cricketsummary/internal/rules"
)

// sectionSpec describes a card the UI edits as a whole (Section 6.6).
type sectionSpec struct {
	table      string
	parentCol  string
	parentID   string
	slotCol    string   // unique position column ("" when keyed by uniqueCols only)
	uniqueCols []string // other per-parent unique columns (player_id, outgoing id…)
	filterCol  string   // optional second scope column (match squads: team_id)
	filterVal  string
	// onDelete runs before any row of the card is deleted (removed or
	// recreated), so dependants can move out of the way first.
	onDelete func(id string) error
}

// sectionEntry is one desired row. ID "" (or an id not in the card) creates.
type sectionEntry struct {
	ID   string
	Cols map[string]any
}

// replaceSection turns the current rows of a card into the desired rows with
// one mutation per changed row, ordered so no step collides on a unique slot
// or unique column, locally or on the server (which applies push mutations
// one at a time in seq order):
//
//  1. rows no longer listed are deleted;
//  2. rows whose slot or unique value must change are recreated (delete now,
//     create at the end, new id) when they already carry a pending change or
//     their new value is still held by another row; a cycle of slots is
//     broken the same way (no parking: DA4 would merge the two moves);
//  3. remaining slot moves run in planner order as single updates;
//  4. other field updates;
//  5. creates, in the order given.
//
// It returns the final id of each entry and a map old id → new id for
// recreated rows.
func (w *Writer) replaceSection(sp sectionSpec, entries []sectionEntry) ([]string, map[string]string, error) {
	q := "SELECT * FROM " + ident(sp.table) + " WHERE " + ident(sp.parentCol) + " = ? AND deleted_at IS NULL"
	args := []any{sp.parentID}
	if sp.filterCol != "" {
		q += " AND " + ident(sp.filterCol) + " = ?"
		args = append(args, sp.filterVal)
	}
	existing, err := w.Rows(q, args...)
	if err != nil {
		return nil, nil, err
	}
	exByID := map[string]Row{}
	for _, r := range existing {
		exByID[asStr(r["id"])] = r
	}
	finalIDs := make([]string, len(entries))
	kept := map[string]map[string]any{}
	var creates []int
	for i, e := range entries {
		cols := map[string]any{}
		for k, v := range e.Cols {
			cols[k] = normalize(v)
		}
		cols[sp.parentCol] = sp.parentID
		if sp.filterCol != "" {
			cols[sp.filterCol] = sp.filterVal
		}
		if e.ID != "" && exByID[e.ID] != nil {
			kept[e.ID] = cols
			finalIDs[i] = e.ID
			continue
		}
		creates = append(creates, i)
	}
	// 1. deletes of rows no longer listed (sorted for determinism)
	var removed []string
	for id := range exByID {
		if _, ok := kept[id]; !ok {
			removed = append(removed, id)
		}
	}
	sort.Strings(removed)
	for _, id := range removed {
		if err := w.sectionDelete(sp, id); err != nil {
			return nil, nil, err
		}
	}
	// current holders of unique values among rows that stay
	holder := map[string]map[any]string{}
	for _, u := range sp.uniqueCols {
		holder[u] = map[any]string{}
		for id := range kept {
			if v := exByID[id][u]; v != nil {
				holder[u][v] = id
			}
		}
	}
	recreate := map[string]bool{}
	ids := sortedKeys(toAny(kept))
	for _, id := range ids {
		cur, want := exByID[id], kept[id]
		changes := sp.slotCol != "" && !equalValues(cur[sp.slotCol], want[sp.slotCol])
		blocked := false
		for _, u := range sp.uniqueCols {
			if !equalValues(cur[u], want[u]) {
				changes = true
				if h, ok := holder[u][want[u]]; ok && h != id {
					blocked = true
				}
			}
		}
		if !changes {
			continue
		}
		pending, err := w.hasPending(sp.table, id)
		if err != nil {
			return nil, nil, err
		}
		if pending || blocked {
			recreate[id] = true
		}
	}
	// 3. slot plan over the remaining kept rows
	var steps []rules.SlotStep
	if sp.slotCol != "" {
		cur, tgt := map[string]int{}, map[string]int{}
		for id, want := range kept {
			if recreate[id] {
				continue
			}
			cur[id] = int(asInt(exByID[id][sp.slotCol]))
			tgt[id] = int(asInt(want[sp.slotCol]))
		}
		steps = rules.PlanSlotMovesNoPark(cur, tgt)
		for _, st := range steps {
			if st.Kind == rules.StepDelete {
				recreate[st.ID] = true
			}
		}
	}
	// 2. delete rows to recreate (they free their slot and unique values now)
	recIDs := make([]string, 0, len(recreate))
	for id := range recreate {
		recIDs = append(recIDs, id)
	}
	sort.Strings(recIDs)
	for _, id := range recIDs {
		if err := w.sectionDelete(sp, id); err != nil {
			return nil, nil, err
		}
	}
	// 3. direct moves, each a single full update
	updated := map[string]bool{}
	for _, st := range steps {
		if st.Kind != rules.StepMove || recreate[st.ID] {
			continue
		}
		if _, err := w.Update(sp.table, st.ID, kept[st.ID]); err != nil {
			return nil, nil, err
		}
		updated[st.ID] = true
	}
	// 4. remaining field updates
	for _, id := range ids {
		if recreate[id] || updated[id] {
			continue
		}
		if _, err := w.Update(sp.table, id, kept[id]); err != nil {
			return nil, nil, err
		}
	}
	// 5. creates: new entries and recreated rows, in the order given
	recreated := map[string]string{}
	for i, e := range entries {
		isNew := false
		for _, c := range creates {
			if c == i {
				isNew = true
			}
		}
		if !isNew && !recreate[e.ID] {
			continue
		}
		id := w.NewID()
		cols := map[string]any{}
		for k, v := range e.Cols {
			cols[k] = v
		}
		cols[sp.parentCol] = sp.parentID
		if sp.filterCol != "" {
			cols[sp.filterCol] = sp.filterVal
		}
		if err := w.Create(sp.table, id, cols); err != nil {
			return nil, nil, err
		}
		if recreate[e.ID] {
			recreated[e.ID] = id
		}
		finalIDs[i] = id
	}
	return finalIDs, recreated, nil
}

func (w *Writer) sectionDelete(sp sectionSpec, id string) error {
	if sp.onDelete != nil {
		if err := sp.onDelete(id); err != nil {
			return err
		}
	}
	return w.Delete(sp.table, id)
}

// hasPending reports any non-final mutation for the record.
func (w *Writer) hasPending(table, id string) (bool, error) {
	var n int
	err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM outbox WHERE resource_type = ? AND resource_id = ?
		AND status IN ('pending', 'in_flight', 'deferred')`, table, id).Scan(&n)
	return n > 0, err
}

func toAny[V any](m map[string]V) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// requireParentEditable loads a parent row and checks edit rights once.
func (w *Writer) requireParentEditable(table, id string) (Row, error) {
	row, err := w.Live(table, id)
	if err != nil {
		return nil, err
	}
	if err := w.requireEdit(table, row); err != nil {
		return nil, err
	}
	return row, nil
}
