package rules

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sp(s string) *string { return &s }
func ip(n int) *int       { return &n }

func ref() RefData {
	return RefData{
		Zones:         map[string]bool{"z1": true, "z2": true, "zOld": false},
		Districts:     map[string]bool{"d1": true, "dOld": false},
		BattingStyles: map[string]bool{"rhb": true, "lhb": true},
		BowlingTypes:  map[string]bool{"raf": true, "raob": true, "lao": true, "bOld": false},
		Categories:    map[string]CategoryFlags{"zone": {Active: true, RequiresZone: true}, "inter": {Active: true}},
		PlayerTypes: map[string]PlayerTypeFlags{
			"batter": {Active: true, RequiresBattingStyle: true},
			"bowler": {Active: true, RequiresBowlingType: true},
		},
		Dismissals: map[string]DismissalFlags{
			"bowled":  {Active: true, IsOut: true, CountsAsWicket: true, CreditedToBowler: true, BowlerRule: RuleRequired, FielderRule: RuleForbidden},
			"caught":  {Active: true, IsOut: true, CountsAsWicket: true, CreditedToBowler: true, BowlerRule: RuleRequired, FielderRule: RuleRequired},
			"stumped": {Active: true, IsOut: true, CountsAsWicket: true, CreditedToBowler: true, BowlerRule: RuleRequired, FielderRule: RuleRequired, FielderMustBeKeeper: true},
			"runout":  {Active: true, IsOut: true, CountsAsWicket: true, BowlerRule: RuleForbidden, FielderRule: RuleOptional},
			"notout":  {Active: true, BowlerRule: RuleForbidden, FielderRule: RuleForbidden},
		},
		Results: map[string]ResultFlags{
			"win": {Active: true, RequiresWinner: true, AllowsMargin: true},
			"tie": {Active: true},
		},
	}
}

func wantErr(t *testing.T, err error, code, field string) {
	t.Helper()
	e, ok := AsError(err)
	if !ok {
		t.Fatalf("want %s on %s, got %v", code, field, err)
	}
	if e.Code != code || !e.Has(field) {
		t.Fatalf("want %s on %s, got %v", code, field, err)
	}
}

func wantOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// D3.T1.S2: rules read flags, never codes.
func TestD3T1S2_NoDismissalCodesInRules(t *testing.T) {
	codes := []string{"BOWLED", "CAUGHT", "STUMPED", "RUN_OUT", "LBW", "HIT_WICKET", "RETIRED", "NOT_OUT", "TIMED_OUT", "OTF", "BATTER", "BOWLER", "INTER_DISTRICT", "\"WIN\"", "\"TIE\""}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, c := range codes {
			if strings.Contains(string(b), c) {
				t.Errorf("%s mentions reference code %s", f, c)
			}
		}
	}
}

func TestD3T2S1_MasterRules(t *testing.T) {
	wantOK(t, ValidateSimpleMaster(SimpleMaster{Name: "Green Park"}))
	wantErr(t, ValidateSimpleMaster(SimpleMaster{Name: "G"}), CodeValidationFailed, "name")
	if NormalizeName("  Abhishek   Kumar ") != "Abhishek Kumar" {
		t.Fatal("normalize")
	}

	good := Tournament{Name: "UP T20", CompetitionCategoryID: "zone", ZoneID: sp("z1"), StartDate: sp("2026-01-01"), EndDate: sp("2026-01-05")}
	wantOK(t, ValidateTournament(good, nil, ref()))
	noZone := good
	noZone.ZoneID = nil
	wantErr(t, ValidateTournament(noZone, nil, ref()), CodeValidationFailed, "zone_id")
	inter := noZone
	inter.CompetitionCategoryID = "inter"
	wantOK(t, ValidateTournament(inter, nil, ref()))
	backwards := good
	backwards.EndDate = sp("2025-12-31")
	wantErr(t, ValidateTournament(backwards, nil, ref()), CodeValidationFailed, "end_date")
	oldZone := good
	oldZone.ZoneID = sp("zOld")
	wantErr(t, ValidateTournament(oldZone, nil, ref()), CodeValidationFailed, "zone_id")
	wantOK(t, ValidateTournament(oldZone, &oldZone, ref())) // already stored: stays valid
}

func TestD3T2S1_PlayerRules(t *testing.T) {
	today := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	bat := Player{Name: "Ravi Kumar", DistrictID: "d1", PlayerTypeID: "batter", BattingStyleID: sp("rhb"), Age: 21, DateOfBirth: sp("2005-04-01")}
	wantOK(t, ValidatePlayer(bat, nil, ref(), today))

	b := bat
	b.BattingStyleID = nil
	wantErr(t, ValidatePlayer(b, nil, ref(), today), CodeValidationFailed, "batting_style_id")
	b = bat
	b.BowlingTypeIDs = []string{"raf"}
	wantErr(t, ValidatePlayer(b, nil, ref(), today), CodeValidationFailed, "bowling_type_ids")
	b = bat
	b.Age = 4
	wantErr(t, ValidatePlayer(b, nil, ref(), today), CodeValidationFailed, "age")
	b.Age = 81
	wantErr(t, ValidatePlayer(b, nil, ref(), today), CodeValidationFailed, "age")
	b = bat
	b.DateOfBirth = sp("2026-12-10")
	wantErr(t, ValidatePlayer(b, nil, ref(), today), CodeValidationFailed, "date_of_birth")
	b = bat
	b.DistrictID = "dOld"
	wantErr(t, ValidatePlayer(b, nil, ref(), today), CodeValidationFailed, "district_id")

	bowl := Player{Name: "Kuldeep", DistrictID: "d1", PlayerTypeID: "bowler", BowlingTypeIDs: []string{"lao"}, Age: 25}
	wantOK(t, ValidatePlayer(bowl, nil, ref(), today))
	bw := bowl
	bw.BowlingTypeIDs = nil
	wantErr(t, ValidatePlayer(bw, nil, ref(), today), CodeValidationFailed, "bowling_type_ids")
	bw.BowlingTypeIDs = []string{"lao", "lao"}
	wantErr(t, ValidatePlayer(bw, nil, ref(), today), CodeValidationFailed, "bowling_type_ids.1")
	bw.BowlingTypeIDs = []string{"lao", "raf", "raob"}
	wantErr(t, ValidatePlayer(bw, nil, ref(), today), CodeTooManyBowlingTypes, "bowling_type_ids")
	bw.BowlingTypeIDs = []string{"lao", "raf"}
	wantOK(t, ValidatePlayer(bw, nil, ref(), today))
}

// An all-rounder is a player type with both flags: batting style and bowling
// type are each required, with no rule reading the type's code.
func TestPlayerRules_AllRounder(t *testing.T) {
	today := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	r := ref()
	r.PlayerTypes["allrounder"] = PlayerTypeFlags{Active: true, RequiresBattingStyle: true, RequiresBowlingType: true}
	p := Player{Name: "Ravi Kumar", DistrictID: "d1", PlayerTypeID: "allrounder", BattingStyleID: sp("rhb"), BowlingTypeIDs: []string{"raf"}, Age: 22}
	wantOK(t, ValidatePlayer(p, nil, r, today))
	x := p
	x.BattingStyleID = nil
	wantErr(t, ValidatePlayer(x, nil, r, today), CodeValidationFailed, "batting_style_id")
	x = p
	x.BowlingTypeIDs = nil
	wantErr(t, ValidatePlayer(x, nil, r, today), CodeValidationFailed, "bowling_type_ids")
}

func TestD3T2S1_TeamRules(t *testing.T) {
	wantOK(t, ValidateTeam(Team{TeamName: "Kanpur XI", ShortName: sp("KXI"), ZoneID: sp("z1")}, nil, ref()))
	wantErr(t, ValidateTeam(Team{TeamName: "K"}, nil, ref()), CodeValidationFailed, "team_name")
	wantErr(t, ValidateTeam(Team{TeamName: "Kanpur XI", ShortName: sp(strings.Repeat("x", 21))}, nil, ref()), CodeValidationFailed, "short_name")
}

func TestD3T2S2_RosterAndSquad(t *testing.T) {
	existing := map[string]int{}
	ids := make([]string, 20)
	for i := range ids {
		ids[i] = "p" + itoa(i)
	}
	slots, err := PlanSlotAdd(CodeTeamFull, "player_ids", existing, ids)
	wantOK(t, err)
	if len(slots) != 20 || slots["p0"] != 1 || slots["p19"] != 20 {
		t.Fatalf("slots %v", slots)
	}
	for id, s := range slots {
		existing[id] = s
	}
	_, err = PlanSlotAdd(CodeTeamFull, "player_ids", existing, []string{"p20"})
	wantErr(t, err, CodeTeamFull, "player_ids")

	// Gaps are filled first.
	gappy := map[string]int{"a": 1, "b": 3, "c": 5}
	slots, err = PlanSlotAdd(CodeTeamFull, "player_ids", gappy, []string{"x", "y", "z"})
	wantOK(t, err)
	if slots["x"] != 2 || slots["y"] != 4 || slots["z"] != 6 {
		t.Fatalf("gap fill %v", slots)
	}
	_, err = PlanSlotAdd(CodeTeamFull, "player_ids", gappy, []string{"a"})
	wantErr(t, err, CodeValidationFailed, "player_ids.0")

	roster := map[string]bool{"a": true, "b": true}
	wantOK(t, ValidateSquad([]string{"a", "b"}, roster, true))
	wantErr(t, ValidateSquad([]string{"a", "q"}, roster, true), CodeValidationFailed, "player_ids.1")
	wantErr(t, ValidateSquad(append(ids, "p20"), nil, false), CodeSquadFull, "player_ids")
}

func TestD3T2S3_MatchHeaderOfficialsResult(t *testing.T) {
	h := MatchHeader{TournamentID: "t1", TeamAID: "A", TeamBID: "B", MatchDate: "2026-12-01", OversPerInnings: ip(20), TossWinnerTeamID: sp("A"), TossDecision: sp("bat"), MatchTime: sp("09:30"), GroundID: sp("g1")}
	wantOK(t, ValidateMatchHeader(h, nil, ref()))
	// Overs, ground and both toss fields are required (create and edit).
	x := h
	x.OversPerInnings = nil
	wantErr(t, ValidateMatchHeader(x, nil, ref()), CodeValidationFailed, "overs_per_innings")
	x = h
	x.GroundID = nil
	wantErr(t, ValidateMatchHeader(x, nil, ref()), CodeValidationFailed, "ground_id")
	x = h
	x.TossWinnerTeamID = nil
	wantErr(t, ValidateMatchHeader(x, nil, ref()), CodeValidationFailed, "toss_winner_team_id")
	x = h
	x.TossDecision = nil
	wantErr(t, ValidateMatchHeader(x, nil, ref()), CodeValidationFailed, "toss_decision")
	x = h
	x.TeamBID = "A"
	wantErr(t, ValidateMatchHeader(x, nil, ref()), CodeValidationFailed, "team_b_id")
	x = h
	x.TossWinnerTeamID = sp("C")
	wantErr(t, ValidateMatchHeader(x, nil, ref()), CodeValidationFailed, "toss_winner_team_id")
	x = h
	x.OversPerInnings = ip(0)
	wantErr(t, ValidateMatchHeader(x, nil, ref()), CodeValidationFailed, "overs_per_innings")
	x.OversPerInnings = ip(1000)
	wantErr(t, ValidateMatchHeader(x, nil, ref()), CodeValidationFailed, "overs_per_innings")
	x = h
	x.MatchDate = "2026-13-01"
	wantErr(t, ValidateMatchHeader(x, nil, ref()), CodeValidationFailed, "match_date")

	wantOK(t, ValidateOfficials(Officials{Umpire1ID: sp("u1"), Umpire2ID: sp("u2")}))
	wantErr(t, ValidateOfficials(Officials{Umpire1ID: sp("u1"), Umpire2ID: sp("u1")}), CodeValidationFailed, "umpire_2_id")

	squads := map[string]bool{"pA": true}
	wantOK(t, ValidateResult(Result{ResultTypeID: sp("win"), WinnerTeamID: sp("A"), WinMargin: ip(5), WinMarginType: sp("wickets"), PlayerOfMatchID: sp("pA")}, nil, "A", "B", squads, ref()))
	wantErr(t, ValidateResult(Result{ResultTypeID: sp("tie"), WinnerTeamID: sp("A")}, nil, "A", "B", squads, ref()), CodeValidationFailed, "winner_team_id")
	wantErr(t, ValidateResult(Result{ResultTypeID: sp("win"), WinnerTeamID: sp("A")}, nil, "A", "B", squads, ref()), CodeValidationFailed, "win_margin")
	wantErr(t, ValidateResult(Result{ResultTypeID: sp("win")}, nil, "A", "B", squads, ref()), CodeValidationFailed, "winner_team_id")
	wantErr(t, ValidateResult(Result{ResultTypeID: sp("win"), WinnerTeamID: sp("C"), WinMargin: ip(1), WinMarginType: sp("runs")}, nil, "A", "B", squads, ref()), CodeValidationFailed, "winner_team_id")
	wantErr(t, ValidateResult(Result{ResultTypeID: sp("tie"), PlayerOfMatchID: sp("nobody")}, nil, "A", "B", squads, ref()), CodeNotInSquad, "player_of_match_id")
	wantOK(t, ValidateResult(Result{ResultTypeID: sp("tie")}, nil, "A", "B", squads, ref()))
}

func mctx() MatchCtx {
	return MatchCtx{
		TeamAID: "A", TeamBID: "B",
		Squads:         map[string]map[string]bool{"A": {"a1": true, "a2": true, "ak": true}, "B": {"b1": true, "b2": true, "bk": true}},
		InningsNumbers: map[int]string{1: "inn1"},
	}
}

func ictx() InningsCtx {
	m := mctx()
	return InningsCtx{BattingSquad: m.Squads["A"], BowlingSquad: m.Squads["B"], KeeperID: sp("bk")}
}

func TestD3T2S4_InningsRules(t *testing.T) {
	in := Innings{InningsNumber: 2, BattingTeamID: "B", BowlingTeamID: "A", CaptainPlayerID: sp("b1"), WicketkeeperPlayerID: sp("bk"), StartedAt: sp("14:00"), Status: "in_progress"}
	wantOK(t, ValidateInnings(in, "inn2", mctx()))
	x := in
	x.InningsNumber = 1
	wantErr(t, ValidateInnings(x, "inn2", mctx()), CodeValidationFailed, "innings_number")
	wantOK(t, ValidateInnings(x, "inn1", mctx())) // updating itself
	x = in
	x.InningsNumber = 5
	wantErr(t, ValidateInnings(x, "inn2", mctx()), CodeValidationFailed, "innings_number")
	x = in
	x.BattingTeamID = "C"
	wantErr(t, ValidateInnings(x, "inn2", mctx()), CodeValidationFailed, "batting_team_id")
	x = in
	x.BowlingTeamID = "B"
	wantErr(t, ValidateInnings(x, "inn2", mctx()), CodeValidationFailed, "bowling_team_id")
	x = in
	x.CaptainPlayerID = sp("a1")
	wantErr(t, ValidateInnings(x, "inn2", mctx()), CodeNotInSquad, "captain_player_id")
	x = in
	x.WicketkeeperPlayerID = sp("a2")
	wantErr(t, ValidateInnings(x, "inn2", mctx()), CodeNotInSquad, "wicketkeeper_player_id")
	x = in
	x.Byes = 1000
	wantErr(t, ValidateInnings(x, "inn2", mctx()), CodeValidationFailed, "byes")
	wantErr(t, ValidateExtras(0, -1, 0, 0, 0), CodeValidationFailed, "leg_byes")
	wantOK(t, ValidateExtras(0, 0, 999, 0, 5))
}

func TestD3T2S4_BattingRules(t *testing.T) {
	r, c := ref(), ictx()
	good := []BattingEntry{
		{BattingPosition: 1, PlayerID: "a1", DismissalTypeID: sp("caught"), FielderPlayerID: sp("b1"), BowlerPlayerID: sp("b1"), Runs: 60, Balls: ip(40), Minutes: ip(70), Fours: 6, Sixes: 2,
			Milestones: []BatterMilestone{{MilestoneRuns: 50, Balls: ip(35), Minutes: ip(60)}}}, // caught and bowled allowed
		{BattingPosition: 2, PlayerID: "a2", DismissalTypeID: sp("stumped"), FielderPlayerID: sp("bk"), BowlerPlayerID: sp("b2"), Runs: 4},
		{BattingPosition: 3, PlayerID: "ak"}, // did not bat
	}
	wantOK(t, ValidateBattingCard(good, c, r))

	mut := func(f func(e []BattingEntry)) []BattingEntry {
		cp := make([]BattingEntry, len(good))
		copy(cp, good)
		f(cp)
		return cp
	}
	cases := []struct {
		name, code, field string
		entries           []BattingEntry
	}{
		{"duplicate position", CodeValidationFailed, "entries.1.batting_position", mut(func(e []BattingEntry) { e[1].BattingPosition = 1 })},
		{"position 21", CodeValidationFailed, "entries.2.batting_position", mut(func(e []BattingEntry) { e[2].BattingPosition = 21 })},
		{"duplicate player", CodeValidationFailed, "entries.1.player_id", mut(func(e []BattingEntry) { e[1].PlayerID = "a1" })},
		{"batter not in squad", CodeNotInSquad, "entries.2.player_id", mut(func(e []BattingEntry) { e[2].PlayerID = "b1" })},
		{"bowled with fielder", CodeDismissalRule, "entries.0.fielder_player_id", mut(func(e []BattingEntry) { e[0].DismissalTypeID = sp("bowled") })},
		{"caught without fielder", CodeDismissalRule, "entries.0.fielder_player_id", mut(func(e []BattingEntry) { e[0].FielderPlayerID = nil })},
		{"bowled without bowler", CodeDismissalRule, "entries.0.bowler_player_id", mut(func(e []BattingEntry) {
			e[0].DismissalTypeID, e[0].FielderPlayerID, e[0].BowlerPlayerID = sp("bowled"), nil, nil
		})},
		{"run out with bowler", CodeDismissalRule, "entries.0.bowler_player_id", mut(func(e []BattingEntry) { e[0].DismissalTypeID = sp("runout") })},
		{"stumped by non-keeper", CodeDismissalRule, "entries.1.fielder_player_id", mut(func(e []BattingEntry) { e[1].FielderPlayerID = sp("b1") })},
		{"stumped by substitute name", CodeDismissalRule, "entries.1.fielder_player_id", mut(func(e []BattingEntry) { e[1].FielderPlayerID, e[1].FielderName = nil, sp("Sub") })},
		{"bowler not in bowling squad", CodeNotInSquad, "entries.0.bowler_player_id", mut(func(e []BattingEntry) { e[0].BowlerPlayerID = sp("a2") })},
		{"fielder not in bowling squad", CodeNotInSquad, "entries.0.fielder_player_id", mut(func(e []BattingEntry) { e[0].FielderPlayerID = sp("a2") })},
		{"boundaries exceed runs", CodeValidationFailed, "entries.1.runs", mut(func(e []BattingEntry) { e[1].Fours = 2 })},
		{"balls below boundaries", CodeValidationFailed, "entries.0.balls", mut(func(e []BattingEntry) { e[0].Balls = ip(7) })},
		{"milestone above runs", CodeValidationFailed, "entries.1.milestones.0.milestone_runs", mut(func(e []BattingEntry) { e[1].Milestones = []BatterMilestone{{MilestoneRuns: 50}} })},
		{"milestone not multiple of 50", CodeValidationFailed, "entries.0.milestones.0.milestone_runs", mut(func(e []BattingEntry) { e[0].Milestones = []BatterMilestone{{MilestoneRuns: 75}} })},
		{"milestone balls above batter", CodeValidationFailed, "entries.0.milestones.0.balls", mut(func(e []BattingEntry) { e[0].Milestones = []BatterMilestone{{MilestoneRuns: 50, Balls: ip(41)}} })},
		{"bowler on did-not-bat row", CodeDismissalRule, "entries.2.dismissal_type_id", mut(func(e []BattingEntry) { e[2].BowlerPlayerID = sp("b1") })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { wantErr(t, ValidateBattingCard(tc.entries, c, r), tc.code, tc.field) })
	}

	// Later milestones must take more balls.
	m := mut(func(e []BattingEntry) {
		e[0].Runs, e[0].Fours, e[0].Sixes = 120, 0, 0
		e[0].Balls = ip(100)
		e[0].Milestones = []BatterMilestone{{MilestoneRuns: 100, Balls: ip(30)}, {MilestoneRuns: 50, Balls: ip(40)}}
	})
	wantErr(t, ValidateBattingCard(m, c, r), CodeValidationFailed, "entries.0.milestones.1.balls")

	// 20 rows accepted, 21 refused.
	big := make([]BattingEntry, 21)
	sq := map[string]bool{}
	for i := range big {
		id := "x" + itoa(i)
		sq[id] = true
		big[i] = BattingEntry{BattingPosition: i + 1, PlayerID: id}
	}
	c2 := InningsCtx{BattingSquad: sq, BowlingSquad: c.BowlingSquad}
	wantOK(t, ValidateBattingCard(big[:20], c2, r))
	wantErr(t, ValidateBattingCard(big, c2, r), CodeValidationFailed, "entries")
}

func TestD3T2S4_BowlingFOWMilestonesOvers(t *testing.T) {
	r, c := ref(), ictx()
	good := []BowlingEntry{{BowlingOrder: 1, PlayerID: "b1", BowlingTypeID: sp("raf"), LegalBalls: 24}, {BowlingOrder: 2, PlayerID: "b2", LegalBalls: 26}}
	wantOK(t, ValidateBowlingCard(good, c, r, nil))
	dup := append([]BowlingEntry{}, good...)
	dup[1].PlayerID = "b1"
	wantErr(t, ValidateBowlingCard(dup, c, r, nil), CodeValidationFailed, "entries.1.player_id")
	dup = append([]BowlingEntry{}, good...)
	dup[1].BowlingOrder = 1
	wantErr(t, ValidateBowlingCard(dup, c, r, nil), CodeValidationFailed, "entries.1.bowling_order")
	dup = append([]BowlingEntry{}, good...)
	dup[0].PlayerID = "a1"
	wantErr(t, ValidateBowlingCard(dup, c, r, nil), CodeNotInSquad, "entries.0.player_id")
	dup = append([]BowlingEntry{}, good...)
	dup[0].BowlingTypeID = sp("bOld")
	wantErr(t, ValidateBowlingCard(dup, c, r, nil), CodeValidationFailed, "entries.0.bowling_type_id")
	wantOK(t, ValidateBowlingCard(dup, c, r, map[string]bool{"bOld": true}))

	dis := map[string]string{"e1": "caught", "e2": "notout", "e3": ""}
	wantOK(t, ValidateFallOfWickets([]FOWEntry{{WicketNumber: 1, Score: 10, AtBalls: ip(12), OutgoingBattingEntryID: sp("e1")}}, dis, r))
	wantErr(t, ValidateFallOfWickets([]FOWEntry{{WicketNumber: 1, Score: 10, OutgoingBattingEntryID: sp("e2")}}, dis, r), CodeValidationFailed, "entries.0.outgoing_batting_entry_id")
	wantErr(t, ValidateFallOfWickets([]FOWEntry{{WicketNumber: 1, Score: 10, OutgoingBattingEntryID: sp("zz")}}, dis, r), CodeValidationFailed, "entries.0.outgoing_batting_entry_id")
	wantErr(t, ValidateFallOfWickets([]FOWEntry{{WicketNumber: 1}, {WicketNumber: 1}}, dis, r), CodeValidationFailed, "entries.1.wicket_number")
	// 11th wicket accepted when 12+ batters exist.
	many := map[string]string{}
	var fow []FOWEntry
	for i := 1; i <= 11; i++ {
		id := "w" + itoa(i)
		many[id] = "caught"
		fow = append(fow, FOWEntry{WicketNumber: i, Score: i * 10, OutgoingBattingEntryID: sp(id)})
	}
	wantOK(t, ValidateFallOfWickets(fow, many, r))

	wantOK(t, ValidateTeamMilestones([]TeamMilestone{{MilestoneRuns: 50}, {MilestoneRuns: 350}}))
	wantErr(t, ValidateTeamMilestones([]TeamMilestone{{MilestoneRuns: 75}}), CodeValidationFailed, "entries.0.milestone_runs")
	wantErr(t, ValidateTeamMilestones([]TeamMilestone{{MilestoneRuns: 50}, {MilestoneRuns: 50}}), CodeValidationFailed, "entries.1.milestone_runs")

	wantOK(t, ValidateOvers([]OverEntry{{OverNumber: 1, Runs: 6, BowlerPlayerID: sp("b1")}}, c))
	wantErr(t, ValidateOvers([]OverEntry{{OverNumber: 1}, {OverNumber: 1}}, c), CodeValidationFailed, "overs.1.over_number")
}

// D3.T2.S5 property test: replaying the plan on a model with the unique
// constraint never collides and ends at the target.
func TestD3T2S5_SlotPlannerNeverCollides(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for iter := 0; iter < 2000; iter++ {
		free := rng.Intn(6)
		n := 20 - free
		if n < 1 {
			n = 1
		}
		slots := rng.Perm(20)[:n]
		targets := rng.Perm(20)[:n]
		cur, tgt := map[string]int{}, map[string]int{}
		for i := 0; i < n; i++ {
			id := "r" + itoa(i)
			cur[id] = slots[i] + 1
			tgt[id] = targets[i] + 1
		}
		steps := PlanSlotMoves(cur, tgt, 20)
		pos := map[string]int{}
		occ := map[int]string{}
		for id, s := range cur {
			pos[id], occ[s] = s, id
		}
		for _, st := range steps {
			switch st.Kind {
			case StepMove:
				if o, ok := occ[st.Slot]; ok {
					t.Fatalf("iter %d: move %s to %d collides with %s", iter, st.ID, st.Slot, o)
				}
				delete(occ, pos[st.ID])
				pos[st.ID], occ[st.Slot] = st.Slot, st.ID
			case StepDelete:
				delete(occ, pos[st.ID])
				delete(pos, st.ID)
			case StepCreate:
				if o, ok := occ[st.Slot]; ok {
					t.Fatalf("iter %d: create %s at %d collides with %s", iter, st.ID, st.Slot, o)
				}
				pos[st.ID], occ[st.Slot] = st.Slot, st.ID
			}
		}
		for id, want := range tgt {
			if pos[id] != want {
				t.Fatalf("iter %d: %s ended at %d, want %d", iter, id, pos[id], want)
			}
		}
		if free > 0 {
			for _, st := range steps {
				if st.Kind == StepDelete {
					t.Fatalf("iter %d: recreate used although %d slots were free", iter, free)
				}
			}
		}
	}
}

func TestD3T2S5_NoParkPlannerMovesEachRowAtMostOnce(t *testing.T) {
	rng := rand.New(rand.NewSource(9))
	for iter := 0; iter < 2000; iter++ {
		n := 1 + rng.Intn(20)
		slots, targets := rng.Perm(20)[:n], rng.Perm(20)[:n]
		cur, tgt := map[string]int{}, map[string]int{}
		for i := 0; i < n; i++ {
			id := "r" + itoa(i)
			cur[id], tgt[id] = slots[i]+1, targets[i]+1
		}
		steps := PlanSlotMovesNoPark(cur, tgt)
		pos, occ, touched := map[string]int{}, map[int]string{}, map[string]int{}
		for id, s := range cur {
			pos[id], occ[s] = s, id
		}
		for _, st := range steps {
			touched[st.ID]++
			switch st.Kind {
			case StepMove:
				if touched[st.ID] > 1 {
					t.Fatalf("iter %d: %s moved twice", iter, st.ID)
				}
				if o, ok := occ[st.Slot]; ok {
					t.Fatalf("iter %d: collision with %s", iter, o)
				}
				delete(occ, pos[st.ID])
				pos[st.ID], occ[st.Slot] = st.Slot, st.ID
			case StepDelete:
				delete(occ, pos[st.ID])
				delete(pos, st.ID)
			case StepCreate:
				if o, ok := occ[st.Slot]; ok {
					t.Fatalf("iter %d: create collides with %s", iter, o)
				}
				pos[st.ID], occ[st.Slot] = st.Slot, st.ID
			}
		}
		for id, want := range tgt {
			if pos[id] != want {
				t.Fatalf("iter %d: %s at %d want %d", iter, id, pos[id], want)
			}
		}
	}
}
