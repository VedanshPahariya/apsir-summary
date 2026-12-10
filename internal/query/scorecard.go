package query

import (
	"context"
	"database/sql"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/overs"
)

// Scorecard is the one read model behind the match screen and the PDF.
type Scorecard struct {
	Match              MatchView          `json:"match"`
	Squads             []SquadView        `json:"squads"`
	Innings            []InningsView      `json:"innings"`
	Findings           []formulas.Finding `json:"findings"`
	FormulaSet         string             `json:"formula_set"`
	Provisional        bool               `json:"provisional"`
	HasUnsyncedChanges bool               `json:"has_unsynced_changes"`
}

// MatchView is the match header and footer (BE §2.1, §2.6).
type MatchView struct {
	ID                  string  `json:"id"`
	Tournament          Ref     `json:"tournament"`
	CompetitionCategory *Ref    `json:"competition_category"`
	Zone                *Ref    `json:"zone"`
	MatchNumber         *string `json:"match_number"`
	TeamA               Ref     `json:"team_a"`
	TeamB               Ref     `json:"team_b"`
	TeamAShort          *string `json:"team_a_short_name"`
	TeamBShort          *string `json:"team_b_short_name"`
	OversPerInnings     *int    `json:"overs_per_innings"`
	TossWinner          *Ref    `json:"toss_winner"`
	TossDecision        *string `json:"toss_decision"`
	MatchDate           string  `json:"match_date"`
	MatchTime           *string `json:"match_time"`
	Ground              *Ref    `json:"ground"`
	Umpire1             *Ref    `json:"umpire_1"`
	Umpire2             *Ref    `json:"umpire_2"`
	Referee             *Ref    `json:"referee"`
	Scorer              *Ref    `json:"scorer"`
	ResultType          *Ref    `json:"result_type"`
	Winner              *Ref    `json:"winner"`
	WinMargin           *int    `json:"win_margin"`
	WinMarginType       *string `json:"win_margin_type"`
	ResultText          *string `json:"result_text"`
	PlayerOfMatch       *Ref    `json:"player_of_match"`
	Status              string  `json:"status"`
	FinalizedAt         *string `json:"finalized_at"`
	LockedDeviceID      *string `json:"locked_device_id"`
	Version             int     `json:"version"`
	SyncState           string  `json:"sync_state"`
	Access              Access  `json:"access"`
}

// SquadView is one team's match squad.
type SquadView struct {
	Team    Ref           `json:"team"`
	Players []SquadPlayer `json:"players"`
}

// SquadPlayer is one squad slot.
type SquadPlayer struct {
	Slot   int `json:"slot"`
	Player Ref `json:"player"`
}

// Extras is the innings extras.
type Extras struct {
	Byes        int `json:"byes"`
	LegByes     int `json:"leg_byes"`
	Wides       int `json:"wides"`
	NoBalls     int `json:"no_balls"`
	PenaltyRuns int `json:"penalty_runs"`
}

// MilestoneView is a batter or team milestone.
type MilestoneView struct {
	MilestoneRuns int  `json:"milestone_runs"`
	Minutes       *int `json:"minutes"`
	Balls         *int `json:"balls"`
}

// BattingView is one batting row.
type BattingView struct {
	ID              string            `json:"id"`
	BattingPosition int               `json:"batting_position"`
	Player          Ref               `json:"player"`
	HowOut          *Ref              `json:"how_out"`
	DidNotBat       bool              `json:"did_not_bat"`
	IsOut           bool              `json:"is_out"`
	Fielder         *Ref              `json:"fielder"`
	FielderName     *string           `json:"fielder_name"`
	Bowler          *Ref              `json:"bowler"`
	Runs            int               `json:"runs"`
	Minutes         *int              `json:"minutes"`
	Balls           *int              `json:"balls"`
	Fours           int               `json:"fours"`
	Sixes           int               `json:"sixes"`
	StrikeRate      formulas.Computed `json:"strike_rate"`
	Milestones      []MilestoneView   `json:"milestones"`
	SyncState       string            `json:"sync_state"`
}

// BowlingView is one bowling row.
type BowlingView struct {
	ID           string            `json:"id"`
	BowlingOrder int               `json:"bowling_order"`
	Player       Ref               `json:"player"`
	BowlingType  *Ref              `json:"bowling_type"`
	Overs        overs.Value       `json:"overs"`
	Maidens      int               `json:"maidens"`
	RunsConceded int               `json:"runs_conceded"`
	Wickets      int               `json:"wickets"`
	Wides        int               `json:"wides"`
	NoBalls      int               `json:"no_balls"`
	Economy      formulas.Computed `json:"economy"`
	SyncState    string            `json:"sync_state"`
}

// FOWView is one fall-of-wicket column; OGBat is the outgoing batter's
// batting position, as the printed card shows it.
type FOWView struct {
	ID                     string       `json:"id"`
	WicketNumber           int          `json:"wicket_number"`
	Score                  int          `json:"score"`
	Over                   *overs.Value `json:"over"`
	OutgoingBattingEntryID *string      `json:"outgoing_batting_entry_id"`
	OGBat                  *int         `json:"og_bat"`
	OutgoingPlayer         *Ref         `json:"outgoing_player"`
}

// OverView is one optional over-by-over row.
type OverView struct {
	OverNumber int  `json:"over_number"`
	Runs       int  `json:"runs"`
	Wickets    int  `json:"wickets"`
	Bowler     *Ref `json:"bowler"`
}

// InningsSummary holds the innings footer figures.
type InningsSummary struct {
	RunsByBat         formulas.Computed `json:"runs_by_bat"`
	ExtrasTotal       formulas.Computed `json:"extras_total"`
	PenaltyRuns       int               `json:"penalty_runs"`
	GrandTotal        formulas.Computed `json:"grand_total"`
	ComputedWickets   formulas.Computed `json:"computed_wickets"`
	OversForRate      overs.Value       `json:"overs_for_rate"`
	RunRate           formulas.Computed `json:"run_rate"`
	RunsPerWicket     formulas.Computed `json:"runs_per_wicket"`
	DurationFromTimes formulas.Computed `json:"duration_from_times"`
}

// BowlingSummaryRow is the "Bowling Extras & Other Dismissals" or Totals row.
type BowlingSummaryRow struct {
	Overs   *overs.Value      `json:"overs,omitempty"`
	Runs    formulas.Computed `json:"runs"`
	Wickets formulas.Computed `json:"wickets"`
}

// InningsView is one innings block (BE §2.2–2.5).
type InningsView struct {
	ID              string            `json:"id"`
	InningsNumber   int               `json:"innings_number"`
	BattingTeam     Ref               `json:"batting_team"`
	BowlingTeam     Ref               `json:"bowling_team"`
	StartedAt       *string           `json:"started_at"`
	FinishedAt      *string           `json:"finished_at"`
	DurationMinutes *int              `json:"duration_minutes"`
	Captain         *Ref              `json:"captain"`
	Wicketkeeper    *Ref              `json:"wicketkeeper"`
	Extras          Extras            `json:"extras"`
	EnteredOvers    *overs.Value      `json:"entered_overs"`
	EnteredWickets  *int              `json:"entered_wickets"`
	Status          string            `json:"status"`
	Closure         *string           `json:"closure"`
	Comments        *string           `json:"comments"`
	Batting         []BattingView     `json:"batting"`
	Bowling         []BowlingView     `json:"bowling"`
	BowlingExtras   BowlingSummaryRow `json:"bowling_extras"`
	BowlingTotals   BowlingSummaryRow `json:"bowling_totals"`
	FallOfWickets   []FOWView         `json:"fall_of_wickets"`
	TeamMilestones  []MilestoneView   `json:"team_milestones"`
	Overs           []OverView        `json:"overs"`
	Summary         InningsSummary    `json:"summary"`
	SyncState       string            `json:"sync_state"`
	Dirty           bool              `json:"dirty"`
}

func ov(n sql.NullInt64) *overs.Value {
	if !n.Valid {
		return nil
	}
	v := overs.FromBalls(int(n.Int64))
	return &v
}

// Scorecard loads a full match. It runs a fixed number of SQL queries (10)
// regardless of the number of innings or rows.
func (qq Queries) Scorecard(ctx context.Context, matchID string) (*Scorecard, error) {
	sc := &Scorecard{Squads: []SquadView{}, Innings: []InningsView{}, Findings: []formulas.Finding{}}
	set := formulas.Active()
	sc.FormulaSet, sc.Provisional = string(set.ID), set.Status == formulas.Provisional
	var found bool
	err := qq.DB.Read(ctx, func(r *sql.DB) error {
		var err error
		found, err = loadScorecard(ctx, r, matchID, sc, set)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.New(apperr.NotFound)
	}
	return sc, nil
}

func loadScorecard(ctx context.Context, r *sql.DB, matchID string, sc *Scorecard, set *formulas.Set) (bool, error) {
	m := &sc.Match
	var cc, ccn, zid, zn, mn, aShort, bShort, tw, twn, td, mt, gid, gn, u1, u1n, u2, u2n, rf, rfn, sc1, sc1n, rt, rtn, win, winn, wmt, rtext, pom, pomn, fin, lock sql.NullString
	var opi, wm sql.NullInt64
	var stub int
	err := r.QueryRowContext(ctx, `SELECT m.id, m.tournament_id, coalesce(t.name, ''), t.competition_category_id, cc.name, m.zone_id, z.zone_name, m.match_number,
		m.team_a_id, coalesce(ta.team_name, ''), ta.short_name, m.team_b_id, coalesce(tb.team_name, ''), tb.short_name, m.overs_per_innings,
		m.toss_winner_team_id, tt.team_name, m.toss_decision, m.match_date, m.match_time, m.ground_id, g.name,
		m.umpire_1_id, u1.name, m.umpire_2_id, u2.name, m.referee_id, rf.name, m.scorer_id, s.name,
		m.result_type_id, rt.name, m.winner_team_id, tw.team_name, m.win_margin, m.win_margin_type, m.result_text,
		m.player_of_match_id, pm.display_name, m.status, m.finalized_at, m.locked_device_id, m.version, m.l_sync_state,
		m.l_access_level, m.l_access_reason, m.l_is_stub
		FROM matches m
		LEFT JOIN tournaments t ON t.id = m.tournament_id LEFT JOIN competition_categories cc ON cc.id = t.competition_category_id
		LEFT JOIN zones z ON z.id = m.zone_id LEFT JOIN teams ta ON ta.id = m.team_a_id LEFT JOIN teams tb ON tb.id = m.team_b_id
		LEFT JOIN teams tt ON tt.id = m.toss_winner_team_id LEFT JOIN grounds g ON g.id = m.ground_id
		LEFT JOIN umpires u1 ON u1.id = m.umpire_1_id LEFT JOIN umpires u2 ON u2.id = m.umpire_2_id
		LEFT JOIN referees rf ON rf.id = m.referee_id LEFT JOIN scorers s ON s.id = m.scorer_id
		LEFT JOIN result_types rt ON rt.id = m.result_type_id LEFT JOIN teams tw ON tw.id = m.winner_team_id
		LEFT JOIN players pm ON pm.id = m.player_of_match_id
		WHERE m.id = ? AND m.deleted_at IS NULL`, matchID).Scan(
		&m.ID, &m.Tournament.ID, &m.Tournament.Name, &cc, &ccn, &zid, &zn, &mn,
		&m.TeamA.ID, &m.TeamA.Name, &aShort, &m.TeamB.ID, &m.TeamB.Name, &bShort, &opi,
		&tw, &twn, &td, &m.MatchDate, &mt, &gid, &gn, &u1, &u1n, &u2, &u2n, &rf, &rfn, &sc1, &sc1n,
		&rt, &rtn, &win, &winn, &wm, &wmt, &rtext, &pom, &pomn, &m.Status, &fin, &lock, &m.Version, &m.SyncState,
		&m.Access.Level, &m.Access.Reason, &stub)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	m.CompetitionCategory, m.Zone, m.MatchNumber, m.TeamAShort, m.TeamBShort, m.OversPerInnings = refOf(cc, ccn), refOf(zid, zn), ns(mn), ns(aShort), ns(bShort), ni(opi)
	m.TossWinner, m.TossDecision, m.MatchTime, m.Ground = refOf(tw, twn), ns(td), ns(mt), refOf(gid, gn)
	m.Umpire1, m.Umpire2, m.Referee, m.Scorer = refOf(u1, u1n), refOf(u2, u2n), refOf(rf, rfn), refOf(sc1, sc1n)
	m.ResultType, m.Winner, m.WinMargin, m.WinMarginType, m.ResultText, m.PlayerOfMatch = refOf(rt, rtn), refOf(win, winn), ni(wm), ns(wmt), ns(rtext), refOf(pom, pomn)
	m.FinalizedAt, m.LockedDeviceID, m.Access.IsStub = ns(fin), ns(lock), stub == 1

	// 2. squads
	rows, err := r.QueryContext(ctx, `SELECT s.team_id, s.slot, s.player_id, coalesce(p.display_name, '') FROM match_squads s
		LEFT JOIN players p ON p.id = s.player_id WHERE s.match_id = ? AND s.deleted_at IS NULL ORDER BY s.team_id = ? DESC, s.slot`, matchID, m.TeamA.ID)
	if err != nil {
		return false, err
	}
	byTeam := map[string]*SquadView{}
	for rows.Next() {
		var team string
		var sp SquadPlayer
		if err := rows.Scan(&team, &sp.Slot, &sp.Player.ID, &sp.Player.Name); err != nil {
			rows.Close()
			return false, err
		}
		if byTeam[team] == nil {
			name := m.TeamA.Name
			if team == m.TeamB.ID {
				name = m.TeamB.Name
			}
			sc.Squads = append(sc.Squads, SquadView{Team: Ref{ID: team, Name: name}})
			byTeam[team] = &sc.Squads[len(sc.Squads)-1]
		}
		byTeam[team].Players = append(byTeam[team].Players, sp)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	// 3. innings
	rows, err = r.QueryContext(ctx, `SELECT i.id, i.innings_number, i.batting_team_id, coalesce(bt.team_name, ''), i.bowling_team_id, coalesce(wt.team_name, ''),
		i.started_at, i.finished_at, i.duration_minutes, i.captain_player_id, c.display_name, i.wicketkeeper_player_id, k.display_name,
		i.byes, i.leg_byes, i.wides, i.no_balls, i.penalty_runs, i.legal_balls, i.wickets, i.status, i.closure, i.comments,
		i.runs_by_bat, i.extras_total, i.grand_total, i.computed_wickets, i.l_sync_state
		FROM innings i LEFT JOIN teams bt ON bt.id = i.batting_team_id LEFT JOIN teams wt ON wt.id = i.bowling_team_id
		LEFT JOIN players c ON c.id = i.captain_player_id LEFT JOIN players k ON k.id = i.wicketkeeper_player_id
		WHERE i.match_id = ? AND i.deleted_at IS NULL ORDER BY i.innings_number`, matchID)
	if err != nil {
		return false, err
	}
	type cache struct{ rbb, et, gt, cw sql.NullInt64 }
	caches := map[string]cache{}
	idx := map[string]int{}
	for rows.Next() {
		var iv InningsView
		var sa, fa, cid, cn, kid, kn, clo, com sql.NullString
		var dur, lb, wk sql.NullInt64
		var c cache
		if err := rows.Scan(&iv.ID, &iv.InningsNumber, &iv.BattingTeam.ID, &iv.BattingTeam.Name, &iv.BowlingTeam.ID, &iv.BowlingTeam.Name,
			&sa, &fa, &dur, &cid, &cn, &kid, &kn, &iv.Extras.Byes, &iv.Extras.LegByes, &iv.Extras.Wides, &iv.Extras.NoBalls, &iv.Extras.PenaltyRuns,
			&lb, &wk, &iv.Status, &clo, &com, &c.rbb, &c.et, &c.gt, &c.cw, &iv.SyncState); err != nil {
			rows.Close()
			return false, err
		}
		iv.StartedAt, iv.FinishedAt, iv.DurationMinutes, iv.Captain, iv.Wicketkeeper = ns(sa), ns(fa), ni(dur), refOf(cid, cn), refOf(kid, kn)
		iv.EnteredOvers, iv.EnteredWickets, iv.Closure, iv.Comments = ov(lb), ni(wk), ns(clo), ns(com)
		iv.Batting, iv.Bowling, iv.FallOfWickets, iv.TeamMilestones, iv.Overs = []BattingView{}, []BowlingView{}, []FOWView{}, []MilestoneView{}, []OverView{}
		iv.Dirty = iv.SyncState != "synced"
		caches[iv.ID] = c
		idx[iv.ID] = len(sc.Innings)
		sc.Innings = append(sc.Innings, iv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	inputs := make([]formulas.InningsInput, len(sc.Innings))
	for i, iv := range sc.Innings {
		inputs[i] = formulas.InningsInput{ID: iv.ID, Number: iv.InningsNumber, Byes: iv.Extras.Byes, LegByes: iv.Extras.LegByes,
			Wides: iv.Extras.Wides, NoBalls: iv.Extras.NoBalls, Penalty: iv.Extras.PenaltyRuns, EnteredWickets: iv.EnteredWickets,
			Duration: iv.DurationMinutes}
		if iv.EnteredOvers != nil {
			b := iv.EnteredOvers.LegalBalls
			inputs[i].EnteredBalls = &b
		}
		if iv.StartedAt != nil {
			inputs[i].StartedAt = *iv.StartedAt
		}
		if iv.FinishedAt != nil {
			inputs[i].FinishedAt = *iv.FinishedAt
		}
	}

	// 4. batting
	rows, err = r.QueryContext(ctx, `SELECT b.innings_id, b.id, b.batting_position, b.player_id, coalesce(p.display_name, ''), b.dismissal_type_id, d.name,
		coalesce(d.is_out, 0), coalesce(d.counts_as_wicket, 0), coalesce(d.credited_to_bowler, 0),
		b.fielder_player_id, f.display_name, b.fielder_name, b.bowler_player_id, w.display_name, b.runs, b.minutes, b.balls, b.fours, b.sixes, b.l_sync_state
		FROM batting_entries b JOIN innings i ON i.id = b.innings_id AND i.deleted_at IS NULL
		LEFT JOIN players p ON p.id = b.player_id LEFT JOIN dismissal_types d ON d.id = b.dismissal_type_id
		LEFT JOIN players f ON f.id = b.fielder_player_id LEFT JOIN players w ON w.id = b.bowler_player_id
		WHERE i.match_id = ? AND b.deleted_at IS NULL ORDER BY b.innings_id, b.batting_position`, matchID)
	if err != nil {
		return false, err
	}
	entryPos := map[string]int{}
	entryRef := map[string]Ref{}
	entryAt := map[string][2]int{} // entry id -> innings index, batting index
	for rows.Next() {
		var inn string
		var bv BattingView
		var did, dn, fid, fn, fname, wid, wn sql.NullString
		var isOut, wicket, credited int
		var mins, balls sql.NullInt64
		if err := rows.Scan(&inn, &bv.ID, &bv.BattingPosition, &bv.Player.ID, &bv.Player.Name, &did, &dn, &isOut, &wicket, &credited,
			&fid, &fn, &fname, &wid, &wn, &bv.Runs, &mins, &balls, &bv.Fours, &bv.Sixes, &bv.SyncState); err != nil {
			rows.Close()
			return false, err
		}
		bv.HowOut, bv.DidNotBat, bv.IsOut, bv.Fielder, bv.FielderName, bv.Bowler = refOf(did, dn), !did.Valid, isOut == 1, refOf(fid, fn), ns(fname), refOf(wid, wn)
		bv.Minutes, bv.Balls, bv.Milestones = ni(mins), ni(balls), []MilestoneView{}
		ballsN := 0
		if bv.Balls != nil {
			ballsN = *bv.Balls
		}
		bv.StrikeRate = set.Ratio(set.BattingStrikeRate(set, formulas.BattingAgg{Runs: bv.Runs, Balls: ballsN}), formulas.SourceLocal)
		i := idx[inn]
		if bv.SyncState != "synced" {
			sc.Innings[i].Dirty = true
		}
		inputs[i].Batting = append(inputs[i].Batting, formulas.BattingRow{EntryID: bv.ID, Position: bv.BattingPosition, Batted: did.Valid,
			CountsAsWicket: wicket == 1, CreditedToBowler: credited == 1, Runs: bv.Runs, Balls: bv.Balls, Minutes: bv.Minutes, Fours: bv.Fours, Sixes: bv.Sixes})
		entryPos[bv.ID], entryRef[bv.ID] = bv.BattingPosition, bv.Player
		entryAt[bv.ID] = [2]int{i, len(sc.Innings[i].Batting)}
		sc.Innings[i].Batting = append(sc.Innings[i].Batting, bv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	// 5. batter milestones
	rows, err = r.QueryContext(ctx, `SELECT bm.batting_entry_id, bm.milestone_runs, bm.minutes, bm.balls FROM batting_milestones bm
		JOIN batting_entries b ON b.id = bm.batting_entry_id AND b.deleted_at IS NULL JOIN innings i ON i.id = b.innings_id AND i.deleted_at IS NULL
		WHERE i.match_id = ? AND bm.deleted_at IS NULL ORDER BY bm.batting_entry_id, bm.milestone_runs`, matchID)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var eid string
		var mv MilestoneView
		var mins, balls sql.NullInt64
		if err := rows.Scan(&eid, &mv.MilestoneRuns, &mins, &balls); err != nil {
			rows.Close()
			return false, err
		}
		mv.Minutes, mv.Balls = ni(mins), ni(balls)
		if at, ok := entryAt[eid]; ok {
			b := &sc.Innings[at[0]].Batting[at[1]]
			b.Milestones = append(b.Milestones, mv)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	// 6. bowling
	rows, err = r.QueryContext(ctx, `SELECT b.innings_id, b.id, b.bowling_order, b.player_id, coalesce(p.display_name, ''), b.bowling_type_id, bt.name,
		b.legal_balls, b.maidens, b.runs_conceded, b.wickets, b.wides, b.no_balls, b.l_sync_state
		FROM bowling_entries b JOIN innings i ON i.id = b.innings_id AND i.deleted_at IS NULL
		LEFT JOIN players p ON p.id = b.player_id LEFT JOIN bowling_types bt ON bt.id = b.bowling_type_id
		WHERE i.match_id = ? AND b.deleted_at IS NULL ORDER BY b.innings_id, b.bowling_order`, matchID)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var inn string
		var bv BowlingView
		var tid, tn sql.NullString
		var balls int
		if err := rows.Scan(&inn, &bv.ID, &bv.BowlingOrder, &bv.Player.ID, &bv.Player.Name, &tid, &tn, &balls, &bv.Maidens,
			&bv.RunsConceded, &bv.Wickets, &bv.Wides, &bv.NoBalls, &bv.SyncState); err != nil {
			rows.Close()
			return false, err
		}
		bv.BowlingType, bv.Overs = refOf(tid, tn), overs.FromBalls(balls)
		bv.Economy = set.Ratio(set.BowlingEconomy(set, formulas.BowlingAgg{Balls: balls, Runs: bv.RunsConceded, Wickets: bv.Wickets}), formulas.SourceLocal)
		i := idx[inn]
		if bv.SyncState != "synced" {
			sc.Innings[i].Dirty = true
		}
		inputs[i].Bowling = append(inputs[i].Bowling, formulas.BowlingRow{EntryID: bv.ID, LegalBalls: balls, Maidens: bv.Maidens,
			RunsConceded: bv.RunsConceded, Wickets: bv.Wickets, Wides: bv.Wides, NoBalls: bv.NoBalls})
		sc.Innings[i].Bowling = append(sc.Innings[i].Bowling, bv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	// 7. fall of wickets
	rows, err = r.QueryContext(ctx, `SELECT f.innings_id, f.id, f.wicket_number, f.score, f.at_balls, f.outgoing_batting_entry_id, f.l_sync_state
		FROM fall_of_wickets f JOIN innings i ON i.id = f.innings_id AND i.deleted_at IS NULL
		WHERE i.match_id = ? AND f.deleted_at IS NULL ORDER BY f.innings_id, f.wicket_number`, matchID)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var inn, state string
		var fv FOWView
		var at sql.NullInt64
		var out sql.NullString
		if err := rows.Scan(&inn, &fv.ID, &fv.WicketNumber, &fv.Score, &at, &out, &state); err != nil {
			rows.Close()
			return false, err
		}
		fv.Over, fv.OutgoingBattingEntryID = ov(at), ns(out)
		if out.Valid {
			if p, ok := entryPos[out.String]; ok {
				pos, ref := p, entryRef[out.String]
				fv.OGBat, fv.OutgoingPlayer = &pos, &ref
			}
		}
		i := idx[inn]
		if state != "synced" {
			sc.Innings[i].Dirty = true
		}
		inputs[i].FallOfWickets = append(inputs[i].FallOfWickets, formulas.FOWRow{EntryID: fv.ID, WicketNumber: fv.WicketNumber, Score: fv.Score, AtBalls: ni(at)})
		sc.Innings[i].FallOfWickets = append(sc.Innings[i].FallOfWickets, fv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	// 8. team milestones
	rows, err = r.QueryContext(ctx, `SELECT m.innings_id, m.milestone_runs, m.minutes, m.balls, m.l_sync_state FROM innings_milestones m
		JOIN innings i ON i.id = m.innings_id AND i.deleted_at IS NULL WHERE i.match_id = ? AND m.deleted_at IS NULL ORDER BY m.innings_id, m.milestone_runs`, matchID)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var inn, state string
		var mv MilestoneView
		var mins, balls sql.NullInt64
		if err := rows.Scan(&inn, &mv.MilestoneRuns, &mins, &balls, &state); err != nil {
			rows.Close()
			return false, err
		}
		mv.Minutes, mv.Balls = ni(mins), ni(balls)
		i := idx[inn]
		if state != "synced" {
			sc.Innings[i].Dirty = true
		}
		inputs[i].TeamMilestones = append(inputs[i].TeamMilestones, formulas.MilestoneRow{Runs: mv.MilestoneRuns, Minutes: mv.Minutes, Balls: mv.Balls})
		sc.Innings[i].TeamMilestones = append(sc.Innings[i].TeamMilestones, mv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	// 9. over-by-over table
	rows, err = r.QueryContext(ctx, `SELECT o.innings_id, o.over_number, o.runs, o.wickets, o.bowler_player_id, p.display_name FROM innings_overs o
		JOIN innings i ON i.id = o.innings_id AND i.deleted_at IS NULL LEFT JOIN players p ON p.id = o.bowler_player_id
		WHERE i.match_id = ? AND o.deleted_at IS NULL ORDER BY o.innings_id, o.over_number`, matchID)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var inn string
		var o OverView
		var bid, bn sql.NullString
		if err := rows.Scan(&inn, &o.OverNumber, &o.Runs, &o.Wickets, &bid, &bn); err != nil {
			rows.Close()
			return false, err
		}
		o.Bowler = refOf(bid, bn)
		sc.Innings[idx[inn]].Overs = append(sc.Innings[idx[inn]].Overs, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	// 10. any pending change in the aggregate
	var pending int
	if err := r.QueryRowContext(ctx, `SELECT count(*) FROM outbox WHERE root_id = ? AND status IN ('pending', 'in_flight', 'deferred')`, matchID).Scan(&pending); err != nil {
		return false, err
	}
	sc.HasUnsyncedChanges = pending > 0

	// Computed values (Section 8.5): cached totals come from the server for
	// clean innings, every other figure is computed locally.
	for i := range sc.Innings {
		iv := &sc.Innings[i]
		t := set.Innings(inputs[i])
		c := caches[iv.ID]
		serverOK := !iv.Dirty && c.rbb.Valid && c.et.Valid && c.gt.Valid && c.cw.Valid
		cached := func(server sql.NullInt64, local int) formulas.Computed {
			if serverOK {
				return set.Int(int(server.Int64), formulas.SourceServer)
			}
			return set.Int(local, formulas.SourceLocal)
		}
		iv.Summary = InningsSummary{
			RunsByBat: cached(c.rbb, t.RunsByBat), ExtrasTotal: cached(c.et, t.ExtrasTotal), PenaltyRuns: iv.Extras.PenaltyRuns,
			GrandTotal: cached(c.gt, t.GrandTotal), ComputedWickets: cached(c.cw, t.ComputedWickets),
			OversForRate: overs.FromBalls(t.BallsForRate), RunRate: set.Ratio(t.RunRate, formulas.SourceLocal),
			RunsPerWicket: set.Ratio(t.RunsPerWicket, formulas.SourceLocal), DurationFromTimes: set.IntPtr(t.DurationFromTimes, formulas.SourceLocal),
		}
		tb := overs.FromBalls(t.BowlingTotalsBalls)
		iv.BowlingExtras = BowlingSummaryRow{Runs: set.Int(t.BowlingExtrasRuns, formulas.SourceLocal), Wickets: set.Int(t.OtherDismissals, formulas.SourceLocal)}
		iv.BowlingTotals = BowlingSummaryRow{Overs: &tb, Runs: set.Int(t.BowlingTotalsRuns, formulas.SourceLocal), Wickets: set.Int(t.BowlingTotalsWickets, formulas.SourceLocal)}
	}
	sc.Findings = set.Consistency(set, formulas.MatchInput{OversPerInnings: m.OversPerInnings, ResultEntered: m.ResultType != nil, Innings: inputs})
	if sc.Findings == nil {
		sc.Findings = []formulas.Finding{}
	}
	return true, nil
}
