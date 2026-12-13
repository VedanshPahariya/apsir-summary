package core

import (
	"encoding/json"
	"testing"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/store"
)

func TestD8T1S1_MatchCreateLockAndStatus(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(true)
	_, err := h.env.CreateMatch(h.ctx, MatchHeaderInput{TournamentID: f.tournament, TeamAID: f.teamA, TeamBID: f.teamA, MatchDate: "2026-12-02"})
	if c := code(err); c != apperr.LocalValidation {
		t.Fatalf("same team twice: %s", c)
	}
	m, err := h.env.CanEdit(h.ctx, "matches", f.match)
	h.must(err)
	if m.Mode != ModeDirect {
		t.Fatalf("new match mode %+v", m)
	}
	if st := asStr(h.row("matches", f.match)["status"]); st != "draft" {
		t.Fatalf("status %s", st)
	}
	inn, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 1, BattingTeamID: f.teamA})
	h.must(err)
	if st := asStr(h.row("matches", f.match)["status"]); st != "draft" {
		t.Fatalf("status after empty innings %s", st)
	}
	h.must(h.env.ReplaceBatting(h.ctx, inn, []BattingEntryInput{{BattingPosition: 1, PlayerID: f.playersA[0]}}))
	if st := asStr(h.row("matches", f.match)["status"]); st != "in_progress" {
		t.Fatalf("status after first batting row %s", st)
	}
	h.must(h.env.SetResult(h.ctx, f.match, ResultInput{ResultTypeID: sp(ref("result_types", "NO_RESULT"))}))
	if st := asStr(h.row("matches", f.match)["status"]); st != "completed" {
		t.Fatalf("status after result %s", st)
	}
	// Zone defaults from the tournament.
	zt, err := h.env.CreateTournament(h.ctx, TournamentInput{Name: "Zone Cup", CompetitionCategoryID: ref("competition_categories", "ZONE"), ZoneID: sp(ref("zones", "DEV_AGRA"))})
	h.must(err)
	m2, err := h.env.CreateMatch(h.ctx, MatchHeaderInput{TournamentID: zt, TeamAID: f.teamA, TeamBID: f.teamB, MatchDate: "2026-12-03",
		OversPerInnings: ip(20), TossWinnerTeamID: sp(f.teamA), TossDecision: sp("bat"), GroundID: sp(f.ground)})
	h.must(err)
	if h.row("matches", m2)["zone_id"] != ref("zones", "DEV_AGRA") {
		t.Fatal("zone not defaulted from tournament")
	}
}

func TestD8T1S2_SquadsOfficialsResult(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(true)
	// 21st squad player: add 10 more to roster A first.
	var extra []string
	for i := 0; i < 10; i++ {
		p, err := h.env.CreatePlayer(h.ctx, PlayerInput{Name: "Extra " + itoa(i), DistrictID: ref("districts", "Lucknow (dev)"),
			PlayerTypeID: ref("player_types", "BATTER"), BattingStyleID: sp(ref("batting_styles", "LHB")), Age: 19})
		h.must(err)
		extra = append(extra, p)
	}
	h.must(h.env.AddPlayers(h.ctx, f.teamA, extra[:9])) // roster 20
	all := append(append([]string{}, f.playersA...), extra[:9]...)
	h.must(h.env.SetSquad(h.ctx, f.match, f.teamA, all)) // 20
	if c := code(h.env.SetSquad(h.ctx, f.match, f.teamA, append(all, extra[9]))); c != apperr.SquadFull {
		t.Fatalf("21st squad: %s", c)
	}
	if c := code(h.env.SetSquad(h.ctx, f.match, f.teamA, []string{f.playersB[0]})); c != apperr.LocalValidation {
		t.Fatalf("non-roster squad player: %s", c)
	}
	u1, _ := h.env.CreateMaster(h.ctx, "umpire", MasterInput{Name: "Umpire One"})
	if c := code(h.env.SetOfficials(h.ctx, f.match, OfficialsInput{Umpire1ID: &u1, Umpire2ID: &u1})); c != apperr.LocalValidation {
		t.Fatalf("same umpire: %s", c)
	}
	if c := code(h.env.SetResult(h.ctx, f.match, ResultInput{ResultTypeID: sp(ref("result_types", "TIE")), WinnerTeamID: &f.teamA})); c != apperr.LocalValidation {
		t.Fatalf("tie with winner: %s", c)
	}
	if c := code(h.env.SetResult(h.ctx, f.match, ResultInput{ResultTypeID: sp(ref("result_types", "WIN")), WinnerTeamID: &f.teamA})); c != apperr.LocalValidation {
		t.Fatalf("win without margin: %s", c)
	}
	h.must(h.env.SetResult(h.ctx, f.match, ResultInput{ResultTypeID: sp(ref("result_types", "WIN")), WinnerTeamID: &f.teamA,
		WinMargin: ip(7), WinMarginType: sp("wickets"), PlayerOfMatchID: &f.playersA[0]}))
	// Reordering a synced squad never collides on the server.
	h.confirmAll()
	rev := make([]string, len(all))
	for i := range all {
		rev[i] = all[len(all)-1-i]
	}
	h.must(h.env.SetSquad(h.ctx, f.match, f.teamA, rev))
	replayOnServer(t, h, "match_squads", "match_id", "", "player_id")
}

func TestD8T1S3_LockModes(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(false) // synced; lock held by this device
	m, _ := h.env.CanEdit(h.ctx, "matches", f.match)
	if m.Mode != ModeDirect || m.Reason != "lock_held" {
		t.Fatalf("holder mode %+v", m)
	}
	h.must(h.db.Write(h.ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(h.ctx, "UPDATE matches SET locked_device_id = 'another-device-000000000000000000000' WHERE id = ?", f.match)
		return err
	}))
	m, _ = h.env.CanEdit(h.ctx, "matches", f.match)
	if m.Mode != ModeReview {
		t.Fatalf("non-holder mode %+v", m)
	}
	err := h.env.SetOfficials(h.ctx, f.match, OfficialsInput{})
	e := apperr.From(err)
	if e == nil || e.Code != apperr.ReviewRequired || e.Extra["match_id"] != f.match {
		t.Fatalf("non-holder edit: %+v", e)
	}
	h.env.ConfirmReview(f.match)
	g, _ := h.env.CreateMaster(h.ctx, "scorer", MasterInput{Name: "Scorer Sahab"})
	h.must(h.env.SetOfficials(h.ctx, f.match, OfficialsInput{ScorerID: &g}))
	if n := h.count(`SELECT count(*) FROM outbox WHERE resource_id = ? AND status = 'pending'`, f.match); n != 1 {
		t.Fatalf("review edit not queued: %d", n)
	}
	h.must(h.db.Write(h.ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(h.ctx, "UPDATE matches SET status = 'finalized', locked_device_id = ? WHERE id = ?", testDevice, f.match)
		return err
	}))
	m, _ = h.env.CanEdit(h.ctx, "matches", f.match)
	if m.Mode != ModeReview || m.Reason != "finalized" {
		t.Fatalf("finalized mode %+v", m)
	}
	h.must(h.db.Write(h.ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(h.ctx, "UPDATE matches SET l_access_level = 'view', l_access_reason = 'grant' WHERE id = ?", f.match)
		return err
	}))
	m, _ = h.env.CanEdit(h.ctx, "matches", f.match)
	if m.Mode != ModeReadOnly {
		t.Fatalf("view-only mode %+v", m)
	}
}

func TestD8T2S1_InningsRules(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(true)
	_, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 1, BattingTeamID: f.teamA, CaptainPlayerID: &f.playersA[0]})
	h.must(err)
	if c := code(func() error {
		_, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 1, BattingTeamID: f.teamB})
		return err
	}()); c != apperr.LocalValidation {
		t.Fatalf("duplicate innings number: %s", c)
	}
	if c := code(func() error {
		_, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 2, BattingTeamID: f.teamB, CaptainPlayerID: &f.playersA[0]})
		return err
	}()); c != apperr.NotInSquad {
		t.Fatalf("captain outside batting squad: %s", c)
	}
	inn2, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 2, BattingTeamID: f.teamB})
	h.must(err)
	if h.row("innings", inn2)["bowling_team_id"] != f.teamA {
		t.Fatal("bowling team not derived")
	}
}

func card(ps []string, n int) []BattingEntryInput {
	out := make([]BattingEntryInput, n)
	for i := 0; i < n; i++ {
		out[i] = BattingEntryInput{BattingPosition: i + 1, PlayerID: ps[i]}
	}
	return out
}

func TestD8T2S2_BattingCardAndSwaps(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(true)
	// Grow team A to 21 rostered + squad 20.
	var extra []string
	for i := 0; i < 9; i++ {
		p, _ := h.env.CreatePlayer(h.ctx, PlayerInput{Name: "Bat " + itoa(i), DistrictID: ref("districts", "Unnao (dev)"),
			PlayerTypeID: ref("player_types", "BATTER"), BattingStyleID: sp(ref("batting_styles", "RHB")), Age: 22})
		extra = append(extra, p)
	}
	h.must(h.env.AddPlayers(h.ctx, f.teamA, extra))
	squadA := append(append([]string{}, f.playersA...), extra...)
	h.must(h.env.SetSquad(h.ctx, f.match, f.teamA, squadA))
	inn, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 1, BattingTeamID: f.teamA})
	h.must(err)
	h.must(h.env.ReplaceBatting(h.ctx, inn, card(squadA, 20)))
	over := append(card(squadA, 20), BattingEntryInput{BattingPosition: 21, PlayerID: f.playersB[0]})
	if c := code(h.env.ReplaceBatting(h.ctx, inn, over)); c != apperr.LocalValidation && c != apperr.NotInSquad {
		t.Fatalf("21 rows: %s", c)
	}
	h.confirmAll()

	// Swap positions 1 and 2 in the full synced card (a 2-cycle with no free
	// slot): the mutations must apply on the server in order without a clash.
	cur := h.rows(`SELECT id, batting_position, player_id FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY batting_position`, inn)
	entries := make([]BattingEntryInput, len(cur))
	for i, r := range cur {
		entries[i] = BattingEntryInput{ID: asStr(r["id"]), BattingPosition: int(asInt(r["batting_position"])), PlayerID: asStr(r["player_id"])}
	}
	entries[0].BattingPosition, entries[1].BattingPosition = 2, 1
	h.must(h.env.ReplaceBatting(h.ctx, inn, entries))
	replayOnServer(t, h, "batting_entries", "innings_id", "batting_position", "player_id")
	got := h.rows(`SELECT player_id FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY batting_position LIMIT 2`, inn)
	if got[0]["player_id"] != squadA[1] || got[1]["player_id"] != squadA[0] {
		t.Fatalf("swap result %+v", got)
	}
	// Rotate the whole card by one (a 20-cycle).
	h.confirmAll()
	cur = h.rows(`SELECT id, batting_position, player_id FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL`, inn)
	entries = entries[:0]
	for _, r := range cur {
		entries = append(entries, BattingEntryInput{ID: asStr(r["id"]), BattingPosition: int(asInt(r["batting_position"]))%20 + 1, PlayerID: asStr(r["player_id"])})
	}
	h.must(h.env.ReplaceBatting(h.ctx, inn, entries))
	replayOnServer(t, h, "batting_entries", "innings_id", "batting_position", "player_id")
	// Swap two players between kept rows (unique player_id cycle).
	h.confirmAll()
	cur = h.rows(`SELECT id, batting_position, player_id FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY batting_position`, inn)
	entries = entries[:0]
	for _, r := range cur {
		entries = append(entries, BattingEntryInput{ID: asStr(r["id"]), BattingPosition: int(asInt(r["batting_position"])), PlayerID: asStr(r["player_id"])})
	}
	entries[3].PlayerID, entries[4].PlayerID = entries[4].PlayerID, entries[3].PlayerID
	h.must(h.env.ReplaceBatting(h.ctx, inn, entries))
	replayOnServer(t, h, "batting_entries", "innings_id", "batting_position", "player_id")
}

func TestD8T2S3_BowlingFOWAndOvers(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(true)
	inn, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 1, BattingTeamID: f.teamA})
	h.must(err)
	h.must(h.env.ReplaceBowling(h.ctx, inn, []BowlingEntryInput{{BowlingOrder: 1, PlayerID: f.playersB[0], Overs: "4.2", RunsConceded: 30}}))
	b := h.rows(`SELECT id, legal_balls FROM bowling_entries WHERE innings_id = ?`, inn)
	if asInt(b[0]["legal_balls"]) != 26 {
		t.Fatalf("4.2 stored as %v", b[0]["legal_balls"])
	}
	if c := code(h.env.ReplaceBowling(h.ctx, inn, []BowlingEntryInput{{BowlingOrder: 1, PlayerID: f.playersB[0], Overs: "4.6"}})); c != apperr.LocalValidation {
		t.Fatalf("4.6 accepted: %s", c)
	}
	h.must(h.env.ReplaceBatting(h.ctx, inn, []BattingEntryInput{
		{BattingPosition: 1, PlayerID: f.playersA[0], DismissalTypeID: sp(ref("dismissal_types", "BOWLED")), BowlerPlayerID: &f.playersB[0], Runs: 10},
		{BattingPosition: 2, PlayerID: f.playersA[1], DismissalTypeID: sp(ref("dismissal_types", "NOT_OUT")), Runs: 4},
	}))
	be := h.rows(`SELECT id, player_id FROM batting_entries WHERE innings_id = ? ORDER BY batting_position`, inn)
	if c := code(h.env.ReplaceFallOfWickets(h.ctx, inn, []FOWInput{{WicketNumber: 1, Score: 12, OutgoingBattingEntryID: sp(asStr(be[1]["id"]))}})); c != apperr.LocalValidation {
		t.Fatalf("FOW of a not-out batter: %s", c)
	}
	h.must(h.env.ReplaceFallOfWickets(h.ctx, inn, []FOWInput{{WicketNumber: 1, Score: 12, Over: sp("2.1"), OutgoingBattingEntryID: sp(asStr(be[0]["id"]))}}))
	fow := h.rows(`SELECT at_balls FROM fall_of_wickets WHERE innings_id = ?`, inn)
	if asInt(fow[0]["at_balls"]) != 13 {
		t.Fatalf("FOW over stored as %v", fow[0]["at_balls"])
	}
	h.must(h.env.ReplaceTeamMilestones(h.ctx, inn, []MilestoneInput{{MilestoneRuns: 50, Minutes: ip(30), Balls: ip(28)}}))
	if c := code(h.env.ReplaceTeamMilestones(h.ctx, inn, []MilestoneInput{{MilestoneRuns: 75}})); c != apperr.LocalValidation {
		t.Fatalf("milestone 75: %s", c)
	}
	h.must(h.env.ReplaceOvers(h.ctx, inn, []OverInput{{OverNumber: 1, Runs: 6, BowlerPlayerID: &f.playersB[0]}, {OverNumber: 2, Runs: 4}}))
	h.must(h.env.SetExtras(h.ctx, inn, ExtrasInput{Byes: 1, Wides: 2}))
	// Re-ordering the batting card keeps the FOW link to the outgoing batter.
	h.confirmAll()
	h.must(h.env.ReplaceBatting(h.ctx, inn, []BattingEntryInput{
		{ID: asStr(be[1]["id"]), BattingPosition: 1, PlayerID: f.playersA[1], DismissalTypeID: sp(ref("dismissal_types", "NOT_OUT")), Runs: 4},
		{ID: asStr(be[0]["id"]), BattingPosition: 2, PlayerID: f.playersA[0], DismissalTypeID: sp(ref("dismissal_types", "BOWLED")), BowlerPlayerID: &f.playersB[0], Runs: 10},
	}))
	link := h.rows(`SELECT b.player_id FROM fall_of_wickets f JOIN batting_entries b ON b.id = f.outgoing_batting_entry_id
		WHERE f.innings_id = ? AND f.deleted_at IS NULL AND b.deleted_at IS NULL`, inn)
	if len(link) != 1 || link[0]["player_id"] != f.playersA[0] {
		t.Fatalf("FOW link lost: %+v", link)
	}
	replayOnServer(t, h, "batting_entries", "innings_id", "batting_position", "player_id")
	replayOnServer(t, h, "fall_of_wickets", "innings_id", "wicket_number", "outgoing_batting_entry_id")
}

func TestD8T3S1_LocalRevisions(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(false)
	before := h.count(`SELECT count(*) FROM local_revisions`)
	h.must(h.env.UpdateMatchHeader(h.ctx, f.match, MatchHeaderInput{TournamentID: f.tournament, TeamAID: f.teamA, TeamBID: f.teamB,
		MatchDate: "2026-12-01", OversPerInnings: ip(50), TossWinnerTeamID: sp(f.teamA), TossDecision: sp("bat"), GroundID: sp(f.ground)}))
	revs := h.rows(`SELECT * FROM local_revisions ORDER BY id`)
	if len(revs) != before+1 {
		t.Fatalf("want exactly one new revision, got %d", len(revs)-before)
	}
	r := revs[len(revs)-1]
	var changed []string
	var b, a map[string]any
	_ = json.Unmarshal([]byte(asStr(r["changed_fields"])), &changed)
	_ = json.Unmarshal([]byte(asStr(r["before"])), &b)
	_ = json.Unmarshal([]byte(asStr(r["after"])), &a)
	if len(changed) != 1 || changed[0] != "overs_per_innings" || b["overs_per_innings"] != float64(20) || a["overs_per_innings"] != float64(50) {
		t.Fatalf("revision %+v", r)
	}
	if r["user_id"] != testUser || r["device_id"] != testDevice || r["match_id"] != f.match || r["mutation_id"] == nil {
		t.Fatalf("revision attribution %+v", r)
	}
	if err := h.db.Write(h.ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(h.ctx, "UPDATE local_revisions SET user_id = 'x'")
		return err
	}); err == nil {
		t.Fatal("revisions are not append-only")
	}
}

// enterT20 enters a consistent innings through commands; values are checked
// against hand-computed be_v1 results (D4.T2.S1 / D8.T3.S2).
func enterT20(t *testing.T, h *harness, f matchFixture) string {
	inn, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 1, BattingTeamID: f.teamA, StartedAt: sp("10:00"),
		FinishedAt: sp("11:22"), DurationMinutes: ip(82), Overs: sp("20"), Wickets: ip(3), Status: "closed", Closure: sp("overs_complete")})
	h.must(err)
	bowled, caught, runout, notout := sp(ref("dismissal_types", "BOWLED")), sp(ref("dismissal_types", "CAUGHT")), sp(ref("dismissal_types", "RUN_OUT")), sp(ref("dismissal_types", "NOT_OUT"))
	B := f.playersB
	h.must(h.env.ReplaceBatting(h.ctx, inn, []BattingEntryInput{
		{BattingPosition: 1, PlayerID: f.playersA[0], DismissalTypeID: caught, FielderPlayerID: &B[3], BowlerPlayerID: &B[0], Runs: 54, Balls: ip(38), Minutes: ip(50), Fours: 6, Sixes: 2,
			Milestones: []MilestoneInput{{MilestoneRuns: 50, Balls: ip(35), Minutes: ip(45)}}},
		{BattingPosition: 2, PlayerID: f.playersA[1], DismissalTypeID: bowled, BowlerPlayerID: &B[1], Runs: 31, Balls: ip(25), Fours: 4},
		{BattingPosition: 3, PlayerID: f.playersA[2], DismissalTypeID: runout, FielderPlayerID: &B[5], Runs: 12, Balls: ip(14), Fours: 1},
		{BattingPosition: 4, PlayerID: f.playersA[3], DismissalTypeID: notout, Runs: 40, Balls: ip(30), Fours: 3, Sixes: 1},
		{BattingPosition: 5, PlayerID: f.playersA[4], DismissalTypeID: notout, Runs: 7, Balls: ip(13)},
	}))
	// runs by bat 144; extras b2 lb3 wd5 nb1 = 11; penalty 0; grand 155.
	h.must(h.env.SetExtras(h.ctx, inn, ExtrasInput{Byes: 2, LegByes: 3, Wides: 5, NoBalls: 1}))
	// Bowlers: runs 150 (= 155 − byes − leg byes), wickets 2, wides 5, no-balls 1, 120 balls.
	h.must(h.env.ReplaceBowling(h.ctx, inn, []BowlingEntryInput{
		{BowlingOrder: 1, PlayerID: B[0], Overs: "4", RunsConceded: 32, Wickets: 1, Wides: 2},
		{BowlingOrder: 2, PlayerID: B[1], Overs: "4", RunsConceded: 28, Wickets: 1, Wides: 1, NoBalls: 1},
		{BowlingOrder: 3, PlayerID: B[2], Overs: "4", RunsConceded: 35, Wickets: 0, Wides: 2},
		{BowlingOrder: 4, PlayerID: B[3], Overs: "4", RunsConceded: 25, Maidens: 0},
		{BowlingOrder: 5, PlayerID: B[4], Overs: "4", RunsConceded: 30},
	}))
	be := h.rows(`SELECT id FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY batting_position`, inn)
	h.must(h.env.ReplaceFallOfWickets(h.ctx, inn, []FOWInput{
		{WicketNumber: 1, Score: 60, Over: sp("6.4"), OutgoingBattingEntryID: sp(asStr(be[1]["id"]))},
		{WicketNumber: 2, Score: 88, Over: sp("10.2"), OutgoingBattingEntryID: sp(asStr(be[2]["id"]))},
		{WicketNumber: 3, Score: 101, Over: sp("13.1"), OutgoingBattingEntryID: sp(asStr(be[0]["id"]))},
	}))
	h.must(h.env.ReplaceTeamMilestones(h.ctx, inn, []MilestoneInput{{MilestoneRuns: 50, Minutes: ip(25), Balls: ip(33)}, {MilestoneRuns: 100, Minutes: ip(52), Balls: ip(78)}, {MilestoneRuns: 150, Minutes: ip(79), Balls: ip(116)}}))
	return inn
}

func TestD8T3S2_LCalcMatchesHandValues(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(true)
	inn := enterT20(t, h, f)
	r := h.row("innings", inn)
	var calc map[string]any
	h.must(json.Unmarshal([]byte(asStr(r["l_calc"])), &calc))
	want := map[string]any{"runs_by_bat": 144.0, "extras_total": 11.0, "grand_total": 155.0, "computed_wickets": 3.0,
		"bowler_credited": 2.0, "other_dismissals": 1.0, "bowling_extras_runs": 5.0, "bowling_totals_runs": 155.0,
		"bowling_totals_wickets": 3.0, "bowling_totals_balls": 120.0, "balls_for_rate": 120.0,
		"run_rate": "7.75", "runs_per_wicket": "51.67", "duration_from_times": 82.0, "formula_set": "be_v1"}
	for k, v := range want {
		if calc[k] != v {
			t.Errorf("l_calc %s = %v, want %v", k, calc[k], v)
		}
	}
	if r["l_calc_formula_set"] != "be_v1" {
		t.Fatal("formula set not stored")
	}
	// The fixture is consistent: no warnings except the missing result.
	in, _, err := LoadInningsInput(h.ctx, h.db.Reader(), inn)
	h.must(err)
	findings := formulas.BEv1.Consistency(formulas.BEv1, formulas.MatchInput{OversPerInnings: ip(20), ResultEntered: false, Innings: []formulas.InningsInput{in}})
	if len(findings) != 1 || findings[0].Code != formulas.ResultMissing {
		t.Fatalf("fixture findings %+v", findings)
	}
	// Switching the active set recalculates every innings.
	restore, err := formulas.UseForTest("owner_v1")
	h.must(err)
	defer restore()
	n, err := RecalcAll(h.ctx, h.env)
	h.must(err)
	if n != 1 || h.row("innings", inn)["l_calc_formula_set"] != "owner_v1" {
		t.Fatalf("recalc %d, set %v", n, h.row("innings", inn)["l_calc_formula_set"])
	}
	if n, _ := RecalcAll(h.ctx, h.env); n != 0 {
		t.Fatal("recalc not idempotent")
	}
}
