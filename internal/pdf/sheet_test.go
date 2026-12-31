package pdf

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/overs"
	"github.com/upca/cricketsummary/internal/query"
)

func ip(n int) *int              { return &n }
func sp(s string) *string        { return &s }
func rp(n string) *query.Ref     { return &query.Ref{ID: n, Name: n} }
func cv(n int) formulas.Computed { return formulas.Computed{Display: fmt.Sprint(n)} }
func ov(b int) overs.Value       { return overs.FromBalls(b) }
func pages(b []byte) int         { return len(regexp.MustCompile(`/Type /Page\b[^s]`).FindAll(b, -1)) }

func testInnings(n int, bat, bowl query.Ref, batters, bowlers, wickets int) query.InningsView {
	iv := query.InningsView{ID: fmt.Sprint("i", n), InningsNumber: n, BattingTeam: bat, BowlingTeam: bowl, StartedAt: sp("10:00"), FinishedAt: sp("13:05"),
		Captain: rp("Captain Name"), Wicketkeeper: rp("Keeper Name"), Status: "closed", Closure: sp("overs_complete"), DurationMinutes: ip(85)}
	iv.Extras = query.Extras{Byes: 2, LegByes: 3, Wides: 5, NoBalls: 1, PenaltyRuns: 5}
	for i := 1; i <= batters; i++ {
		b := query.BattingView{BattingPosition: i, Player: *rp(fmt.Sprintf("Batter %d", i)), HowOut: rp("Caught"), Fielder: rp("Some Fielder"), Bowler: rp("Some Bowler"), Runs: 12, Balls: ip(9), Minutes: ip(14), Fours: 1}
		if i == 1 {
			b.Runs, b.Milestones = 156, []query.MilestoneView{{MilestoneRuns: 50, Minutes: ip(41), Balls: ip(33)}, {MilestoneRuns: 100, Minutes: ip(72), Balls: ip(61)}, {MilestoneRuns: 150, Minutes: ip(99), Balls: ip(88)}}
		}
		if i == 2 {
			b.Fielder, b.FielderName = nil, sp("Ravi")
		}
		iv.Batting = append(iv.Batting, b)
	}
	for i := 1; i <= bowlers; i++ {
		iv.Bowling = append(iv.Bowling, query.BowlingView{BowlingOrder: i, Player: *rp(fmt.Sprintf("Bowler %d", i)), BowlingType: rp("Right-arm medium"), Overs: ov(24), RunsConceded: 30, Wickets: 1})
	}
	for i := 1; i <= wickets; i++ {
		o := ov(i * 9)
		iv.FallOfWickets = append(iv.FallOfWickets, query.FOWView{WicketNumber: i, Score: i * 15, Over: &o, OGBat: ip(i)})
	}
	tot := ov(120)
	iv.Summary = query.InningsSummary{RunsByBat: cv(288), ExtrasTotal: cv(11), GrandTotal: cv(304), ComputedWickets: cv(wickets), OversForRate: tot, RunRate: cv(15), RunsPerWicket: cv(30)}
	iv.BowlingTotals = query.BowlingSummaryRow{Overs: &tot, Runs: cv(304), Wickets: cv(wickets)}
	return iv
}

func testCard() *query.Scorecard {
	a, b := *rp("Kanpur"), *rp("Lucknow")
	return &query.Scorecard{Match: query.MatchView{Tournament: *rp("UP League"), TeamA: a, TeamB: b, OversPerInnings: ip(20), TossWinner: &a, TossDecision: sp("bat"),
		MatchDate: "2026-12-06", MatchTime: sp("10:00"), Ground: rp("Green Park"), Status: "finalized", Winner: &b, WinMargin: ip(4), WinMarginType: sp("wickets"), ResultType: rp("Win")},
		Innings: []query.InningsView{testInnings(1, a, b, 11, 6, 6), testInnings(2, b, a, 11, 6, 6)}}
}

// TestScoresheetPages checks that every match is exactly two pages, however
// many rows, innings or comments it has.
func TestScoresheetPages(t *testing.T) {
	long := strings.Repeat("Rain stopped play twice and the ball was changed. ", 60)
	cases := []struct {
		name  string
		edit  func(*query.Scorecard)
		theme string
	}{
		{"ordinary", func(*query.Scorecard) {}, "pavilion"},
		{"full paper card", func(sc *query.Scorecard) {
			sc.Innings = []query.InningsView{testInnings(1, sc.Match.TeamA, sc.Match.TeamB, 12, 10, 10), testInnings(2, sc.Match.TeamB, sc.Match.TeamA, 12, 10, 10)}
			sc.Innings[0].Comments = sp("Play held up for 6 minutes (wet outfield).")
		}, "stadium"},
		{"no innings yet", func(sc *query.Scorecard) { sc.Innings = nil; sc.Match.Status = "draft" }, "redball"},
		{"only the second innings entered", func(sc *query.Scorecard) { sc.Innings = sc.Innings[1:] }, ""},
		{"twenty a side", func(sc *query.Scorecard) {
			sc.Innings = []query.InningsView{testInnings(1, sc.Match.TeamA, sc.Match.TeamB, 20, 20, 19), testInnings(2, sc.Match.TeamB, sc.Match.TeamA, 20, 20, 19)}
		}, "floodlights"},
		{"four innings", func(sc *query.Scorecard) {
			sc.Innings = append(sc.Innings, testInnings(3, sc.Match.TeamA, sc.Match.TeamB, 11, 5, 10), testInnings(4, sc.Match.TeamB, sc.Match.TeamA, 11, 5, 3))
		}, "dark"},
		{"long comments", func(sc *query.Scorecard) { sc.Innings[0].Comments = &long }, "pavilion"},
		{"long names and other scripts", func(sc *query.Scorecard) {
			sc.Match.Tournament.Name = strings.Repeat("Uttar Pradesh Inter-District Championship ", 4)
			sc.Match.TeamA.Name = "Kanpur Nagar District Cricket Association Under-23 First Eleven"
			sc.Innings[0].Batting[2].Player.Name = "Venkatanarasimharajuvaripeta Subramaniam Chandrasekhar"
			sc.Innings[0].Batting[3].Player.Name = "Иван Petrov"
		}, "pavilion"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sc := testCard()
			c.edit(sc)
			b, err := Scorecard(sc, Meta{Generated: time.Now(), AppVersion: "test", FormulaSet: "be_v1", Theme: c.theme}, true)
			if err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
				t.Fatalf("render: %v", err)
			}
			if n := pages(b); n != 2 {
				t.Errorf("%d pages, want 2", n)
			}
			// UPCA_PDF_DIR=… keeps the files for a look.
			if dir := os.Getenv("UPCA_PDF_DIR"); dir != "" {
				_ = os.WriteFile(filepath.Join(dir, strings.ReplaceAll(c.name, " ", "_")+".pdf"), b, 0o600)
			}
		})
	}
}

// TestScoresheetKeepsEveryWicket: more than ten wickets use a second grid,
// so three-digit scores are never cut.
func TestScoresheetKeepsEveryWicket(t *testing.T) {
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not installed")
	}
	sc := testCard()
	sc.Innings[0] = testInnings(1, sc.Match.TeamA, sc.Match.TeamB, 20, 20, 19)
	b, err := Scorecard(sc, Meta{Generated: time.Now()}, true)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, "-layout", p, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 19; i++ {
		if !strings.Contains(string(out), fmt.Sprintf(" %d", i*15)) {
			t.Errorf("score at wicket %d is missing", i)
		}
	}
	if strings.Contains(string(out), "…") {
		t.Error("a value was cut short")
	}
}

func TestSheetInningsFollowTheToss(t *testing.T) {
	sc := testCard()
	sc.Innings, sc.Match.TossDecision = nil, sp("bowl")
	got := sheetInnings(sc)
	if len(got) != 2 || got[0].BattingTeam.Name != "Lucknow" || got[1].BattingTeam.Name != "Kanpur" {
		t.Fatalf("blank innings: %+v", got)
	}
}

// TestDash: exports show "-" for zero and for no value, never for a figure.
func TestDash(t *testing.T) {
	for in, want := range map[string]string{"0": "-", "0.00": "-", "+0.000": "-", "—": "-", "–": "-", "": "", "10": "10", "0.4": "0.4", "0*": "0*", "0/12": "0/12", "Not out": "Not out"} {
		if got := Dash(in); got != want {
			t.Errorf("Dash(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestScoresheetPrintsDashForZero(t *testing.T) {
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not installed")
	}
	sc := testCard()
	sc.Innings[0].Batting[2].Runs, sc.Innings[0].Batting[2].Balls, sc.Innings[0].Batting[2].Fours = 0, ip(3), 0
	sc.Innings[0].Summary.ComputedWickets = cv(0)
	b, err := Scorecard(sc, Meta{Generated: time.Now()}, true)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, "-layout", p, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`Batter 3 .*Some Bowler\s+-\s+14\s+3\s+-\s+-`).Match(out) {
		t.Errorf("zeros of batter 3 are not dashes:\n%s", out)
	}
	if !strings.Contains(string(out), "304/0") {
		t.Error("the score line must keep its zero")
	}
}

// A batter written on line 10 is printed on line 10: OG Bat refers to it.
func TestCardLines(t *testing.T) {
	for _, tc := range []struct {
		lines []int
		want  map[int]int // line → entry
		n     int
	}{{[]int{10}, map[int]int{10: 0}, 12}, {[]int{1, 10, 15}, map[int]int{1: 0, 10: 1, 15: 2}, 15}, {[]int{3, 40}, map[int]int{1: 0, 2: 1}, 12}, {nil, nil, 12}} {
		got := cardLines(12, len(tc.lines), func(i int) int { return tc.lines[i] })
		if len(got) != tc.n {
			t.Fatalf("%v: %d lines, want %d", tc.lines, len(got), tc.n)
		}
		for i, at := range got {
			want, ok := tc.want[i+1]
			if !ok {
				want = -1
			}
			if at != want {
				t.Fatalf("%v: line %d prints entry %d, want %d", tc.lines, i+1, at, want)
			}
		}
	}
}
