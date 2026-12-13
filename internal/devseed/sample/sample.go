// Package sample enters a small, hand-checked dataset through the normal
// commands (developer profile and tests only). Its numbers add up: the
// innings has no consistency warnings, so it doubles as a fixture.
package sample

import (
	"context"
	"fmt"
	"time"

	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/devseed"
)

// Result lists the ids that were created.
type Result struct {
	TournamentID string   `json:"tournament_id"`
	TeamAID      string   `json:"team_a_id"`
	TeamBID      string   `json:"team_b_id"`
	PlayersA     []string `json:"players_a"`
	PlayersB     []string `json:"players_b"`
	MatchID      string   `json:"match_id"`
	InningsIDs   []string `json:"innings_ids"`
}

func sp(s string) *string { return &s }
func ip(n int) *int       { return &n }

// Ref returns the id of a reference row by table and code (district: name).
type Ref func(table, code string) string

// Enter creates one completed T20 match with two consistent innings, using
// the developer seed's reference ids.
// Innings 1: 155/3 in 20 overs. Innings 2: 156/6 in 19.2 overs.
func Enter(ctx context.Context, e *core.Env, now time.Time) (Result, error) {
	return EnterWith(ctx, e, now, devseed.ID)
}

// EnterWith is Enter with reference ids looked up through ref (for data
// that came from a server snapshot).
func EnterWith(ctx context.Context, e *core.Env, now time.Time, ref Ref) (Result, error) {
	var r Result
	var err error
	tag := now.UTC().Format("0102-1504")
	r.TournamentID, err = e.CreateTournament(ctx, core.TournamentInput{Name: "Sample T20 League " + tag, Season: sp("2026"),
		CompetitionCategoryID: ref("competition_categories", "INTER_DISTRICT")})
	if err != nil {
		return r, err
	}
	mkTeam := func(name, district string) (string, []string, error) {
		team, err := e.CreateTeam(ctx, core.TeamInput{TeamName: name + " " + tag, ShortName: sp(name[:3])})
		if err != nil {
			return "", nil, err
		}
		var ps []string
		for i := 1; i <= 11; i++ {
			in := core.PlayerInput{Name: fmt.Sprintf("%s Player %02d", name, i), DistrictID: ref("districts", district),
				PlayerTypeID: ref("player_types", "BATTER"), BattingStyleID: sp(ref("batting_styles", "RHB")), Age: 18 + i}
			if i >= 7 {
				in.PlayerTypeID, in.BattingStyleID = ref("player_types", "BOWLER"), nil
				in.BowlingTypeIDs = []string{ref("bowling_types", devseed.BowlingTypes[i%8][0])}
			}
			p, err := e.CreatePlayer(ctx, in)
			if err != nil {
				return "", nil, err
			}
			ps = append(ps, p)
		}
		if err := e.AddPlayers(ctx, team, ps); err != nil {
			return "", nil, err
		}
		return team, ps, e.SetRosterFlags(ctx, team, ps[0], true, false)
	}
	if r.TeamAID, r.PlayersA, err = mkTeam("Kanpur", "Kanpur Nagar (dev)"); err != nil {
		return r, err
	}
	if r.TeamBID, r.PlayersB, err = mkTeam("Lucknow", "Lucknow (dev)"); err != nil {
		return r, err
	}
	ground, err := e.CreateMaster(ctx, "ground", core.MasterInput{Name: "Green Park " + tag})
	if err != nil {
		return r, err
	}
	u1, _ := e.CreateMaster(ctx, "umpire", core.MasterInput{Name: "Umpire Sharma " + tag})
	u2, _ := e.CreateMaster(ctx, "umpire", core.MasterInput{Name: "Umpire Verma " + tag})
	sc, _ := e.CreateMaster(ctx, "scorer", core.MasterInput{Name: "Scorer Gupta " + tag})
	r.MatchID, err = e.CreateMatch(ctx, core.MatchHeaderInput{TournamentID: r.TournamentID, TeamAID: r.TeamAID, TeamBID: r.TeamBID,
		OversPerInnings: ip(20), TossWinnerTeamID: &r.TeamAID, TossDecision: sp("bat"), MatchDate: now.Format("2006-01-02"),
		MatchTime: sp("10:00"), GroundID: &ground, MatchNumber: sp("1")})
	if err != nil {
		return r, err
	}
	if err := e.SetSquad(ctx, r.MatchID, r.TeamAID, r.PlayersA); err != nil {
		return r, err
	}
	if err := e.SetSquad(ctx, r.MatchID, r.TeamBID, r.PlayersB); err != nil {
		return r, err
	}
	if err := e.SetOfficials(ctx, r.MatchID, core.OfficialsInput{Umpire1ID: &u1, Umpire2ID: &u2, ScorerID: &sc}); err != nil {
		return r, err
	}
	A, B := r.PlayersA, r.PlayersB
	bowled, caught, runout, notout, lbw := sp(ref("dismissal_types", "BOWLED")), sp(ref("dismissal_types", "CAUGHT")),
		sp(ref("dismissal_types", "RUN_OUT")), sp(ref("dismissal_types", "NOT_OUT")), sp(ref("dismissal_types", "LBW"))

	// Innings 1: Kanpur 155/3 (20). Bat 144, extras 11 (b2 lb3 wd5 nb1).
	i1, err := e.CreateInnings(ctx, r.MatchID, core.InningsInput{InningsNumber: 1, BattingTeamID: r.TeamAID, StartedAt: sp("10:00"),
		FinishedAt: sp("11:22"), DurationMinutes: ip(82), Overs: sp("20"), Wickets: ip(3), Status: "closed", Closure: sp("overs_complete"),
		CaptainPlayerID: &A[0], WicketkeeperPlayerID: &A[1]})
	if err != nil {
		return r, err
	}
	if err := e.ReplaceBatting(ctx, i1, []core.BattingEntryInput{
		{BattingPosition: 1, PlayerID: A[0], DismissalTypeID: caught, FielderPlayerID: &B[3], BowlerPlayerID: &B[6], Runs: 54, Balls: ip(38), Minutes: ip(50), Fours: 6, Sixes: 2,
			Milestones: []core.MilestoneInput{{MilestoneRuns: 50, Balls: ip(35), Minutes: ip(45)}}},
		{BattingPosition: 2, PlayerID: A[1], DismissalTypeID: bowled, BowlerPlayerID: &B[7], Runs: 31, Balls: ip(25), Minutes: ip(33), Fours: 4},
		{BattingPosition: 3, PlayerID: A[2], DismissalTypeID: runout, FielderPlayerID: &B[5], Runs: 12, Balls: ip(14), Minutes: ip(18), Fours: 1},
		{BattingPosition: 4, PlayerID: A[3], DismissalTypeID: notout, Runs: 40, Balls: ip(30), Minutes: ip(40), Fours: 3, Sixes: 1},
		{BattingPosition: 5, PlayerID: A[4], DismissalTypeID: notout, Runs: 7, Balls: ip(13), Minutes: ip(15)},
		{BattingPosition: 6, PlayerID: A[5]}, {BattingPosition: 7, PlayerID: A[6]}, {BattingPosition: 8, PlayerID: A[7]},
		{BattingPosition: 9, PlayerID: A[8]}, {BattingPosition: 10, PlayerID: A[9]}, {BattingPosition: 11, PlayerID: A[10]},
	}); err != nil {
		return r, err
	}
	if err := e.SetExtras(ctx, i1, core.ExtrasInput{Byes: 2, LegByes: 3, Wides: 5, NoBalls: 1}); err != nil {
		return r, err
	}
	if err := e.ReplaceBowling(ctx, i1, []core.BowlingEntryInput{
		{BowlingOrder: 1, PlayerID: B[6], Overs: "4", RunsConceded: 32, Wickets: 1, Wides: 2},
		{BowlingOrder: 2, PlayerID: B[7], Overs: "4", RunsConceded: 28, Wickets: 1, Wides: 1, NoBalls: 1},
		{BowlingOrder: 3, PlayerID: B[8], Overs: "4", RunsConceded: 35, Wides: 2},
		{BowlingOrder: 4, PlayerID: B[9], Overs: "4", RunsConceded: 25},
		{BowlingOrder: 5, PlayerID: B[10], Overs: "4", RunsConceded: 30},
	}); err != nil {
		return r, err
	}
	sc1, err := entryIDs(ctx, e, i1)
	if err != nil {
		return r, err
	}
	if err := e.ReplaceFallOfWickets(ctx, i1, []core.FOWInput{
		{WicketNumber: 1, Score: 60, Over: sp("6.4"), OutgoingBattingEntryID: &sc1[1]},
		{WicketNumber: 2, Score: 88, Over: sp("10.2"), OutgoingBattingEntryID: &sc1[2]},
		{WicketNumber: 3, Score: 101, Over: sp("13.1"), OutgoingBattingEntryID: &sc1[0]},
	}); err != nil {
		return r, err
	}
	if err := e.ReplaceTeamMilestones(ctx, i1, []core.MilestoneInput{{MilestoneRuns: 50, Minutes: ip(25), Balls: ip(33)},
		{MilestoneRuns: 100, Minutes: ip(52), Balls: ip(78)}, {MilestoneRuns: 150, Minutes: ip(79), Balls: ip(116)}}); err != nil {
		return r, err
	}

	// Innings 2: Lucknow 156/6 (19.2). Bat 148, extras 8 (b1 lb2 wd4 nb1).
	i2, err := e.CreateInnings(ctx, r.MatchID, core.InningsInput{InningsNumber: 2, BattingTeamID: r.TeamBID, StartedAt: sp("11:40"),
		FinishedAt: sp("13:05"), DurationMinutes: ip(85), Overs: sp("19.2"), Wickets: ip(6), Status: "closed", Closure: sp("target_reached"),
		CaptainPlayerID: &B[0], WicketkeeperPlayerID: &B[1]})
	if err != nil {
		return r, err
	}
	if err := e.ReplaceBatting(ctx, i2, []core.BattingEntryInput{
		{BattingPosition: 1, PlayerID: B[0], DismissalTypeID: bowled, BowlerPlayerID: &A[6], Runs: 22, Balls: ip(18), Fours: 3},
		{BattingPosition: 2, PlayerID: B[1], DismissalTypeID: lbw, BowlerPlayerID: &A[7], Runs: 35, Balls: ip(27), Fours: 4, Sixes: 1},
		{BattingPosition: 3, PlayerID: B[2], DismissalTypeID: caught, FielderPlayerID: &A[1], BowlerPlayerID: &A[8], Runs: 18, Balls: ip(15), Fours: 2},
		{BattingPosition: 4, PlayerID: B[3], DismissalTypeID: caught, FielderPlayerID: &A[9], BowlerPlayerID: &A[9], Runs: 41, Balls: ip(29), Fours: 3, Sixes: 2},
		{BattingPosition: 5, PlayerID: B[4], DismissalTypeID: runout, Runs: 9, Balls: ip(8)},
		{BattingPosition: 6, PlayerID: B[5], DismissalTypeID: bowled, BowlerPlayerID: &A[10], Runs: 4, Balls: ip(6)},
		{BattingPosition: 7, PlayerID: B[6], DismissalTypeID: notout, Runs: 15, Balls: ip(9), Fours: 1, Sixes: 1},
		{BattingPosition: 8, PlayerID: B[7], DismissalTypeID: notout, Runs: 4, Balls: ip(4)},
		{BattingPosition: 9, PlayerID: B[8]}, {BattingPosition: 10, PlayerID: B[9]}, {BattingPosition: 11, PlayerID: B[10]},
	}); err != nil {
		return r, err
	}
	if err := e.SetExtras(ctx, i2, core.ExtrasInput{Byes: 1, LegByes: 2, Wides: 4, NoBalls: 1}); err != nil {
		return r, err
	}
	// Bowlers' runs = 156 − byes − leg byes = 153; wickets credited 5 (+1 run out).
	if err := e.ReplaceBowling(ctx, i2, []core.BowlingEntryInput{
		{BowlingOrder: 1, PlayerID: A[6], Overs: "4", RunsConceded: 34, Wickets: 1, Wides: 1},
		{BowlingOrder: 2, PlayerID: A[7], Overs: "4", RunsConceded: 30, Wickets: 1, Wides: 1, NoBalls: 1},
		{BowlingOrder: 3, PlayerID: A[8], Overs: "4", RunsConceded: 29, Wickets: 1},
		{BowlingOrder: 4, PlayerID: A[9], Overs: "4", RunsConceded: 31, Wickets: 1, Wides: 2},
		{BowlingOrder: 5, PlayerID: A[10], Overs: "3.2", RunsConceded: 29, Wickets: 1},
	}); err != nil {
		return r, err
	}
	sc2, err := entryIDs(ctx, e, i2)
	if err != nil {
		return r, err
	}
	if err := e.ReplaceFallOfWickets(ctx, i2, []core.FOWInput{
		{WicketNumber: 1, Score: 30, Over: sp("3.1"), OutgoingBattingEntryID: &sc2[0]},
		{WicketNumber: 2, Score: 61, Over: sp("7.2"), OutgoingBattingEntryID: &sc2[2]},
		{WicketNumber: 3, Score: 95, Over: sp("11.4"), OutgoingBattingEntryID: &sc2[1]},
		{WicketNumber: 4, Score: 112, Over: sp("13.5"), OutgoingBattingEntryID: &sc2[4]},
		{WicketNumber: 5, Score: 121, Over: sp("15.1"), OutgoingBattingEntryID: &sc2[5]},
		{WicketNumber: 6, Score: 136, Over: sp("17.3"), OutgoingBattingEntryID: &sc2[3]},
	}); err != nil {
		return r, err
	}
	if err := e.ReplaceTeamMilestones(ctx, i2, []core.MilestoneInput{{MilestoneRuns: 50, Minutes: ip(24), Balls: ip(34)},
		{MilestoneRuns: 100, Minutes: ip(55), Balls: ip(76)}, {MilestoneRuns: 150, Minutes: ip(82), Balls: ip(112)}}); err != nil {
		return r, err
	}
	r.InningsIDs = []string{i1, i2}
	err = e.SetResult(ctx, r.MatchID, core.ResultInput{ResultTypeID: sp(ref("result_types", "WIN")), WinnerTeamID: &r.TeamBID,
		WinMargin: ip(4), WinMarginType: sp("wickets"), PlayerOfMatchID: &B[3], ResultText: sp("Lucknow won by 4 wickets")})
	return r, err
}

func entryIDs(ctx context.Context, e *core.Env, inningsID string) ([]string, error) {
	rows, err := e.DB.Reader().QueryContext(ctx, `SELECT id FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY batting_position`, inningsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
