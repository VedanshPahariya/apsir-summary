// Package formulas is the only home of cricket arithmetic (Section 8).
//
// Every total, rate, average, consistency sum, threshold and tolerance lives
// here as a named, versioned formula in a Set. Other packages build plain
// input structs from SQLite rows and call the Active set. Inputs are integers;
// ratios use math/big.Rat and are rounded once, at output. No float64.
package formulas

// SetID names a formula set ("be_v1", "owner_v1", …).
type SetID string

// Status says whether a set's formulas are confirmed by the owner.
type Status string

const (
	// Provisional sets carry formulas copied from BE, awaiting the owner.
	Provisional Status = "provisional"
	// Confirmed sets carry the owner's formulas.
	Confirmed Status = "confirmed"
)

// Params are the set's numeric parameters.
type Params struct {
	DecimalPlaces            int      // output precision for ratios
	Rounding                 Rounding // rounding mode for ratios
	FiftyThreshold           int      // batting.fifties lower bound (inclusive)
	HundredThreshold         int      // batting.hundreds lower bound (inclusive)
	DurationToleranceMinutes int      // DURATION_MISMATCH tolerance
	BallsPerOver             int      // overs base for rates
	AllOutWickets            int      // wickets that make a side all out (team.all_out)
}

// BattingRow is one batting entry as the formulas see it. Flags come from the
// dismissal type's reference row; codes are never used.
type BattingRow struct {
	EntryID          string
	Position         int
	Batted           bool // a dismissal type is set (empty = did not bat)
	CountsAsWicket   bool
	CreditedToBowler bool
	Runs             int
	Balls            *int
	Minutes          *int
	Fours, Sixes     int
}

// BowlingRow is one bowling entry.
type BowlingRow struct {
	EntryID      string
	LegalBalls   int
	Maidens      int
	RunsConceded int
	Wickets      int
	Wides        int
	NoBalls      int
}

// FOWRow is one fall-of-wicket entry.
type FOWRow struct {
	EntryID      string
	WicketNumber int
	Score        int
	AtBalls      *int
}

// MilestoneRow is a team (or batter) milestone.
type MilestoneRow struct {
	EntryID string
	Runs    int
	Minutes *int
	Balls   *int
}

// InningsInput is everything an innings formula may read.
type InningsInput struct {
	ID                                     string
	Number                                 int
	Byes, LegByes, Wides, NoBalls, Penalty int
	EnteredBalls, EnteredWickets, Duration *int
	StartedAt, FinishedAt                  string // "HH:MM" or ""
	Batting                                []BattingRow
	Bowling                                []BowlingRow
	FallOfWickets                          []FOWRow
	TeamMilestones                         []MilestoneRow
}

// MatchInput is everything a match-level check may read.
type MatchInput struct {
	OversPerInnings *int
	ResultEntered   bool
	Innings         []InningsInput
}

// InningsTotals holds every innings.* catalogue output.
type InningsTotals struct {
	RunsByBat            int
	ExtrasTotal          int
	GrandTotal           int
	ComputedWickets      int
	BowlerCredited       int
	OtherDismissals      int
	BowlingExtrasRuns    int
	BowlingTotalsRuns    int
	BowlingTotalsWickets int
	BowlingTotalsBalls   int
	BallsForRate         int
	RunRate              Ratio
	RunsPerWicket        Ratio
	DurationFromTimes    *int
}

// BattingAgg is raw sums and counts for one batter over many innings, as
// produced by SQL GROUP BY.
type BattingAgg struct {
	BattedRows int // rows with a dismissal type set
	WicketRows int // batted rows whose dismissal counts as a wicket
	Runs       int
	Balls      int // Σ balls over rows where balls was recorded
}

// BattingStats is the derived batting figures.
type BattingStats struct {
	Innings    int
	NotOuts    int
	Average    Ratio
	StrikeRate Ratio
}

// BowlingAgg is raw sums for one bowler over many innings.
type BowlingAgg struct {
	Balls, Maidens, Runs, Wickets int
}

// BowlingStats is the derived bowling figures.
type BowlingStats struct {
	Average    Ratio
	Economy    Ratio
	StrikeRate Ratio
}

// Figure is a bowler's figures in one innings, for best-bowling comparison.
type Figure struct {
	Wickets, Runs int
}

// TeamInnings is one innings of one side, as the team formulas see it.
type TeamInnings struct {
	Runs         int  // grand total
	Balls        int  // legal balls faced (balls used for rates)
	Wickets      int  // wickets lost
	ClosedAllOut bool // the innings was closed as all out
	QuotaOvers   *int // overs per innings; nil = unlimited
}

// TeamAgg is one side's sums over many matches, built from TeamInnings rows
// by the reports package (balls for NRR come from team.balls_for_nrr).
type TeamAgg struct {
	RunsFor          int // Σ grand totals while batting
	BallsFaced       int // Σ legal balls faced
	BallsForNRR      int // Σ balls faced as counted for net run rate
	WicketsLost      int
	RunsAgainst      int // Σ opponents' grand totals
	BallsAgainstNRR  int // Σ opponents' balls as counted for net run rate
	WicketsTaken     int
	BallsBowledTimed int // balls bowled in opponents' innings whose duration is known
	MinutesBowled    int // those innings' minutes
}

// TeamStats is the derived team figures.
type TeamStats struct {
	RunRate     Ratio
	NetRunRate  Ratio
	RunQuotient Ratio
	OverRate    Ratio
}

// Finding is a consistency-check warning (BE §9.5).
type Finding struct {
	Code      string `json:"code"`
	Severity  string `json:"severity"`
	InningsID string `json:"innings_id,omitempty"`
	Path      string `json:"path"`
	Message   string `json:"message"`
}

// Consistency codes (BE §9.5), in catalogue order.
const (
	BowlingRunsMismatch    = "BOWLING_RUNS_MISMATCH"
	BowlingWicketsMismatch = "BOWLING_WICKETS_MISMATCH"
	WidesMismatch          = "WIDES_MISMATCH"
	NoBallsMismatch        = "NO_BALLS_MISMATCH"
	BallsMismatch          = "BALLS_MISMATCH"
	WicketsMismatch        = "WICKETS_MISMATCH"
	FOWCountMismatch       = "FOW_COUNT_MISMATCH"
	FOWOrder               = "FOW_ORDER"
	OversLimit             = "OVERS_LIMIT"
	DurationMismatch       = "DURATION_MISMATCH"
	TeamMilestoneOrder     = "TEAM_MILESTONE_ORDER"
	ResultMissing          = "RESULT_MISSING"
)

// ConsistencyCodes lists all 12 codes.
var ConsistencyCodes = []string{
	BowlingRunsMismatch, BowlingWicketsMismatch, WidesMismatch, NoBallsMismatch,
	BallsMismatch, WicketsMismatch, FOWCountMismatch, FOWOrder, OversLimit,
	DurationMismatch, TeamMilestoneOrder, ResultMissing,
}

// Computed is the labelled output shape every computed value carries.
// Value is the exact rounded decimal as a string ("8.25"), or null.
type Computed struct {
	Value       *string `json:"value"`
	Display     string  `json:"display"`
	Null        bool    `json:"null"`
	Source      string  `json:"source"` // "server" | "local"
	FormulaSet  string  `json:"formula_set"`
	Provisional bool    `json:"provisional"`
}

// Source values for Computed.
const (
	SourceServer = "server"
	SourceLocal  = "local"
)
