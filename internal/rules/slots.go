package rules

import "sort"

// StepKind is one step of a slot reorder plan.
type StepKind string

// Step kinds. A Delete followed later by a Create of the same id means the
// row is recreated with a new id (Section 6.6), because no free slot exists.
const (
	StepMove   StepKind = "move"
	StepDelete StepKind = "delete"
	StepCreate StepKind = "create"
)

// SlotStep moves row ID to Slot, or deletes / recreates it.
type SlotStep struct {
	Kind StepKind
	ID   string
	Slot int
}

// PlanSlotMoves turns current and target slot assignments of the same rows
// into steps that never put two rows in one slot at any moment, so both the
// local UNIQUE constraint and the server (which applies push mutations one
// at a time) accept every step. Slots range over 1..maxSlot. Rows only in
// current or only in target are not this planner's job: the caller deletes
// removed rows before and creates new rows after the plan.
//
// Moves go directly when the target slot is free; a cycle is broken by
// parking one row in a free slot; when no slot is free the cycle is broken by
// deleting one row and recreating it at its target at the end.
func PlanSlotMoves(current, target map[string]int, maxSlot int) []SlotStep {
	return planSlotMoves(current, target, maxSlot, true)
}

// PlanSlotMovesNoPark never parks a row in a temporary slot: every cycle is
// broken by delete-and-recreate. Use it when each row may carry only one
// unsent mutation (DA4): two moves of one row would be merged into one and
// lose the parking step on the server.
func PlanSlotMovesNoPark(current, target map[string]int) []SlotStep {
	return planSlotMoves(current, target, 0, false)
}

func planSlotMoves(current, target map[string]int, maxSlot int, allowPark bool) []SlotStep {
	pos := map[string]int{}
	occ := map[int]string{}
	for id, s := range current {
		pos[id] = s
		occ[s] = id
	}
	pending := []string{}
	for id, t := range target {
		if s, ok := pos[id]; ok && s != t {
			pending = append(pending, id)
		}
	}
	sort.Strings(pending) // deterministic plans
	var steps []SlotStep
	var recreate []string
	move := func(id string, to int) {
		delete(occ, pos[id])
		pos[id] = to
		occ[to] = id
		steps = append(steps, SlotStep{Kind: StepMove, ID: id, Slot: to})
	}
	for len(pending) > 0 {
		progressed := false
		rest := pending[:0]
		for _, id := range pending {
			t := target[id]
			if pos[id] == t {
				continue
			}
			if _, taken := occ[t]; !taken {
				move(id, t)
				progressed = true
				continue
			}
			rest = append(rest, id)
		}
		pending = rest
		if progressed || len(pending) == 0 {
			continue
		}
		// Only cycles remain. Park one row in a free slot that no pending
		// row targets, if any; otherwise delete it and recreate it later.
		id := pending[0]
		free := 0
		targeted := map[int]bool{}
		for _, p := range pending {
			targeted[target[p]] = true
		}
		for s := maxSlot; allowPark && s >= 1; s-- {
			if _, taken := occ[s]; !taken && !targeted[s] {
				free = s
				break
			}
		}
		if free != 0 {
			move(id, free)
			continue
		}
		delete(occ, pos[id])
		delete(pos, id)
		steps = append(steps, SlotStep{Kind: StepDelete, ID: id})
		recreate = append(recreate, id)
		pending = pending[1:]
	}
	for _, id := range recreate {
		steps = append(steps, SlotStep{Kind: StepCreate, ID: id, Slot: target[id]})
	}
	return steps
}
