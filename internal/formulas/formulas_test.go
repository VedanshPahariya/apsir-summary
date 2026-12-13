package formulas

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"
)

func TestD4T1S1_RoundingHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		num, den int
		dp       int
		want     string
	}{
		{2345, 1000, 2, "2.35"},
		{-2345, 1000, 2, "-2.35"},
		{2344, 1000, 2, "2.34"},
		{1, 3, 2, "0.33"},
		{2, 3, 2, "0.67"},
		{5, 1, 2, "5.00"},
		{1, 200, 2, "0.01"},
		{-1, 300, 2, "0.00"},
		{25, 10, 0, "3"},
	}
	for _, c := range cases {
		if got := Round(Div(c.num, c.den), c.dp, HalfAwayFromZero); got != c.want {
			t.Errorf("Round(%d/%d, %d) = %q, want %q", c.num, c.den, c.dp, got, c.want)
		}
	}
}

func TestD4T1S1_NullsPropagate(t *testing.T) {
	if !Div(5, 0).IsNull() {
		t.Fatal("x/0 must be null")
	}
	if !DivRat(Int(3), Div(1, 0)).IsNull() || !MulInt(Null(), 4).IsNull() || !DivRat(Int(3), Int(0)).IsNull() {
		t.Fatal("null must propagate")
	}
	c := BEv1.Ratio(Null(), SourceLocal)
	if !c.Null || c.Value != nil || c.Display != "—" || !c.Provisional || c.FormulaSet != "be_v1" {
		t.Fatalf("null computed = %+v", c)
	}
}

func TestD4T1S1_NoFloat64InPackage(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range pkgs {
		for name, f := range pkg.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && (id.Name == "float64" || id.Name == "float32") {
					t.Errorf("%s: %s uses a float type; formulas must use exact arithmetic", name, fset.Position(id.Pos()))
				}
				return true
			})
		}
	}
}

type inningsVector struct {
	Name   string            `json:"name"`
	Input  InningsInput      `json:"input"`
	Expect map[string]string `json:"expect"`
}

type playersVectors struct {
	Batting []struct {
		Name   string            `json:"name"`
		Input  BattingAgg        `json:"input"`
		Expect map[string]string `json:"expect"`
	} `json:"batting"`
	Bowling []struct {
		Name   string            `json:"name"`
		Input  BowlingAgg        `json:"input"`
		Expect map[string]string `json:"expect"`
	} `json:"bowling"`
	Milestones []struct {
		Runs    int  `json:"runs"`
		Fifty   bool `json:"fifty"`
		Hundred bool `json:"hundred"`
	} `json:"milestones"`
	HighScore []struct {
		Runs   int    `json:"runs"`
		NotOut bool   `json:"not_out"`
		Expect string `json:"expect"`
	} `json:"high_score"`
	Best []struct {
		A       Figure `json:"a"`
		B       Figure `json:"b"`
		ABetter bool   `json:"a_better"`
	} `json:"best"`
	MatchCounts []struct {
		Status string `json:"status"`
		Expect bool   `json:"expect"`
	} `json:"match_counts"`
}

type teamVectors struct {
	AllOut []struct {
		Name   string      `json:"name"`
		Input  TeamInnings `json:"input"`
		Expect bool        `json:"expect"`
	} `json:"all_out"`
	BallsForNRR []struct {
		Name   string      `json:"name"`
		Input  TeamInnings `json:"input"`
		Expect int         `json:"expect"`
	} `json:"balls_for_nrr"`
	Teams []struct {
		Name   string            `json:"name"`
		Input  TeamAgg           `json:"input"`
		Expect map[string]string `json:"expect"`
	} `json:"teams"`
}

func ratioStr(s *Set, r Ratio) string {
	if r.IsNull() {
		return "null"
	}
	return Round(r, s.Params.DecimalPlaces, s.Params.Rounding)
}

func ptrStr(p *int) string {
	if p == nil {
		return "null"
	}
	return strconv.Itoa(*p)
}

func inningsOutputs(s *Set, in InningsInput) map[string]string {
	t := s.Innings(in)
	return map[string]string{
		"innings.runs_by_bat":            strconv.Itoa(t.RunsByBat),
		"innings.extras_total":           strconv.Itoa(t.ExtrasTotal),
		"innings.grand_total":            strconv.Itoa(t.GrandTotal),
		"innings.computed_wickets":       strconv.Itoa(t.ComputedWickets),
		"innings.bowler_credited":        strconv.Itoa(t.BowlerCredited),
		"innings.other_dismissals":       strconv.Itoa(t.OtherDismissals),
		"innings.bowling_extras_runs":    strconv.Itoa(t.BowlingExtrasRuns),
		"innings.bowling_totals_runs":    strconv.Itoa(t.BowlingTotalsRuns),
		"innings.bowling_totals_wickets": strconv.Itoa(t.BowlingTotalsWickets),
		"innings.bowling_totals_balls":   strconv.Itoa(t.BowlingTotalsBalls),
		"innings.balls_for_rate":         strconv.Itoa(t.BallsForRate),
		"innings.run_rate":               ratioStr(s, t.RunRate),
		"innings.runs_per_wicket":        ratioStr(s, t.RunsPerWicket),
		"innings.duration_from_times":    ptrStr(t.DurationFromTimes),
	}
}

func vectorDir(id SetID) string {
	dir := filepath.Join("testdata", string(id))
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	return filepath.Join("testdata", "be_v1") // sets that override nothing share be_v1 vectors
}

// TestFormulaGoldenVectors runs every vector of every registered set and
// checks each catalogue ID has at least three vectors (D4.T1.S2).
func TestFormulaGoldenVectors(t *testing.T) {
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, string(id))
	}
	sort.Strings(ids)
	for _, id := range ids {
		s := registry[SetID(id)]
		t.Run(id, func(t *testing.T) {
			dir := vectorDir(s.ID)
			counts := map[string]int{}

			var iv []inningsVector
			mustLoad(t, filepath.Join(dir, "innings.json"), &iv)
			for _, v := range iv {
				got := inningsOutputs(s, v.Input)
				for k, want := range v.Expect {
					counts[k]++
					if got[k] != want {
						t.Errorf("%s / %s: got %s want %s", v.Name, k, got[k], want)
					}
				}
			}

			var pv playersVectors
			mustLoad(t, filepath.Join(dir, "players.json"), &pv)
			for _, v := range pv.Batting {
				st := s.Batting(v.Input)
				got := map[string]string{
					"batting.innings": strconv.Itoa(st.Innings), "batting.not_outs": strconv.Itoa(st.NotOuts),
					"batting.average": ratioStr(s, st.Average), "batting.strike_rate": ratioStr(s, st.StrikeRate),
				}
				for k, want := range v.Expect {
					counts[k]++
					if got[k] != want {
						t.Errorf("batting %s / %s: got %s want %s", v.Name, k, got[k], want)
					}
				}
			}
			for _, v := range pv.Bowling {
				st := s.Bowling(v.Input)
				got := map[string]string{
					"bowling.average": ratioStr(s, st.Average), "bowling.economy": ratioStr(s, st.Economy),
					"bowling.strike_rate": ratioStr(s, st.StrikeRate),
				}
				for k, want := range v.Expect {
					counts[k]++
					if got[k] != want {
						t.Errorf("bowling %s / %s: got %s want %s", v.Name, k, got[k], want)
					}
				}
			}
			for _, v := range pv.Milestones {
				counts["batting.fifties"]++
				counts["batting.hundreds"]++
				if s.IsFifty(s, v.Runs) != v.Fifty || s.IsHundred(s, v.Runs) != v.Hundred {
					t.Errorf("milestone %d: fifty=%v hundred=%v", v.Runs, s.IsFifty(s, v.Runs), s.IsHundred(s, v.Runs))
				}
			}
			for _, v := range pv.HighScore {
				counts["batting.high_score"]++
				if got := s.HighScore(s, v.Runs, v.NotOut); got != v.Expect {
					t.Errorf("high score %d: got %s", v.Runs, got)
				}
			}
			for _, v := range pv.Best {
				counts["bowling.best"]++
				if got := s.BetterBowling(s, v.A, v.B); got != v.ABetter {
					t.Errorf("best %+v vs %+v: got %v", v.A, v.B, got)
				}
			}
			for _, v := range pv.MatchCounts {
				counts["stats.match_counts"]++
				if got := s.MatchCounts(s, v.Status); got != v.Expect {
					t.Errorf("match counts %s: got %v", v.Status, got)
				}
			}

			var tv teamVectors
			mustLoad(t, filepath.Join(dir, "teams.json"), &tv)
			for _, v := range tv.AllOut {
				counts["team.all_out"]++
				if got := s.TeamAllOut(s, v.Input); got != v.Expect {
					t.Errorf("all out %s: got %v", v.Name, got)
				}
			}
			for _, v := range tv.BallsForNRR {
				counts["team.balls_for_nrr"]++
				if got := s.TeamBallsForNRR(s, v.Input); got != v.Expect {
					t.Errorf("balls for NRR %s: got %d want %d", v.Name, got, v.Expect)
				}
			}
			for _, v := range tv.Teams {
				st := s.Team(v.Input)
				got := map[string]string{
					"team.run_rate": ratioStr(s, st.RunRate), "team.net_run_rate": ratioStr(s, st.NetRunRate),
					"team.run_quotient": ratioStr(s, st.RunQuotient), "team.over_rate": ratioStr(s, st.OverRate),
				}
				for k, want := range v.Expect {
					counts[k]++
					if got[k] != want {
						t.Errorf("team %s / %s: got %s want %s", v.Name, k, got[k], want)
					}
				}
			}

			for _, e := range Catalogue {
				if counts[e.ID] < 3 {
					t.Errorf("formula %s has %d golden vectors, need at least 3", e.ID, counts[e.ID])
				}
			}
		})
	}
}

func mustLoad(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func TestD4T2S2_SetSwitching(t *testing.T) {
	if Active().ID != "be_v1" {
		t.Fatalf("default active = %s", Active().ID)
	}
	restore, err := UseForTest("owner_v1")
	if err != nil {
		t.Fatal(err)
	}
	if Active().ID != "owner_v1" || !NeedsRecalc("be_v1") || NeedsRecalc("owner_v1") {
		t.Fatal("switch to owner_v1 failed")
	}
	restore()
	if Active().ID != "be_v1" || NeedsRecalc("be_v1") {
		t.Fatal("restore failed")
	}
	if _, err := UseForTest("nope"); err == nil {
		t.Fatal("unknown set accepted")
	}
}

func TestD4T2S2_OverrideFlowsThroughDependents(t *testing.T) {
	s := derive(BEv1, "test_override", Provisional)
	s.ExtrasTotal = func(_ *Set, in InningsInput) int { return in.Byes } // owner-style override
	in := InningsInput{Byes: 2, LegByes: 3, Batting: []BattingRow{{Batted: true, Runs: 10}}}
	if got := s.GrandTotal(s, in); got != 12 {
		t.Fatalf("grand total with override = %d, want 12", got)
	}
	if got := BEv1.GrandTotal(BEv1, in); got != 15 {
		t.Fatalf("base set changed: %d", got)
	}
}
