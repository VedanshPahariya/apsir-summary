package export_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/devseed"
	"github.com/upca/cricketsummary/internal/devseed/sample"
	"github.com/upca/cricketsummary/internal/export"
	"github.com/upca/cricketsummary/internal/pdf"
	"github.com/upca/cricketsummary/internal/query"
	"github.com/upca/cricketsummary/internal/reports"
	"github.com/upca/cricketsummary/internal/store"
)

type fx struct {
	ctx context.Context
	src export.Source
	r   sample.Result
}

func setup(t *testing.T) fx {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "upca.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(ctx, store.MigrateOptions{AppVersion: "t"}); err != nil {
		t.Fatal(err)
	}
	uid := "0193b5e8-7c1a-7f00-8000-0000000000aa"
	if err := devseed.Seed(ctx, db, devseed.Options{UserID: uid, UserName: "T"}); err != nil {
		t.Fatal(err)
	}
	env := core.NewEnv(db, func() (core.Session, error) { return core.Session{UserID: uid, Roles: []string{"user"}}, nil })
	r, err := sample.Enter(ctx, env, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return fx{ctx: ctx, src: export.Source{Q: query.Queries{DB: db}, R: reports.Reports{DB: db}}, r: r}
}

func TestD13T1S2_ReportsOnTheSampleMatch(t *testing.T) {
	f := setup(t)
	bat, err := f.src.R.Batting(f.ctx, reports.Filters{}, "runs", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	top := bat[0]
	if top.Player != "Kanpur Player 01" || top.Runs != 54 || top.Innings != 1 || top.Average.Display != "54.00" ||
		top.StrikeRate.Display != "142.11" || top.Fifties != 1 || top.HighScore != "54" {
		t.Fatalf("top batter %+v", top)
	}
	var notOut reports.BattingRow
	for _, b := range bat {
		if b.Player == "Kanpur Player 04" {
			notOut = b
		}
	}
	if notOut.HighScore != "40*" || !notOut.Average.Null || notOut.NotOuts != 1 {
		t.Fatalf("not-out batter %+v", notOut)
	}
	// Did-not-bat rows are not innings.
	for _, b := range bat {
		if b.Player == "Kanpur Player 11" && b.Innings != 0 {
			t.Fatalf("did-not-bat counted as an innings: %+v", b)
		}
	}
	if only, _ := f.src.R.Batting(f.ctx, reports.Filters{}, "runs", 1, 0); len(only) != 13 {
		t.Fatalf("min_innings 1 kept %d batters, want 13 (5 + 8 who batted)", len(only))
	}

	bowl, err := f.src.R.Bowling(f.ctx, reports.Filters{}, "economy", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if bowl[0].Player != "Lucknow Player 10" || bowl[0].Economy.Display != "6.25" || bowl[0].Average.Display != "—" {
		t.Fatalf("best economy %+v", bowl[0])
	}
	for _, b := range bowl {
		if b.Player == "Lucknow Player 07" && (b.Best != "1/32" || b.Average.Display != "32.00" || b.StrikeRate.Display != "24.00" || b.Overs.Overs != "4") {
			t.Fatalf("bowler figures %+v", b)
		}
	}
	o, err := f.src.R.Overview(f.ctx, reports.Filters{})
	if err != nil {
		t.Fatal(err)
	}
	if o.Matches != 1 || o.MatchesByStatus["completed"] != 1 || o.Innings != 2 || o.RunsScored != 292 || o.WicketsTaken != 9 || o.Players != 22 {
		t.Fatalf("overview %+v", o)
	}
	res, _ := f.src.R.Results(f.ctx, reports.Filters{}, 0)
	if len(res) != 1 || *res[0].Winner == "" || *res[0].Margin != "4 wickets" {
		t.Fatalf("results %+v", res)
	}
	by, _ := f.src.R.PlayersBy(f.ctx, "district", "")
	if len(by) != 2 || by[0].Count != 11 || by[1].Count != 11 {
		t.Fatalf("players by district %+v", by)
	}
	months, _ := f.src.R.MatchesByMonth(f.ctx, reports.Filters{})
	if len(months) != 1 || months[0].Month != "2026-12" || months[0].Total != 1 {
		t.Fatalf("by month %+v", months)
	}
	dq, _ := f.src.R.DataQuality(f.ctx, reports.Filters{}, 0)
	if len(dq) != 1 || dq[0].Warnings != 0 || dq[0].PendingChanges == 0 {
		t.Fatalf("data quality %+v", dq)
	}
	// Filters apply: another team has no matches.
	o2, _ := f.src.R.Overview(f.ctx, reports.Filters{DateFrom: "2027-01-01"})
	if o2.Matches != 0 || o2.RunsScored != 0 {
		t.Fatalf("date filter ignored %+v", o2)
	}
}

func TestExportXLSXRoundTripAndEveryDataset(t *testing.T) {
	f := setup(t)
	for id := range export.Datasets {
		p := map[string]string{"kind": "ground", "dimension": "zone"}
		tb, err := export.Build(f.ctx, f.src, export.Request{Dataset: id, Params: p}, time.Now())
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if tb.Title == "" || len(tb.Columns) == 0 {
			t.Fatalf("%s: empty table definition", id)
		}
		for _, r := range tb.Rows {
			if len(r) != len(tb.Columns) {
				t.Fatalf("%s: row has %d cells for %d columns", id, len(r), len(tb.Columns))
			}
		}
	}
	tb, err := export.Build(f.ctx, f.src, export.Request{Dataset: "batting", Params: map[string]string{"sort": "runs", "team_id": f.r.TeamAID}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tb.Subtitle, "Team: Kanpur") || !strings.Contains(tb.Footnote, "provisional") {
		t.Fatalf("subtitle %q footnote %q", tb.Subtitle, tb.Footnote)
	}
	b, err := export.XLSX(tb)
	if err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := x.GetCellValue("Data", "B5"); v != "Kanpur Player 01" {
		t.Fatalf("B5 = %q", v)
	}
	if typ, _ := x.GetCellType("Data", "G5"); typ != excelize.CellTypeNumber && typ != excelize.CellTypeUnset {
		t.Fatalf("runs not numeric: %v", typ)
	}
	if v, _ := x.GetCellValue("Data", "G5"); v != "54" {
		t.Fatalf("G5 = %q", v)
	}
	// Zero hundreds: shown as "-", still the number 0 for sums.
	id, _ := x.GetCellStyle("Data", "L5")
	if st, err := x.GetStyle(id); err != nil || st.CustomNumFmt == nil || *st.CustomNumFmt != `0;-0;"-"` {
		t.Fatalf("L5 style %+v (%v)", st, err)
	}
	if v, _ := x.GetCellValue("Data", "L5", excelize.Options{RawCellValue: true}); v != "0" {
		t.Fatalf("raw L5 = %q", v)
	}
}

func pdfText(t *testing.T, b []byte) string {
	t.Helper()
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not installed")
	}
	p := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, "-layout", p, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestD11T2S1_ScorecardPDFContainsTheCard(t *testing.T) {
	f := setup(t)
	sc, err := f.src.Q.Scorecard(f.ctx, f.r.MatchID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := pdf.Scorecard(sc, pdf.Meta{Generated: time.Now(), AppVersion: "test", FormulaSet: "be_v1 (provisional)"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}
	text := pdfText(t, b)
	for _, want := range []string{"UTTAR PRADESH CRICKET ASSOCIATION", "Kanpur", "Lucknow", "1st innings", "2nd innings", "Batting", "Bowlers",
		"Fall of wickets", "OG Bat", "Bowling Extras & Other Dismissals", "Totals", "Grand total", "155", "156", "Run rate", "7.75",
		"Batter milestones", "Team milestones", "Man of the match", "Umpire 1", "Scorer", "be_v1 (provisional)", "Page 1 of 2",
		"COMPLETED", "Contains changes not yet synced", "19.2 overs", "6 wkts", "OG Bat", "Match summary sheet", "Closed: target reached"} {
		if !strings.Contains(strings.ToUpper(text), strings.ToUpper(want)) {
			t.Errorf("scorecard PDF lacks %q", want)
		}
	}
	if pdf.FileName(sc) != "UPCA_Match_"+strings.ReplaceAll(sc.Match.TeamA.Name, " ", "_")+"_vs_"+strings.ReplaceAll(sc.Match.TeamB.Name, " ", "_")+"_2026-12-06.pdf" {
		t.Fatalf("file name %s", pdf.FileName(sc))
	}
}

func TestD11T1S2_LongTableRepeatsHeaderAcrossPages(t *testing.T) {
	tb := export.Table{Title: "Long table", Generated: time.Now(), Columns: []export.Column{{Label: "Name", Weight: 3}, {Label: "Runs", Numeric: true}}}
	for i := 0; i < 160; i++ {
		tb.Rows = append(tb.Rows, []string{strings.Repeat("Player with a deliberately very long name ", 5) + strings.Repeat("x", i%20), "10"})
	}
	b, err := export.PDF(tb, export.PDFMeta{AppVersion: "t", FormulaSet: "be_v1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	text := pdfText(t, b)
	pages := strings.Count(text, "\f")
	if pages < 3 {
		t.Fatalf("expected at least 3 pages, got %d", pages)
	}
	if n := strings.Count(text, "Runs"); n < pages {
		t.Fatalf("header printed %d times over %d pages", n, pages)
	}
	if !strings.Contains(text, "…") && !strings.Contains(text, "...") {
		t.Fatal("long names were not shortened")
	}
}

func TestFileName(t *testing.T) {
	if got := export.FileName("UPCA", "Batting: leaders / 2026"); got != "UPCA_Batting_leaders_2026" {
		t.Fatalf("%q", got)
	}
	if got := export.FileName("../../etc"); got != "etc" {
		t.Fatalf("%q", got)
	}
}
