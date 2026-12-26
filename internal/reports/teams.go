package reports

import (
	"context"
	"database/sql"
	"sort"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/overs"
)

// StandingRow is one side in the team standings.
type StandingRow struct {
	TeamID     string `json:"team_id"`
	Team       string `json:"team"`
	Played     int    `json:"played"`
	Won        int    `json:"won"`
	Lost       int    `json:"lost"`
	NoDecision int    `json:"no_decision"` // tied, no result or abandoned
	RunsFor    int    `json:"runs_for"`
	// OversFor and OversAgainst are the overs counted for net run rate
	// (team.balls_for_nrr: the full quota when a side was all out).
	OversFor     overs.Value       `json:"overs_for"`
	RunsAgainst  int               `json:"runs_against"`
	OversAgainst overs.Value       `json:"overs_against"`
	WicketsLost  int               `json:"wickets_lost"`
	WicketsTaken int               `json:"wickets_taken"`
	RunRate      formulas.Computed `json:"run_rate"`
	NetRunRate   formulas.Computed `json:"net_run_rate"`
	RunQuotient  formulas.Computed `json:"run_quotient"`
	OverRate     formulas.Computed `json:"over_rate"`
}

// StandingSorts are the allowed sort keys.
var StandingSorts = map[string]bool{"won": true, "net_run_rate": true, "run_quotient": true, "run_rate": true, "over_rate": true, "played": true}

// Standings returns the team table over counting matches: results from the
// match result, and run rate, net run rate, run quotient and over rate from
// the active formula set. Innings totals come from each innings' l_calc
// (computed on this device), falling back to the server's stored totals.
func (r Reports) Standings(ctx context.Context, f Filters, sortBy string) ([]StandingRow, error) {
	if sortBy == "" {
		sortBy = "won"
	}
	if !StandingSorts[sortBy] {
		return nil, apperr.WithMessage(apperr.ValidationFailed, "Sorting by %q is not supported.", sortBy)
	}
	s := formulas.Active()
	where, args := matchWhere(f, true, s)

	type acc struct {
		row StandingRow
		agg formulas.TeamAgg
	}
	accs := map[string]*acc{}
	get := func(id, name string) *acc {
		a := accs[id]
		if a == nil {
			a = &acc{row: StandingRow{TeamID: id, Team: name}}
			accs[id] = a
		}
		if a.row.Team == "" {
			a.row.Team = name
		}
		return a
	}

	// Results: one row per counting match.
	err := r.rows(ctx, `SELECT m.team_a_id, coalesce(ta.team_name, ''), m.team_b_id, coalesce(tb.team_name, ''), coalesce(m.winner_team_id, '')
		FROM matches m LEFT JOIN tournaments t ON t.id = m.tournament_id
		LEFT JOIN teams ta ON ta.id = m.team_a_id LEFT JOIN teams tb ON tb.id = m.team_b_id
		WHERE `+where, args, func(rows *sql.Rows) error {
		var aID, aName, bID, bName, winner string
		if err := rows.Scan(&aID, &aName, &bID, &bName, &winner); err != nil {
			return err
		}
		for _, side := range [][2]string{{aID, aName}, {bID, bName}} {
			x := get(side[0], side[1])
			x.row.Played++
			switch winner {
			case "":
				x.row.NoDecision++
			case side[0]:
				x.row.Won++
			default:
				x.row.Lost++
			}
		}
		return nil
	})
	if err != nil {
		return nil, fail(err)
	}

	// Innings: runs, balls and wickets for the batting side, against for the bowling side.
	err = r.rows(ctx, `SELECT i.batting_team_id, i.bowling_team_id,
			coalesce(json_extract(i.l_calc, '$.grand_total'), i.grand_total, 0),
			coalesce(json_extract(i.l_calc, '$.balls_for_rate'), i.legal_balls, 0),
			coalesce(json_extract(i.l_calc, '$.computed_wickets'), i.computed_wickets, 0),
			coalesce(i.closure = 'all_out', 0),
			coalesce(i.duration_minutes, json_extract(i.l_calc, '$.duration_from_times')),
			m.overs_per_innings
		FROM innings i JOIN matches m ON m.id = i.match_id LEFT JOIN tournaments t ON t.id = m.tournament_id
		WHERE i.deleted_at IS NULL AND `+where, args, func(rows *sql.Rows) error {
		var bat, bowl string
		var runs, balls, wkts int
		var allOut bool
		var minutes, quotaOvers sql.NullInt64
		if err := rows.Scan(&bat, &bowl, &runs, &balls, &wkts, &allOut, &minutes, &quotaOvers); err != nil {
			return err
		}
		in := formulas.TeamInnings{Runs: runs, Balls: balls, Wickets: wkts, ClosedAllOut: allOut}
		if quotaOvers.Valid {
			q := int(quotaOvers.Int64)
			in.QuotaOvers = &q
		}
		nrrBalls := s.TeamBallsForNRR(s, in)
		b, w := get(bat, ""), get(bowl, "")
		b.agg.RunsFor += runs
		b.agg.BallsFaced += balls
		b.agg.BallsForNRR += nrrBalls
		b.agg.WicketsLost += wkts
		w.agg.RunsAgainst += runs
		w.agg.BallsAgainstNRR += nrrBalls
		w.agg.WicketsTaken += wkts
		if minutes.Valid && minutes.Int64 > 0 && balls > 0 {
			w.agg.BallsBowledTimed += balls
			w.agg.MinutesBowled += int(minutes.Int64)
		}
		return nil
	})
	if err != nil {
		return nil, fail(err)
	}

	// Names for sides only seen in innings (a filtered team's opponents).
	out := make([]StandingRow, 0, len(accs))
	stats := map[string]formulas.TeamStats{}
	for id, a := range accs {
		if a.row.Team == "" {
			_ = r.DB.Read(ctx, func(db *sql.DB) error {
				return db.QueryRowContext(ctx, `SELECT coalesce(team_name, '') FROM teams WHERE id = ?`, id).Scan(&a.row.Team)
			})
		}
		x := a.row
		ts := s.Team(a.agg)
		stats[id] = ts
		x.RunsFor, x.RunsAgainst = a.agg.RunsFor, a.agg.RunsAgainst
		x.WicketsLost, x.WicketsTaken = a.agg.WicketsLost, a.agg.WicketsTaken
		x.OversFor, x.OversAgainst = overs.FromBalls(a.agg.BallsForNRR), overs.FromBalls(a.agg.BallsAgainstNRR)
		x.RunRate = s.Ratio(ts.RunRate, formulas.SourceLocal)
		x.NetRunRate = s.Ratio(ts.NetRunRate, formulas.SourceLocal)
		x.RunQuotient = s.Ratio(ts.RunQuotient, formulas.SourceLocal)
		x.OverRate = s.Ratio(ts.OverRate, formulas.SourceLocal)
		out = append(out, x)
	}

	key := func(x StandingRow) formulas.Ratio {
		ts := stats[x.TeamID]
		switch sortBy {
		case "net_run_rate":
			return ts.NetRunRate
		case "run_quotient":
			return ts.RunQuotient
		case "run_rate":
			return ts.RunRate
		case "over_rate":
			return ts.OverRate
		case "played":
			return formulas.Int(x.Played)
		}
		return formulas.Int(x.Won)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ki, kj := key(out[i]), key(out[j])
		if ki.IsNull() != kj.IsNull() {
			return !ki.IsNull()
		}
		if c := ki.Cmp(kj); c != 0 {
			return c > 0
		}
		// Ties: wins, then net run rate, then name.
		if out[i].Won != out[j].Won {
			return out[i].Won > out[j].Won
		}
		ni, nj := stats[out[i].TeamID].NetRunRate, stats[out[j].TeamID].NetRunRate
		if ni.IsNull() != nj.IsNull() {
			return !ni.IsNull()
		}
		if c := ni.Cmp(nj); c != 0 {
			return c > 0
		}
		return out[i].Team < out[j].Team
	})
	return out, nil
}
