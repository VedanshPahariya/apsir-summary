package syncengine

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/devseed"
	"github.com/upca/cricketsummary/internal/devseed/sample"
	"github.com/upca/cricketsummary/internal/store"
)

// keeperRule makes the fake behave like BE: a stumping's fielder must be the
// keeper the server holds for the fielding side (keepers: innings id → player).
// An unknown keeper is refused too, the strictest the server can be.
func (f *fakeServer) keeperRule(fieldingInnings map[string]string) {
	stumped := devseed.ID("dismissal_types", "STUMPED")
	keepers := map[string]string{}
	f.refuse = func(method, path string, body []byte) map[string][]string {
		id := strings.TrimPrefix(path, "/innings/")
		if method == "PATCH" && !strings.Contains(id, "/") {
			var b map[string]any
			_ = json.Unmarshal(body, &b)
			k, _ := b["wicketkeeper_player_id"].(string)
			keepers[id] = k
		}
		if method != "PUT" || !strings.HasSuffix(path, "/batting") {
			return nil
		}
		var b struct {
			Entries []struct {
				How     string `json:"dismissal_type_id"`
				Fielder string `json:"fielder_player_id"`
			} `json:"entries"`
		}
		_ = json.Unmarshal(body, &b)
		for i, e := range b.Entries {
			if e.How == stumped && e.Fielder != keepers[fieldingInnings[strings.TrimSuffix(id, "/batting")]] {
				return map[string][]string{"entries." + string(rune('0'+i)) + ".fielder_player_id": {"A stumping must be credited to the innings wicketkeeper."}}
			}
		}
		return nil
	}
}

// stump turns batter 1 of innings 1 into a stumping by the given fielder.
func stump(t *testing.T, env *core.Env, r sample.Result, fielder string) {
	t.Helper()
	how := devseed.ID("dismissal_types", "STUMPED")
	var id string
	if err := env.DB.Reader().QueryRow("SELECT id FROM batting_entries WHERE innings_id = ? AND batting_position = 1 AND deleted_at IS NULL", r.InningsIDs[0]).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := env.UpdateBattingEntry(context.Background(), id, core.BattingEntryInput{BattingPosition: 1, PlayerID: r.PlayersA[0], DismissalTypeID: &how,
		FielderPlayerID: &fielder, BowlerPlayerID: &r.PlayersB[6], Runs: 54, Fours: 6, Sixes: 2}); err != nil {
		t.Fatal(err)
	}
}

func keeper(t *testing.T, env *core.Env, r sample.Result, inn int, player string) {
	t.Helper()
	team, start, finish, ov, w, closure := r.TeamBID, "11:40", "13:05", "19.2", 6, "target_reached"
	if err := env.UpdateInnings(context.Background(), r.InningsIDs[inn], core.InningsInput{InningsNumber: inn + 1, BattingTeamID: team, StartedAt: &start,
		FinishedAt: &finish, Overs: &ov, Wickets: &w, Status: "closed", Closure: &closure, WicketkeeperPlayerID: &player}); err != nil {
		t.Fatal(err)
	}
}

func enter(t *testing.T, env *core.Env) sample.Result {
	t.Helper()
	r, err := sample.Enter(context.Background(), env, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The fielding side's keeper is on the other innings, so the server must have
// every innings header before it judges any batting card.
func TestInningsHeadersGoBeforeSections(t *testing.T) {
	ctx := context.Background()
	db, env, e, f := setup(t, true)
	r := enter(t, env)
	stump(t, env, r, r.PlayersB[1]) // B[1] is innings 2's keeper: a correct card
	f.keeperRule(map[string]string{r.InningsIDs[0]: r.InningsIDs[1], r.InningsIDs[1]: r.InningsIDs[0]})
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "SELECT count(*) FROM outbox WHERE status NOT IN ('applied', 'cancelled')"); n != 0 {
		t.Fatalf("%d changes of a correct card were not accepted", n)
	}
}

// One refused card is the only thing marked rejected; the rest of the match
// is sent, nothing is lost, and correcting the card sends all that is left.
func TestRefusedBattingRejectsOnlyThatCard(t *testing.T) {
	ctx := context.Background()
	db, env, e, f := setup(t, true)
	r := enter(t, env)
	stump(t, env, r, r.PlayersB[1])
	keeper(t, env, r, 1, r.PlayersB[2]) // the keeper changed after the stumping was saved
	f.keeperRule(map[string]string{r.InningsIDs[0]: r.InningsIDs[1], r.InningsIDs[1]: r.InningsIDs[0]})
	rows := count(t, db, "SELECT (SELECT count(*) FROM batting_entries) + (SELECT count(*) FROM bowling_entries) + (SELECT count(*) FROM fall_of_wickets)")
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"match_squads", "innings", "bowling_entries", "innings_milestones"} {
		if n := count(t, db, "SELECT count(*) FROM outbox WHERE resource_type = ? AND status <> 'applied' AND status <> 'cancelled'", typ); n != 0 {
			t.Errorf("%d %s changes not sent because of a batting row", n, typ)
		}
	}
	if !slices.Contains(f.calls, "PUT /innings/"+r.InningsIDs[0]+"/bowling") || !slices.Contains(f.calls, "PUT /innings/"+r.InningsIDs[1]+"/batting") {
		t.Error("the sections after the refused card were not sent")
	}
	if slices.Contains(f.calls, "PUT /matches/"+r.MatchID+"/result") {
		t.Error("the result was sent for a card the server does not have")
	}
	// Only the row at fault carries the server's reason.
	if n := count(t, db, "SELECT count(*) FROM outbox WHERE status = 'rejected' AND error_code = 'DISMISSAL_RULE' AND resource_type = 'batting_entries'"); n != 1 {
		t.Errorf("%d rows carry the stumping error, want 1", n)
	}
	if n := count(t, db, "SELECT count(*) FROM outbox WHERE status = 'rejected' AND error_code = 'WAITING_ON_CORRECTION'"); n == 0 {
		t.Error("held rows do not say they are waiting")
	}

	// Correcting the row is enough: no Resend, and nothing was lost.
	stump(t, env, r, r.PlayersB[2])
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "SELECT count(*) FROM outbox WHERE status NOT IN ('applied', 'cancelled')"); n != 0 {
		t.Fatalf("%d changes left after the correction", n)
	}
	if !slices.Contains(f.calls, "PUT /matches/"+r.MatchID+"/result") || !slices.Contains(f.calls, "PUT /innings/"+r.InningsIDs[0]+"/fall-of-wickets") {
		t.Fatal("held parts not sent after the correction")
	}
	if n := count(t, db, "SELECT (SELECT count(*) FROM batting_entries) + (SELECT count(*) FROM bowling_entries) + (SELECT count(*) FROM fall_of_wickets)"); n != rows {
		t.Fatalf("card rows %d, want %d", n, rows)
	}
	if n := count(t, db, "SELECT count(*) FROM batting_entries WHERE l_sync_state <> 'synced'"); n != 0 {
		t.Fatalf("%d batting rows not clean", n)
	}
}

// A download must not replace a value the server refused: it is still listed
// under Rejected and Resend must send what the scorer entered.
func TestPullKeepsRejectedMatchEdit(t *testing.T) {
	ctx := context.Background()
	db, env, e, f := setup(t, true)
	r := enter(t, env)
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	env.ConfirmReview(r.MatchID)
	f.refuse = func(method, path string, _ []byte) map[string][]string {
		if method == "PATCH" && path == "/innings/"+r.InningsIDs[1] {
			return map[string][]string{"wicketkeeper_player_id": {"no"}}
		}
		return nil
	}
	keeper(t, env, r, 1, r.PlayersB[2])
	f.pulls = []apiclient.PullPage{{NextCursor: 70, Changes: []apiclient.Change{{Seq: 70, Type: "innings", ID: r.InningsIDs[1], Op: "upsert", Version: 5,
		Record: map[string]any{"id": r.InningsIDs[1], "match_id": r.MatchID, "innings_number": 2, "batting_team_id": r.TeamBID, "bowling_team_id": r.TeamAID,
			"wicketkeeper_player_id": r.PlayersB[1], "comments": "from server", "status": "closed", "version": 5}}}}}
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	var k, st, com string
	if err := db.Reader().QueryRow("SELECT wicketkeeper_player_id, l_sync_state, coalesce(comments, '') FROM innings WHERE id = ?", r.InningsIDs[1]).Scan(&k, &st, &com); err != nil {
		t.Fatal(err)
	}
	if k != r.PlayersB[2] || st != "rejected" || com != "from server" {
		t.Fatalf("keeper kept=%v state=%s comments=%q", k == r.PlayersB[2], st, com)
	}
	// Discard goes back to the server's version, not to nothing.
	var mid string
	_ = db.Reader().QueryRow("SELECT mutation_id FROM outbox WHERE status = 'rejected'").Scan(&mid)
	if err := e.Discard(ctx, mid); err != nil {
		t.Fatal(err)
	}
	_ = db.Reader().QueryRow("SELECT wicketkeeper_player_id FROM innings WHERE id = ?", r.InningsIDs[1]).Scan(&k)
	if k != r.PlayersB[1] {
		t.Fatal("discard did not restore the server's keeper")
	}
}

// Matches the previous version rejected as a whole recover: every change was
// marked rejected although the server had saved the match and its innings.
// Either correcting the sheet or Resend on any row sends everything.
func TestWhollyRejectedMatchRecovers(t *testing.T) {
	for name, resend := range map[string]bool{"correct the sheet": false, "resend": true} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			db, env, e, f := setup(t, true)
			r := enter(t, env)
			stump(t, env, r, r.PlayersB[1])
			keeper(t, env, r, 1, r.PlayersB[2])
			f.keeperRule(map[string]string{r.InningsIDs[0]: r.InningsIDs[1], r.InningsIDs[1]: r.InningsIDs[0]})
			if err := e.Cycle(ctx); err != nil {
				t.Fatal(err)
			}
			if err := db.Write(ctx, func(tx store.Tx) error {
				for _, q := range []string{"UPDATE outbox SET status = 'rejected', error_code = 'DISMISSAL_RULE' WHERE resource_type IN (" + sqlIn(MatchTypes) + ") AND status <> 'cancelled'",
					"UPDATE matches SET version = 3, l_sync_state = 'rejected'", "UPDATE innings SET version = 2, l_sync_state = 'rejected'",
					"UPDATE batting_entries SET l_sync_state = 'rejected'"} {
					if _, err := tx.ExecContext(ctx, q); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if resend {
				f.refuse = nil // the server now accepts the card
				var mid string
				_ = db.Reader().QueryRow("SELECT mutation_id FROM outbox WHERE status = 'rejected' AND resource_type = 'bowling_entries' LIMIT 1").Scan(&mid)
				if err := e.FixAndResend(ctx, mid); err != nil {
					t.Fatal(err)
				}
			} else {
				stump(t, env, r, r.PlayersB[2])
			}
			if err := e.Cycle(ctx); err != nil {
				t.Fatal(err)
			}
			if n := count(t, db, "SELECT count(*) FROM outbox WHERE status NOT IN ('applied', 'cancelled')"); n != 0 {
				t.Fatalf("%d changes left", n)
			}
			if n := count(t, db, "SELECT count(*) FROM innings WHERE l_sync_state <> 'synced'"); n != 0 {
				t.Fatalf("%d innings not clean", n)
			}
		})
	}
}

// The scorer may fill the card in any order: the second innings before the
// first, line 10 before line 1, then swap two batters. Lines never move and
// the server gets exactly what is on the card.
func TestCardFilledInAnyOrder(t *testing.T) {
	ctx := context.Background()
	db, env, e, f := setup(t, true)
	r := enter(t, env)
	A, B := r.PlayersA, r.PlayersB
	var ground string
	if err := db.Reader().QueryRow("SELECT ground_id FROM matches WHERE id = ?", r.MatchID).Scan(&ground); err != nil {
		t.Fatal(err)
	}
	ov, toss := 20, "bat"
	m, err := env.CreateMatch(ctx, core.MatchHeaderInput{TournamentID: r.TournamentID, TeamAID: r.TeamAID, TeamBID: r.TeamBID, MatchDate: "2026-12-30",
		GroundID: &ground, OversPerInnings: &ov, TossWinnerTeamID: &r.TeamAID, TossDecision: &toss})
	if err != nil {
		t.Fatal(err)
	}
	for team, ps := range map[string][]string{r.TeamAID: A, r.TeamBID: B} {
		if err := env.SetSquad(ctx, m, team, ps); err != nil {
			t.Fatal(err)
		}
	}
	type line struct {
		no     int
		player string
	}
	save := func(inn string, lines ...line) {
		t.Helper()
		ids := map[int]string{} // the sheet keeps the row's id on its line
		rows, err := db.Reader().Query("SELECT batting_position, id FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL", inn)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var no int
			var id string
			_ = rows.Scan(&no, &id)
			ids[no] = id
		}
		rows.Close()
		var in []core.BattingEntryInput
		for _, l := range lines {
			in = append(in, core.BattingEntryInput{ID: ids[l.no], BattingPosition: l.no, PlayerID: l.player})
		}
		if err := env.ReplaceBatting(ctx, inn, in); err != nil {
			t.Fatal(err)
		}
		if err := e.Cycle(ctx); err != nil {
			t.Fatal(err)
		}
		if n := count(t, db, "SELECT count(*) FROM outbox WHERE status NOT IN ('applied', 'cancelled')"); n != 0 {
			t.Fatalf("%d changes not synced", n)
		}
		var sent struct {
			Entries []struct {
				No     int    `json:"batting_position"`
				Player string `json:"player_id"`
			} `json:"entries"`
		}
		_ = json.Unmarshal(f.bodies["PUT /innings/"+inn+"/batting"], &sent)
		if len(sent.Entries) != len(lines) {
			t.Fatalf("sent %d rows, want %d", len(sent.Entries), len(lines))
		}
		for i, l := range lines {
			if sent.Entries[i].No != l.no || sent.Entries[i].Player != l.player {
				t.Fatalf("row %d sent on line %d, want %d", i, sent.Entries[i].No, l.no)
			}
		}
	}
	i2, err := env.CreateInnings(ctx, m, core.InningsInput{InningsNumber: 2, BattingTeamID: r.TeamBID, Status: "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	save(i2, line{10, B[9]})
	i1, err := env.CreateInnings(ctx, m, core.InningsInput{InningsNumber: 1, BattingTeamID: r.TeamAID, Status: "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	save(i1, line{10, A[9]})
	save(i1, line{4, A[3]}, line{10, A[9]})
	save(i1, line{1, A[0]}, line{4, A[3]}, line{10, A[9]})
	save(i1, line{1, A[9]}, line{4, A[3]}, line{10, A[0]})
	save(i1, line{2, A[9]})
	// Any order at all: random batters on random lines, over what is there.
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		nos, who := rnd.Perm(20), rnd.Perm(len(A))
		var card []line
		for i := range 1 + rnd.IntN(len(A)) {
			card = append(card, line{nos[i] + 1, A[who[i]]})
		}
		slices.SortFunc(card, func(a, b line) int { return a.no - b.no })
		save(i1, card...)
	}
}
