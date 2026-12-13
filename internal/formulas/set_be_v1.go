package formulas

import (
	"fmt"
	"sort"
	"strconv"
)

// BEv1 is the provisional set copied from BE §9.4, §9.5 and §9.9. Every
// formula awaits the owner's confirmation (Q-D1).
var BEv1 = register(&Set{
	ID:     "be_v1",
	Status: Provisional,
	Params: Params{
		DecimalPlaces:            2,
		Rounding:                 HalfAwayFromZero,
		FiftyThreshold:           50,
		HundredThreshold:         100,
		DurationToleranceMinutes: 5,
		BallsPerOver:             6,
		AllOutWickets:            10,
	},

	RunsByBat: func(_ *Set, in InningsInput) int {
		t := 0
		for _, b := range in.Batting {
			t += b.Runs
		}
		return t
	},
	ExtrasTotal: func(_ *Set, in InningsInput) int {
		return in.Byes + in.LegByes + in.Wides + in.NoBalls
	},
	GrandTotal: func(s *Set, in InningsInput) int {
		return s.RunsByBat(s, in) + s.ExtrasTotal(s, in) + in.Penalty
	},
	ComputedWickets: func(_ *Set, in InningsInput) int {
		n := 0
		for _, b := range in.Batting {
			if b.Batted && b.CountsAsWicket {
				n++
			}
		}
		return n
	},
	BowlerCredited: func(_ *Set, in InningsInput) int {
		n := 0
		for _, b := range in.Batting {
			if b.Batted && b.CreditedToBowler {
				n++
			}
		}
		return n
	},
	OtherDismissals: func(s *Set, in InningsInput) int {
		return s.ComputedWickets(s, in) - s.BowlerCredited(s, in)
	},
	BowlingExtrasRuns: func(_ *Set, in InningsInput) int {
		return in.Byes + in.LegByes + in.Penalty
	},
	BowlingTotalsRuns: func(s *Set, in InningsInput) int {
		t := 0
		for _, b := range in.Bowling {
			t += b.RunsConceded
		}
		return t + s.BowlingExtrasRuns(s, in)
	},
	BowlingTotalsWickets: func(s *Set, in InningsInput) int {
		t := 0
		for _, b := range in.Bowling {
			t += b.Wickets
		}
		return t + s.OtherDismissals(s, in)
	},
	BowlingTotalsBalls: func(_ *Set, in InningsInput) int {
		t := 0
		for _, b := range in.Bowling {
			t += b.LegalBalls
		}
		return t
	},
	BallsForRate: func(s *Set, in InningsInput) int {
		if in.EnteredBalls != nil {
			return *in.EnteredBalls
		}
		return s.BowlingTotalsBalls(s, in)
	},
	RunRate: func(s *Set, in InningsInput) Ratio {
		// grand total ÷ (balls ÷ bpo) = grand total × bpo ÷ balls
		return Div(s.GrandTotal(s, in)*s.Params.BallsPerOver, s.BallsForRate(s, in))
	},
	RunsPerWicket: func(s *Set, in InningsInput) Ratio {
		return Div(s.GrandTotal(s, in), s.ComputedWickets(s, in))
	},
	DurationFromTimes: func(_ *Set, start, finish string) *int {
		a, okA := minutesOfDay(start)
		b, okB := minutesOfDay(finish)
		if !okA || !okB {
			return nil
		}
		d := b - a
		if d < 0 {
			d += 24 * 60
		}
		return &d
	},

	BattingInnings: func(_ *Set, a BattingAgg) int { return a.BattedRows },
	BattingNotOuts: func(_ *Set, a BattingAgg) int { return a.BattedRows - a.WicketRows },
	BattingAverage: func(_ *Set, a BattingAgg) Ratio { return Div(a.Runs, a.WicketRows) },
	BattingStrikeRate: func(_ *Set, a BattingAgg) Ratio {
		return Div(a.Runs*100, a.Balls)
	},
	IsFifty: func(s *Set, runs int) bool {
		return runs >= s.Params.FiftyThreshold && runs < s.Params.HundredThreshold
	},
	IsHundred: func(s *Set, runs int) bool { return runs >= s.Params.HundredThreshold },
	HighScore: func(_ *Set, runs int, notOut bool) string {
		if notOut {
			return strconv.Itoa(runs) + "*"
		}
		return strconv.Itoa(runs)
	},

	BowlingAverage: func(_ *Set, a BowlingAgg) Ratio { return Div(a.Runs, a.Wickets) },
	BowlingEconomy: func(s *Set, a BowlingAgg) Ratio {
		return Div(a.Runs*s.Params.BallsPerOver, a.Balls)
	},
	BowlingStrikeRate: func(_ *Set, a BowlingAgg) Ratio { return Div(a.Balls, a.Wickets) },
	BetterBowling: func(_ *Set, a, b Figure) bool {
		if a.Wickets != b.Wickets {
			return a.Wickets > b.Wickets
		}
		return a.Runs < b.Runs
	},

	// Team formulas from the owner's formula sheet (2026-12-14). The owner
	// chose the ICC rule for net run rate: a side bowled out counts its full
	// quota of overs.
	TeamAllOut: func(s *Set, in TeamInnings) bool {
		return in.ClosedAllOut || in.Wickets >= s.Params.AllOutWickets
	},
	TeamBallsForNRR: func(s *Set, in TeamInnings) int {
		if !s.TeamAllOut(s, in) || in.QuotaOvers == nil {
			return in.Balls
		}
		if quota := *in.QuotaOvers * s.Params.BallsPerOver; quota > in.Balls {
			return quota
		}
		return in.Balls
	},
	TeamRunRate: func(s *Set, a TeamAgg) Ratio {
		return Div(a.RunsFor*s.Params.BallsPerOver, a.BallsFaced)
	},
	TeamNetRunRate: func(s *Set, a TeamAgg) Ratio {
		bpo := s.Params.BallsPerOver
		return Sub(Div(a.RunsFor*bpo, a.BallsForNRR), Div(a.RunsAgainst*bpo, a.BallsAgainstNRR))
	},
	TeamRunQuotient: func(_ *Set, a TeamAgg) Ratio {
		return DivRat(Div(a.RunsFor, a.WicketsLost), Div(a.RunsAgainst, a.WicketsTaken))
	},
	TeamOverRate: func(s *Set, a TeamAgg) Ratio {
		// (balls ÷ bpo) ÷ minutes × 60
		return Div(a.BallsBowledTimed*60, a.MinutesBowled*s.Params.BallsPerOver)
	},

	MatchCounts: func(_ *Set, status string) bool {
		return status == "completed" || status == "finalized"
	},

	Consistency: beV1Consistency,
})

// OwnerV1 is the placeholder for the owner's formulas (Section 8.6). It
// starts as a copy of be_v1 and overrides nothing yet.
var OwnerV1 = register(derive(BEv1, "owner_v1", Provisional))

func init() { active.Store(BEv1) }

// derive copies a set under a new id; callers override fields afterwards.
func derive(base *Set, id SetID, status Status) *Set {
	c := *base
	c.ID, c.Status = id, status
	return &c
}

func minutesOfDay(hhmm string) (int, bool) {
	if len(hhmm) < 5 || hhmm[2] != ':' {
		return 0, false
	}
	h, err1 := strconv.Atoi(hhmm[:2])
	m, err2 := strconv.Atoi(hhmm[3:5])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func beV1Consistency(s *Set, m MatchInput) []Finding {
	var out []Finding
	add := func(code, inningsID, path, format string, args ...any) {
		out = append(out, Finding{Code: code, Severity: "warning", InningsID: inningsID, Path: path, Message: fmt.Sprintf(format, args...)})
	}
	for _, in := range m.Innings {
		t := s.Innings(in)
		label := fmt.Sprintf("Innings %d", in.Number)

		if t.BowlingTotalsRuns != t.GrandTotal {
			add(BowlingRunsMismatch, in.ID, "bowling", "%s: bowling totals runs %d do not equal the grand total %d.", label, t.BowlingTotalsRuns, t.GrandTotal)
		}
		if t.BowlingTotalsWickets != t.ComputedWickets {
			add(BowlingWicketsMismatch, in.ID, "bowling", "%s: bowling totals wickets %d do not equal wickets from dismissals %d.", label, t.BowlingTotalsWickets, t.ComputedWickets)
		}
		wides, noBalls := 0, 0
		for _, b := range in.Bowling {
			wides += b.Wides
			noBalls += b.NoBalls
		}
		if wides != in.Wides {
			add(WidesMismatch, in.ID, "wides", "%s: bowlers' wides %d do not equal innings wides %d.", label, wides, in.Wides)
		}
		if noBalls != in.NoBalls {
			add(NoBallsMismatch, in.ID, "no_balls", "%s: bowlers' no-balls %d do not equal innings no-balls %d.", label, noBalls, in.NoBalls)
		}
		if in.EnteredBalls != nil && *in.EnteredBalls != t.BowlingTotalsBalls {
			add(BallsMismatch, in.ID, "overs", "%s: entered overs (%d balls) do not equal the bowlers' total (%d balls).", label, *in.EnteredBalls, t.BowlingTotalsBalls)
		}
		if in.EnteredWickets != nil && *in.EnteredWickets != t.ComputedWickets {
			add(WicketsMismatch, in.ID, "wickets", "%s: entered wickets %d do not equal wickets from dismissals %d.", label, *in.EnteredWickets, t.ComputedWickets)
		}
		if len(in.FallOfWickets) != t.ComputedWickets {
			add(FOWCountMismatch, in.ID, "fall_of_wickets", "%s: %d fall-of-wicket rows for %d wickets.", label, len(in.FallOfWickets), t.ComputedWickets)
		}
		if msg := fowOrder(in.FallOfWickets, t.GrandTotal); msg != "" {
			add(FOWOrder, in.ID, "fall_of_wickets", "%s: %s", label, msg)
		}
		if m.OversPerInnings != nil && t.BallsForRate > *m.OversPerInnings*s.Params.BallsPerOver {
			add(OversLimit, in.ID, "overs", "%s: %d balls exceed the %d-over limit.", label, t.BallsForRate, *m.OversPerInnings)
		}
		if in.Duration != nil && t.DurationFromTimes != nil {
			diff := *in.Duration - *t.DurationFromTimes
			if diff < 0 {
				diff = -diff
			}
			if diff > s.Params.DurationToleranceMinutes {
				add(DurationMismatch, in.ID, "duration_minutes", "%s: duration %d min differs from start/finish (%d min) by more than %d min.", label, *in.Duration, *t.DurationFromTimes, s.Params.DurationToleranceMinutes)
			}
		}
		if msg := milestoneOrder(in.TeamMilestones, t.GrandTotal); msg != "" {
			add(TeamMilestoneOrder, in.ID, "milestones", "%s: %s", label, msg)
		}
	}
	if !m.ResultEntered {
		add(ResultMissing, "", "result", "No result has been entered.")
	}
	return out
}

func fowOrder(rows []FOWRow, grand int) string {
	r := append([]FOWRow(nil), rows...)
	sort.Slice(r, func(i, j int) bool { return r[i].WicketNumber < r[j].WicketNumber })
	for i := 1; i < len(r); i++ {
		if r[i].Score < r[i-1].Score {
			return fmt.Sprintf("score falls from %d to %d at wicket %d.", r[i-1].Score, r[i].Score, r[i].WicketNumber)
		}
		if r[i].AtBalls != nil && r[i-1].AtBalls != nil && *r[i].AtBalls < *r[i-1].AtBalls {
			return fmt.Sprintf("over goes backwards at wicket %d.", r[i].WicketNumber)
		}
	}
	if n := len(r); n > 0 && r[n-1].Score > grand {
		return fmt.Sprintf("last wicket score %d exceeds the grand total %d.", r[n-1].Score, grand)
	}
	return ""
}

func milestoneOrder(rows []MilestoneRow, grand int) string {
	r := append([]MilestoneRow(nil), rows...)
	sort.Slice(r, func(i, j int) bool { return r[i].Runs < r[j].Runs })
	for i, x := range r {
		if x.Runs > grand {
			return fmt.Sprintf("milestone %d exceeds the grand total %d.", x.Runs, grand)
		}
		if i == 0 {
			continue
		}
		p := r[i-1]
		if x.Balls != nil && p.Balls != nil && *x.Balls <= *p.Balls {
			return fmt.Sprintf("milestone %d does not take more balls than %d.", x.Runs, p.Runs)
		}
		if x.Minutes != nil && p.Minutes != nil && *x.Minutes <= *p.Minutes {
			return fmt.Sprintf("milestone %d does not take more minutes than %d.", x.Runs, p.Runs)
		}
	}
	return ""
}
