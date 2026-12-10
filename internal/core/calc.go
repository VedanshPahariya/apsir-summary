package core

import (
	"context"
	"database/sql"
	"errors"

	"github.com/upca/cricketsummary/internal/formulas"
)

// LoadInningsInput builds the formula input for one innings from live rows.
// It is shared by commands (inside the write transaction) and queries.
func LoadInningsInput(ctx context.Context, q querier, inningsID string) (formulas.InningsInput, bool, error) {
	var in formulas.InningsInput
	inn, err := queryRows(ctx, q, `SELECT id, innings_number, byes, leg_byes, wides, no_balls, penalty_runs, legal_balls, wickets,
		duration_minutes, coalesce(started_at, '') AS started_at, coalesce(finished_at, '') AS finished_at
		FROM innings WHERE id = ? AND deleted_at IS NULL`, inningsID)
	if err != nil || len(inn) == 0 {
		return in, false, err
	}
	r := inn[0]
	in = formulas.InningsInput{
		ID: inningsID, Number: int(asInt(r["innings_number"])),
		Byes: int(asInt(r["byes"])), LegByes: int(asInt(r["leg_byes"])), Wides: int(asInt(r["wides"])),
		NoBalls: int(asInt(r["no_balls"])), Penalty: int(asInt(r["penalty_runs"])),
		EnteredBalls: intPtr(r["legal_balls"]), EnteredWickets: intPtr(r["wickets"]), Duration: intPtr(r["duration_minutes"]),
		StartedAt: asStr(r["started_at"]), FinishedAt: asStr(r["finished_at"]),
	}
	bat, err := queryRows(ctx, q, `SELECT b.id, b.batting_position, b.dismissal_type_id, b.runs, b.balls, b.minutes, b.fours, b.sixes,
		coalesce(d.counts_as_wicket, 0) AS w, coalesce(d.credited_to_bowler, 0) AS c
		FROM batting_entries b LEFT JOIN dismissal_types d ON d.id = b.dismissal_type_id
		WHERE b.innings_id = ? AND b.deleted_at IS NULL ORDER BY b.batting_position`, inningsID)
	if err != nil {
		return in, false, err
	}
	for _, b := range bat {
		in.Batting = append(in.Batting, formulas.BattingRow{
			EntryID: asStr(b["id"]), Position: int(asInt(b["batting_position"])),
			Batted: b["dismissal_type_id"] != nil, CountsAsWicket: asInt(b["w"]) == 1, CreditedToBowler: asInt(b["c"]) == 1,
			Runs: int(asInt(b["runs"])), Balls: intPtr(b["balls"]), Minutes: intPtr(b["minutes"]),
			Fours: int(asInt(b["fours"])), Sixes: int(asInt(b["sixes"])),
		})
	}
	bowl, err := queryRows(ctx, q, `SELECT id, legal_balls, maidens, runs_conceded, wickets, wides, no_balls
		FROM bowling_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY bowling_order`, inningsID)
	if err != nil {
		return in, false, err
	}
	for _, b := range bowl {
		in.Bowling = append(in.Bowling, formulas.BowlingRow{
			EntryID: asStr(b["id"]), LegalBalls: int(asInt(b["legal_balls"])), Maidens: int(asInt(b["maidens"])),
			RunsConceded: int(asInt(b["runs_conceded"])), Wickets: int(asInt(b["wickets"])),
			Wides: int(asInt(b["wides"])), NoBalls: int(asInt(b["no_balls"])),
		})
	}
	fow, err := queryRows(ctx, q, `SELECT id, wicket_number, score, at_balls FROM fall_of_wickets
		WHERE innings_id = ? AND deleted_at IS NULL ORDER BY wicket_number`, inningsID)
	if err != nil {
		return in, false, err
	}
	for _, f := range fow {
		in.FallOfWickets = append(in.FallOfWickets, formulas.FOWRow{EntryID: asStr(f["id"]),
			WicketNumber: int(asInt(f["wicket_number"])), Score: int(asInt(f["score"])), AtBalls: intPtr(f["at_balls"])})
	}
	ms, err := queryRows(ctx, q, `SELECT id, milestone_runs, minutes, balls FROM innings_milestones
		WHERE innings_id = ? AND deleted_at IS NULL ORDER BY milestone_runs`, inningsID)
	if err != nil {
		return in, false, err
	}
	for _, m := range ms {
		in.TeamMilestones = append(in.TeamMilestones, formulas.MilestoneRow{EntryID: asStr(m["id"]),
			Runs: int(asInt(m["milestone_runs"])), Minutes: intPtr(m["minutes"]), Balls: intPtr(m["balls"])})
	}
	return in, true, nil
}

// CalcJSON renders every innings output of the set as the l_calc document.
func CalcJSON(s *formulas.Set, t formulas.InningsTotals) map[string]any {
	ratio := func(r formulas.Ratio) any {
		if r.IsNull() {
			return nil
		}
		return formulas.Round(r, s.Params.DecimalPlaces, s.Params.Rounding)
	}
	var dur any
	if t.DurationFromTimes != nil {
		dur = *t.DurationFromTimes
	}
	return map[string]any{
		"runs_by_bat": t.RunsByBat, "extras_total": t.ExtrasTotal, "grand_total": t.GrandTotal,
		"computed_wickets": t.ComputedWickets, "bowler_credited": t.BowlerCredited, "other_dismissals": t.OtherDismissals,
		"bowling_extras_runs": t.BowlingExtrasRuns, "bowling_totals_runs": t.BowlingTotalsRuns,
		"bowling_totals_wickets": t.BowlingTotalsWickets, "bowling_totals_balls": t.BowlingTotalsBalls,
		"balls_for_rate": t.BallsForRate, "run_rate": ratio(t.RunRate), "runs_per_wicket": ratio(t.RunsPerWicket),
		"duration_from_times": dur, "formula_set": string(s.ID),
	}
}

func (w *Writer) recalcInnings(id string) error {
	in, ok, err := LoadInningsInput(w.ctx, w.tx, id)
	if err != nil || !ok {
		return err
	}
	s := formulas.Active()
	doc := CalcJSON(s, s.Innings(in))
	return w.setCols("innings", id, map[string]any{"l_calc": jsonOf(doc), "l_calc_formula_set": string(s.ID)})
}

// RecalcAll recomputes l_calc for every innings whose stored set differs from
// the active set (Section 8.6 step 5). It returns how many were updated.
func RecalcAll(ctx context.Context, e *Env) (int, error) {
	n := 0
	err := e.DB.Write(ctx, func(tx *sql.Tx) error {
		active := string(formulas.Active().ID)
		rows, err := queryRows(ctx, tx, `SELECT id FROM innings WHERE deleted_at IS NULL
			AND (l_calc_formula_set IS NULL OR l_calc_formula_set <> ?)`, active)
		if err != nil {
			return err
		}
		w := newWriter(ctx, tx, e, Session{})
		for _, r := range rows {
			if err := w.recalcInnings(asStr(r["id"])); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// predictStatus applies BE §9.8 locally: draft → in_progress (an innings has
// a start time or a batting row) → completed (a result is saved). status is
// never pushed; the server's value replaces it on pull.
func (w *Writer) predictStatus(matchID string) error {
	m, err := w.Get("matches", matchID)
	if err != nil || m == nil || m["deleted_at"] != nil {
		return err
	}
	cur := asStr(m["status"])
	if cur == "finalized" {
		return nil
	}
	next := "draft"
	if m["result_type_id"] != nil {
		next = "completed"
	} else {
		var started int
		err := w.tx.QueryRowContext(w.ctx, `SELECT EXISTS (
			SELECT 1 FROM innings i WHERE i.match_id = ? AND i.deleted_at IS NULL AND (i.started_at IS NOT NULL OR EXISTS (
				SELECT 1 FROM batting_entries b WHERE b.innings_id = i.id AND b.deleted_at IS NULL)))`, matchID).Scan(&started)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if started == 1 {
			next = "in_progress"
		}
	}
	if next == cur {
		return nil
	}
	return w.setCols("matches", matchID, map[string]any{"status": next})
}
