package core

import (
	"testing"

	"github.com/upca/cricketsummary/internal/query"
	"github.com/upca/cricketsummary/internal/store"
)

// A player stays on one side of a match, and Data quality's check finds the
// ones who do not.
func TestPlayerStaysOnOneSide(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(true)
	A, B := f.playersA, f.playersB
	inn, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 1, BattingTeamID: f.teamA, CaptainPlayerID: &A[0]})
	h.must(err)
	h.must(h.env.ReplaceBowling(h.ctx, inn, []BowlingEntryInput{{BowlingOrder: 1, PlayerID: B[3], Overs: "4"}}))
	h.must(h.env.ReplaceBatting(h.ctx, inn, []BattingEntryInput{{BattingPosition: 1, PlayerID: A[2],
		DismissalTypeID: sp(ref("dismissal_types", "CAUGHT")), BowlerPlayerID: &B[3], FielderPlayerID: &B[5]}}))
	without := func(ps []string, i int) []string { return append(append([]string{}, ps[:i]...), ps[i+1:]...) }
	for name, x := range map[string]struct {
		team string
		ps   []string
	}{"bowler": {f.teamB, without(B, 3)}, "fielder": {f.teamB, without(B, 5)}, "batter": {f.teamA, without(A, 2)}, "captain": {f.teamA, without(A, 0)}} {
		if h.env.SetSquad(h.ctx, f.match, x.team, x.ps) == nil {
			t.Errorf("%s left the squad while on the card", name)
		}
	}
	h.must(h.env.SetSquad(h.ctx, f.match, f.teamB, without(B, 9))) // not on the card

	q := query.Queries{DB: h.db}
	check := func(wrong, both int) {
		t.Helper()
		c, err := q.TeamConflicts(h.ctx, f.match)
		h.must(err)
		if len(c.WrongSide) != wrong || len(c.BothLists) != both {
			t.Fatalf("conflicts %+v, want %d wrong side and %d on both lists", c, wrong, both)
		}
	}
	check(0, 0)
	h.must(h.env.AddPlayers(h.ctx, f.teamA, []string{B[3]}))
	check(0, 1)
	// Data that did not come through these commands (an old or synced match).
	h.must(h.db.Write(h.ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(h.ctx, "UPDATE match_squads SET team_id = ?, slot = 20 WHERE match_id = ? AND player_id = ?", f.teamA, f.match, B[3])
		return err
	}))
	check(1, 1)
}
