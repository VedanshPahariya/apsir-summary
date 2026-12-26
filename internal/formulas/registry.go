package formulas

import (
	"fmt"
	"strconv"
	"sync/atomic"
)

// Set is a complete, versioned set of formulas. Every catalogue ID is a field,
// so a set missing a formula does not compile. Each function receives the set
// itself, so overriding one formula (say RunsByBat) flows into every formula
// built on it (GrandTotal, RunRate, checks…).
type Set struct {
	ID     SetID
	Status Status
	Params Params

	RunsByBat            func(s *Set, in InningsInput) int
	ExtrasTotal          func(s *Set, in InningsInput) int
	GrandTotal           func(s *Set, in InningsInput) int
	ComputedWickets      func(s *Set, in InningsInput) int
	BowlerCredited       func(s *Set, in InningsInput) int
	OtherDismissals      func(s *Set, in InningsInput) int
	BowlingExtrasRuns    func(s *Set, in InningsInput) int
	BowlingTotalsRuns    func(s *Set, in InningsInput) int
	BowlingTotalsWickets func(s *Set, in InningsInput) int
	BowlingTotalsBalls   func(s *Set, in InningsInput) int
	BallsForRate         func(s *Set, in InningsInput) int
	RunRate              func(s *Set, in InningsInput) Ratio
	RunsPerWicket        func(s *Set, in InningsInput) Ratio
	DurationFromTimes    func(s *Set, start, finish string) *int

	BattingInnings    func(s *Set, a BattingAgg) int
	BattingNotOuts    func(s *Set, a BattingAgg) int
	BattingAverage    func(s *Set, a BattingAgg) Ratio
	BattingStrikeRate func(s *Set, a BattingAgg) Ratio
	IsFifty           func(s *Set, runs int) bool
	IsHundred         func(s *Set, runs int) bool
	HighScore         func(s *Set, runs int, notOut bool) string

	BowlingAverage    func(s *Set, a BowlingAgg) Ratio
	BowlingEconomy    func(s *Set, a BowlingAgg) Ratio
	BowlingStrikeRate func(s *Set, a BowlingAgg) Ratio
	BetterBowling     func(s *Set, a, b Figure) bool

	TeamAllOut      func(s *Set, in TeamInnings) bool
	TeamBallsForNRR func(s *Set, in TeamInnings) int
	TeamRunRate     func(s *Set, a TeamAgg) Ratio
	TeamNetRunRate  func(s *Set, a TeamAgg) Ratio
	TeamRunQuotient func(s *Set, a TeamAgg) Ratio
	TeamOverRate    func(s *Set, a TeamAgg) Ratio

	MatchCounts func(s *Set, status string) bool

	Consistency func(s *Set, m MatchInput) []Finding
}

// Catalogue lists every formula ID with its description, provisional
// definition and null rule. docs/FORMULAS.md is generated from it.
var Catalogue = []CatalogueEntry{
	{"innings.runs_by_bat", "Runs scored by bat", "Σ batting runs", "—"},
	{"innings.extras_total", "Extra total", "byes + leg byes + wides + no-balls", "—"},
	{"innings.grand_total", "Grand total", "runs by bat + extras total + penalty runs", "—"},
	{"innings.computed_wickets", "Wickets from dismissals", "count of batting rows whose dismissal counts_as_wicket", "—"},
	{"innings.bowler_credited", "Wickets credited to bowlers", "count whose dismissal credited_to_bowler", "—"},
	{"innings.other_dismissals", "Wickets not credited to bowlers", "computed wickets − bowler credited", "—"},
	{"innings.bowling_extras_runs", "\"Bowling Extras & Other Dismissals\" R", "byes + leg byes + penalty runs (BE A7; depends on Q1)", "—"},
	{"innings.bowling_totals_runs", "Bowling totals R", "Σ bowler runs_conceded + bowling extras runs", "—"},
	{"innings.bowling_totals_wickets", "Bowling totals W", "Σ bowler wickets + other dismissals", "—"},
	{"innings.bowling_totals_balls", "Bowling totals O", "Σ bowler legal_balls", "—"},
	{"innings.balls_for_rate", "Balls used for rates", "entered legal_balls, else bowling totals balls", "—"},
	{"innings.run_rate", "Run rate", "grand total ÷ (balls ÷ 6), 2 dp", "null when balls = 0"},
	{"innings.runs_per_wicket", "Runs per wicket", "grand total ÷ computed wickets, 2 dp", "null when wickets = 0"},
	{"innings.duration_from_times", "Minutes between start and finish", "finish − start, +1440 when finish < start", "null when either time missing"},
	{"batting.innings", "Innings batted", "rows with a dismissal type set (empty = did not bat)", "—"},
	{"batting.not_outs", "Not outs", "batted rows whose dismissal does not count as a wicket", "—"},
	{"batting.average", "Batting average", "runs ÷ dismissals, 2 dp", "null when dismissals = 0"},
	{"batting.strike_rate", "Batting strike rate", "runs × 100 ÷ balls, 2 dp", "null when balls = 0"},
	{"batting.fifties", "Fifties", "runs ≥ 50 and < 100 (thresholds are set parameters)", "—"},
	{"batting.hundreds", "Hundreds", "runs ≥ 100 (threshold is a set parameter)", "—"},
	{"batting.high_score", "Highest score", "max runs, with * when not out", "null when no innings"},
	{"bowling.average", "Bowling average", "runs conceded ÷ wickets, 2 dp", "null when wickets = 0"},
	{"bowling.economy", "Economy", "runs conceded ÷ (balls ÷ 6), 2 dp", "null when balls = 0"},
	{"bowling.strike_rate", "Bowling strike rate", "balls ÷ wickets, 2 dp", "null when wickets = 0"},
	{"bowling.best", "Best bowling in one innings", "most wickets, then fewest runs", "null when no spells"},
	{"team.all_out", "Whether a side was all out", "innings closed as all out, or wickets lost ≥ 10 (set parameter)", "—"},
	{"team.balls_for_nrr", "Balls counted for net run rate", "the full quota (overs per innings × 6) when the side was all out, else balls faced", "—"},
	{"team.run_rate", "Team runs per over", "runs scored ÷ balls faced × 6, 2 dp", "null when balls = 0"},
	{"team.net_run_rate", "Net run rate", "runs scored ÷ overs faced − runs conceded ÷ overs bowled (overs from team.balls_for_nrr), 2 dp", "null when either side's balls = 0"},
	{"team.run_quotient", "Run quotient", "(runs scored ÷ wickets lost) ÷ (runs conceded ÷ wickets taken), 2 dp", "null when wickets lost, wickets taken or runs conceded = 0"},
	{"team.over_rate", "Over rate (overs per hour)", "overs bowled ÷ minutes × 60, over innings whose duration is known, 2 dp", "null when minutes = 0"},
	{"stats.match_counts", "Whether a match counts for statistics", "status completed or finalized", "—"},
}

// CatalogueEntry documents one formula ID.
type CatalogueEntry struct {
	ID, Description, Provisional, NullRule string
}

var (
	registry = map[SetID]*Set{}
	active   atomic.Pointer[Set]
)

func register(s *Set) *Set {
	if _, dup := registry[s.ID]; dup {
		panic("formulas: duplicate set " + string(s.ID))
	}
	registry[s.ID] = s
	return s
}

// Active returns the active set. Changed only by a release (Section 8.6);
// tests may switch it with UseForTest.
func Active() *Set { return active.Load() }

// Lookup returns a registered set.
func Lookup(id SetID) (*Set, bool) {
	s, ok := registry[id]
	return s, ok
}

// UseForTest switches the active set and returns a restore func.
func UseForTest(id SetID) (restore func(), err error) {
	s, ok := registry[id]
	if !ok {
		return nil, fmt.Errorf("unknown formula set %q", id)
	}
	prev := active.Swap(s)
	return func() { active.Store(prev) }, nil
}

// NeedsRecalc reports whether a stored l_calc produced by storedSet must be
// recomputed with the active set (Section 8.6 step 5).
func NeedsRecalc(storedSet string) bool { return storedSet != string(Active().ID) }

// Innings computes every innings.* output.
func (s *Set) Innings(in InningsInput) InningsTotals {
	return InningsTotals{
		RunsByBat:            s.RunsByBat(s, in),
		ExtrasTotal:          s.ExtrasTotal(s, in),
		GrandTotal:           s.GrandTotal(s, in),
		ComputedWickets:      s.ComputedWickets(s, in),
		BowlerCredited:       s.BowlerCredited(s, in),
		OtherDismissals:      s.OtherDismissals(s, in),
		BowlingExtrasRuns:    s.BowlingExtrasRuns(s, in),
		BowlingTotalsRuns:    s.BowlingTotalsRuns(s, in),
		BowlingTotalsWickets: s.BowlingTotalsWickets(s, in),
		BowlingTotalsBalls:   s.BowlingTotalsBalls(s, in),
		BallsForRate:         s.BallsForRate(s, in),
		RunRate:              s.RunRate(s, in),
		RunsPerWicket:        s.RunsPerWicket(s, in),
		DurationFromTimes:    s.DurationFromTimes(s, in.StartedAt, in.FinishedAt),
	}
}

// Batting computes the derived batting figures from raw aggregates.
func (s *Set) Batting(a BattingAgg) BattingStats {
	return BattingStats{
		Innings:    s.BattingInnings(s, a),
		NotOuts:    s.BattingNotOuts(s, a),
		Average:    s.BattingAverage(s, a),
		StrikeRate: s.BattingStrikeRate(s, a),
	}
}

// Bowling computes the derived bowling figures from raw aggregates.
func (s *Set) Bowling(a BowlingAgg) BowlingStats {
	return BowlingStats{
		Average:    s.BowlingAverage(s, a),
		Economy:    s.BowlingEconomy(s, a),
		StrikeRate: s.BowlingStrikeRate(s, a),
	}
}

// Team computes the derived team figures from raw aggregates.
func (s *Set) Team(a TeamAgg) TeamStats {
	return TeamStats{
		RunRate:     s.TeamRunRate(s, a),
		NetRunRate:  s.TeamNetRunRate(s, a),
		RunQuotient: s.TeamRunQuotient(s, a),
		OverRate:    s.TeamOverRate(s, a),
	}
}

// Ratio labels a ratio output.
func (s *Set) Ratio(r Ratio, source string) Computed {
	c := Computed{Source: source, FormulaSet: string(s.ID), Provisional: s.Status == Provisional}
	if r.IsNull() {
		c.Null, c.Display = true, "—"
		return c
	}
	v := Round(r, s.Params.DecimalPlaces, s.Params.Rounding)
	c.Value, c.Display = &v, v
	return c
}

// Int labels an integer output.
func (s *Set) Int(n int, source string) Computed {
	v := strconv.Itoa(n)
	return Computed{Value: &v, Display: v, Source: source, FormulaSet: string(s.ID), Provisional: s.Status == Provisional}
}

// IntPtr labels a nullable integer output.
func (s *Set) IntPtr(n *int, source string) Computed {
	if n == nil {
		return Computed{Null: true, Display: "—", Source: source, FormulaSet: string(s.ID), Provisional: s.Status == Provisional}
	}
	return s.Int(*n, source)
}
