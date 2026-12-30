package bindings

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/upca/cricketsummary/internal/app"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/export"
	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/pdf"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/reports"
)

// ── ReportService ───────────────────────────────────────────────────────

// ReportService computes BI reports locally (they cover only what this
// device holds; only completed and finalized matches count for statistics).
type ReportService struct{ base }

func (s *ReportService) r() (reports.Reports, error) {
	u, err := s.user()
	if err != nil {
		return reports.Reports{}, err
	}
	return reports.Reports{DB: u.DB}, nil
}

// Overview returns the dashboard headline numbers.
// Example: ReportService.Overview({zone_id: "…"}) → {matches: 12, matches_by_status: {…}, runs_scored: 2140}
func (s *ReportService) Overview(ctx context.Context, f reports.Filters) (reports.Overview, error) {
	r, err := s.r()
	if err != nil {
		return reports.Overview{}, err
	}
	o, err := r.Overview(ctx, f)
	return o, fail(err)
}

// MatchesByMonth groups matches per month by status.
// Example: ReportService.MatchesByMonth({}) → [{month: "2026-12", total: 4, by_status: {completed: 3}}]
func (s *ReportService) MatchesByMonth(ctx context.Context, f reports.Filters) ([]reports.MonthCount, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.MatchesByMonth(ctx, f)
	return v, fail(err)
}

// MatchesByTournament groups matches per tournament.
// Example: ReportService.MatchesByTournament({}) → [{label: "UP T20", matches: 8, completed: 6}]
func (s *ReportService) MatchesByTournament(ctx context.Context, f reports.Filters) ([]reports.Grouping, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.MatchesByTournament(ctx, f)
	return v, fail(err)
}

// MatchesByZoneCategory groups matches per zone and competition category.
// Example: ReportService.MatchesByZoneCategory({}) → [{label: "Kanpur Zone", secondary: "Zone", matches: 5}]
func (s *ReportService) MatchesByZoneCategory(ctx context.Context, f reports.Filters) ([]reports.Grouping, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.MatchesByZoneCategory(ctx, f)
	return v, fail(err)
}

// BattingLeaderboard ranks batters (sort: runs, average, strike_rate,
// innings, hundreds, fifties, sixes, high_score). limit 0 = all.
// Example: ReportService.BattingLeaderboard({}, "runs", 1, 10) → [{player: "…", runs: 412, average: {display: "51.50"}}]
func (s *ReportService) BattingLeaderboard(ctx context.Context, f reports.Filters, sort string, minInnings, limit int) ([]reports.BattingRow, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.Batting(ctx, f, sort, minInnings, limit)
	return v, fail(err)
}

// BowlingLeaderboard ranks bowlers (sort: wickets, average, economy,
// strike_rate, runs, maidens, overs). minBalls filters by legal balls.
// Example: ReportService.BowlingLeaderboard({}, "wickets", 0, 10) → [{player: "…", wickets: 9, best: "4/21"}]
func (s *ReportService) BowlingLeaderboard(ctx context.Context, f reports.Filters, sort string, minBalls, limit int) ([]reports.BowlingRow, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.Bowling(ctx, f, sort, minBalls, limit)
	return v, fail(err)
}

// FieldingLeaderboard ranks fielders by dismissals, catches, stumpings or
// run_outs (kinds come from dismissal flags). limit 0 = all.
// Example: ReportService.FieldingLeaderboard({}, "dismissals", 10) → [{player: "…", dismissals: 8, catches: 0, stumpings: 7, run_outs: 1}]
func (s *ReportService) FieldingLeaderboard(ctx context.Context, f reports.Filters, sort string, limit int) ([]reports.FieldingRow, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.Fielding(ctx, f, sort, limit)
	return v, fail(err)
}

// TeamStandings ranks teams over counting matches: played, won, lost, no
// decision, runs and overs for and against, run rate, net run rate, run
// quotient and over rate (sort: won, net_run_rate, run_quotient, run_rate,
// over_rate, played).
// Example: ReportService.TeamStandings({}, "won") → [{team: "…", won: 2, net_run_rate: {display: "0.58"}}]
func (s *ReportService) TeamStandings(ctx context.Context, f reports.Filters, sort string) ([]reports.StandingRow, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.Standings(ctx, f, sort)
	return v, fail(err)
}

// PlayersBy counts players by district, zone, batting_style, bowling_type
// or player_type, optionally within one team's roster.
// Example: ReportService.PlayersBy("district", "") → [{label: "Kanpur Nagar", count: 40}]
func (s *ReportService) PlayersBy(ctx context.Context, dimension, teamID string) ([]reports.Count, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.PlayersBy(ctx, dimension, teamID)
	return v, fail(err)
}

// Results lists match results, newest first.
// Example: ReportService.Results({}, 10) → [{team_a, team_b, winner: "…", margin: "4 wickets"}]
func (s *ReportService) Results(ctx context.Context, f reports.Filters, limit int) ([]reports.Result, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.Results(ctx, f, limit)
	return v, fail(err)
}

// DataQuality lists recent matches with warnings, unsynced changes or gaps.
// Example: ReportService.DataQuality({}, 50) → [{title: "A vs B", warnings: 2, warning_codes: ["WIDES_MISMATCH"]}]
func (s *ReportService) DataQuality(ctx context.Context, f reports.Filters, limit int) ([]reports.QualityIssue, error) {
	r, err := s.r()
	if err != nil {
		return nil, err
	}
	v, err := r.DataQuality(ctx, f, limit)
	return v, fail(err)
}

// ── ExportService ───────────────────────────────────────────────────────

// ExportService writes PDF and Excel files chosen through the native save dialog.
type ExportService struct{ base }

// saveDialog asks for a destination; tests replace it. "" means cancelled.
var saveDialog = func(suggested, filterName, pattern string) (string, error) {
	a := application.Get()
	if a == nil {
		return "", errors.New("no application")
	}
	return a.Dialog.SaveFile().SetFilename(suggested).AddFilter(filterName, pattern).CanCreateDirectories(true).PromptForSingleSelection()
}

// folderDialog asks for a folder; tests replace it.
var folderDialog = func(title string) (string, error) {
	a := application.Get()
	if a == nil {
		return "", errors.New("no application")
	}
	return a.Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).SetTitle(title).PromptForSingleSelection()
}

// ExportResult says where a file was written, or that the user cancelled.
type ExportResult struct {
	Path      string `json:"path"`
	Cancelled bool   `json:"cancelled"`
	Rows      int    `json:"rows"`
}

// writeChosen asks for a path and writes data via a temp file + rename, so
// a failed write never leaves a half file under the chosen name.
func writeChosen(suggested, filterName, pattern string, data []byte) (ExportResult, error) {
	path, err := saveDialog(suggested, filterName, pattern)
	if err != nil {
		return ExportResult{}, apperr.WithMessage(apperr.Internal, "The save dialog could not be opened.")
	}
	if path == "" {
		return ExportResult{Cancelled: true}, nil
	}
	if filepath.Ext(path) == "" {
		path += pattern[1:]
	}
	if err := platform.WriteFileAtomic(path, data); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return ExportResult{}, apperr.WithMessage(apperr.Internal, "That folder cannot be written to, or the file is open in another program. Choose another name or close the file.")
		}
		return ExportResult{}, apperr.WithMessage(apperr.Internal, "The file could not be saved. Check the disk and try again.")
	}
	return ExportResult{Path: path}, nil
}

func pdfMeta(s base, u *app.UserSession) pdf.Meta {
	set := formulas.Active()
	fs := string(set.ID)
	if set.Status == formulas.Provisional {
		fs += " (provisional)"
	}
	m := pdf.Meta{Generated: time.Now(), AppVersion: app.Version, FormulaSet: fs, Theme: s.k.Settings.Get().Theme}
	var last *string
	_ = u.DB.Reader().QueryRow("SELECT last_success_at FROM sync_state WHERE id = 1").Scan(&last)
	if last != nil {
		m.LastSync = *last
	}
	return m
}

// Export builds a dataset with every filtered row and saves it as "pdf" or
// "xlsx". Datasets: matches, players, teams, masters (params.kind), batting,
// bowling, fielding, standings, results, matches_by_tournament,
// matches_by_zone_category, players_by (params.dimension), data_quality.
// Example: ExportService.Export({dataset: "batting", params: {sort: "runs"}}, "xlsx") → {path: "C:\\…\\UPCA_Batting_leaderboard.xlsx"}
func (s *ExportService) Export(ctx context.Context, req export.Request, format string) (ExportResult, error) {
	u, err := s.user()
	if err != nil {
		return ExportResult{}, err
	}
	t, err := export.Build(ctx, export.Source{Q: u.Q, R: reports.Reports{DB: u.DB}}, req, time.Now())
	if err != nil {
		return ExportResult{}, fail(err)
	}
	name := export.FileName("UPCA", t.Title, time.Now().Format("2006-01-02"))
	var res ExportResult
	switch format {
	case "xlsx":
		b, err := export.XLSX(t)
		if err != nil {
			return ExportResult{}, fail(err)
		}
		res, err = writeChosen(name+".xlsx", "Excel workbook", "*.xlsx", b)
		if err != nil {
			return res, err
		}
	case "pdf":
		b, err := export.PDF(t, pdfMeta(s.base, u), true)
		if err != nil {
			return ExportResult{}, fail(err)
		}
		res, err = writeChosen(name+".pdf", "PDF document", "*.pdf", b)
		if err != nil {
			return res, err
		}
	default:
		return ExportResult{}, apperr.WithMessage(apperr.ValidationFailed, "Choose PDF or Excel.")
	}
	res.Rows = len(t.Rows)
	return res, nil
}

// SuggestedFileName returns the scorecard PDF name for a match.
// Example: ExportService.SuggestedFileName("<match>") → "UPCA_Match_Kanpur_vs_Lucknow_2026-12-06.pdf"
func (s *ExportService) SuggestedFileName(ctx context.Context, matchID string) (string, error) {
	u, err := s.user()
	if err != nil {
		return "", err
	}
	sc, err := u.Q.Scorecard(ctx, matchID)
	if err != nil {
		return "", fail(err)
	}
	return pdf.FileName(sc), nil
}

// ExportMatchPDF renders the match as the UPCA scoresheet, laid out like the
// on-screen form and in its theme colours, offline, and saves it.
// Example: ExportService.ExportMatchPDF("<match>") → {path: "C:\\…\\UPCA_Match_….pdf"} or {cancelled: true}
func (s *ExportService) ExportMatchPDF(ctx context.Context, matchID string) (ExportResult, error) {
	u, err := s.user()
	if err != nil {
		return ExportResult{}, err
	}
	sc, err := u.Q.Scorecard(ctx, matchID)
	if err != nil {
		return ExportResult{}, fail(err)
	}
	b, err := pdf.Scorecard(sc, pdfMeta(s.base, u), true)
	if err != nil {
		return ExportResult{}, fail(err)
	}
	return writeChosen(pdf.FileName(sc), "PDF document", "*.pdf", b)
}

// PickFolder opens the native folder picker ("" when cancelled).
// Example: ExportService.PickFolder("Export backup to") → "E:\\Backups"
func (s *ExportService) PickFolder(_ context.Context, title string) (string, error) {
	p, err := folderDialog(title)
	if err != nil {
		return "", apperr.WithMessage(apperr.Internal, "The folder picker could not be opened.")
	}
	return p, nil
}

// OpenFile opens an exported file with its default program.
// Example: ExportService.OpenFile("C:\\…\\file.pdf") → null
func (s *ExportService) OpenFile(_ context.Context, path string) error {
	if _, err := os.Stat(path); err != nil {
		return apperr.New(apperr.NotFound)
	}
	ext := filepath.Ext(path)
	if ext != ".pdf" && ext != ".xlsx" {
		return apperr.WithMessage(apperr.Forbidden, "Only exported PDF and Excel files can be opened.")
	}
	if a := application.Get(); a != nil {
		return fail(a.Browser.OpenFile(path))
	}
	return nil
}

// ── UI preferences and server status ───────────────────────────────────

// UIPrefs are remembered UI choices (global, before sign-in too).
type UIPrefs struct {
	Theme string `json:"theme"` // pavilion | stadium | redball | floodlights (legacy: light | dark | system)
}

// UIPrefs returns the remembered UI choices.
// Example: SettingsService.UIPrefs() → {theme: "pavilion"}
func (s *SettingsService) UIPrefs(_ context.Context) (UIPrefs, error) {
	t := s.k.Settings.Get().Theme
	if t == "" {
		t = "pavilion"
	}
	return UIPrefs{Theme: t}, nil
}

// SetUIPrefs saves UI choices.
// Example: SettingsService.SetUIPrefs({theme: "floodlights"}) → null
func (s *SettingsService) SetUIPrefs(_ context.Context, p UIPrefs) error {
	switch p.Theme {
	case "pavilion", "stadium", "redball", "floodlights", "light", "dark", "system":
	default:
		return apperr.WithMessage(apperr.ValidationFailed, "Theme must be pavilion, stadium, redball or floodlights.")
	}
	return fail(s.k.Settings.Update(func(g *platform.GlobalSettings) { g.Theme = p.Theme }))
}
