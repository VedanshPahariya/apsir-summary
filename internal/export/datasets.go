package export

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/query"
	"github.com/upca/cricketsummary/internal/reports"
)

// MaxRows caps one export; a larger export asks the user to narrow filters.
const MaxRows = 50000

// Request selects a dataset and its filters. Params carry list filters,
// q, sort, and report options (dimension, min_innings, kind…).
type Request struct {
	Dataset string            `json:"dataset"`
	Params  map[string]string `json:"params"`
}

// Source is what datasets read from.
type Source struct {
	Q query.Queries
	R reports.Reports
}

type builder func(ctx context.Context, s Source, p map[string]string) (Table, error)

// Datasets lists every exportable dataset id with its title.
var Datasets = map[string]string{
	"matches": "Matches", "players": "Players", "teams": "Teams", "masters": "Masters",
	"batting": "Batting leaderboard", "bowling": "Bowling leaderboard", "fielding": "Fielding leaderboard", "standings": "Team standings", "results": "Match results",
	"matches_by_tournament": "Matches by tournament", "matches_by_zone_category": "Matches by zone and category",
	"players_by": "Players breakdown", "data_quality": "Data quality",
}

var builders = map[string]builder{
	"matches": matches, "players": players, "teams": teams, "masters": masters,
	"batting": batting, "bowling": bowling, "fielding": fielding, "standings": standings, "results": results,
	"matches_by_tournament": byTournament, "matches_by_zone_category": byZoneCategory,
	"players_by": playersBy, "data_quality": dataQuality,
}

// Build produces the full table for a request.
func Build(ctx context.Context, s Source, req Request, now time.Time) (Table, error) {
	b, ok := builders[req.Dataset]
	if !ok {
		return Table{}, apperr.WithMessage(apperr.ValidationFailed, "Unknown export %q.", req.Dataset)
	}
	p := req.Params
	if p == nil {
		p = map[string]string{}
	}
	t, err := b(ctx, s, p)
	if err != nil {
		return Table{}, err
	}
	t.Generated = now
	if t.Subtitle == "" {
		t.Subtitle = describe(ctx, s, p)
	}
	set := formulas.Active()
	if set.Status == formulas.Provisional {
		note := "Calculations: formula set " + string(set.ID) + " (provisional)"
		if t.Footnote != "" {
			note = t.Footnote + " " + note
		}
		t.Footnote = note
	}
	return t, nil
}

var filterLabels = map[string]string{
	"tournament_id": "Tournament", "zone_id": "Zone", "competition_category_id": "Category", "team_id": "Team",
	"status": "Status", "date_from": "From", "date_to": "To", "district_id": "District", "player_type_id": "Player type",
	"batting_style_id": "Batting style", "bowling_type_id": "Bowling type", "q": "Search",
}

// describe renders the active filters in words ("Zone: Kanpur Zone · From: 2026-01-01").
func describe(ctx context.Context, s Source, p map[string]string) string {
	keys := make([]string, 0, len(p))
	for k := range p {
		if _, ok := filterLabels[k]; ok && p[k] != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return "All records on this device"
	}
	names := map[string]string{}
	if ref, err := s.Q.AllReference(ctx, true); err == nil {
		for _, l := range [][]query.RefItem{ref.Zones, ref.Districts, ref.CompetitionCategories, ref.PlayerTypes, ref.BattingStyles, ref.BowlingTypes} {
			for _, it := range l {
				names[it.ID] = it.Name
			}
		}
	}
	var parts []string
	for _, k := range keys {
		v := p[k]
		switch k {
		case "tournament_id":
			if m, err := s.Q.Master(ctx, "tournament", v); err == nil {
				v = m.Name
			}
		case "team_id":
			if t, err := s.Q.Team(ctx, v); err == nil {
				v = t.TeamName
			}
		default:
			if n, ok := names[v]; ok {
				v = n
			}
		}
		parts = append(parts, filterLabels[k]+": "+v)
	}
	return strings.Join(parts, " · ")
}

func listQuery(p map[string]string, filterKeys ...string) query.ListQuery {
	f := map[string]string{}
	for _, k := range filterKeys {
		if v := p[k]; v != "" {
			f[k] = v
		}
	}
	return query.ListQuery{Q: p["q"], Filters: f, Sort: p["sort"], Limit: query.MaxLimit}
}

// all pages through a keyset list.
func all[T any](q query.ListQuery, page func(query.ListQuery) (query.Page[T], error)) ([]T, error) {
	var out []T
	for {
		p, err := page(q)
		if err != nil {
			return nil, err
		}
		out = append(out, p.Items...)
		if len(out) > MaxRows {
			return nil, apperr.WithMessage(apperr.ValidationFailed, "More than %d rows. Narrow the filters and export again.", MaxRows)
		}
		if !p.HasMore {
			return out, nil
		}
		q.Cursor = p.NextCursor
	}
}

func refName(r *query.Ref) string {
	if r == nil {
		return "—"
	}
	return r.Name
}

func strOr(p *string) string {
	if p == nil || *p == "" {
		return "—"
	}
	return *p
}

func intOr(p *int) string {
	if p == nil {
		return "—"
	}
	return strconv.Itoa(*p)
}

var statusLabel = map[string]string{"draft": "Draft", "in_progress": "In progress", "completed": "Completed", "finalized": "Finalized"}

func matches(ctx context.Context, s Source, p map[string]string) (Table, error) {
	items, err := all(listQuery(p, "tournament_id", "zone_id", "competition_category_id", "team_id", "status", "date_from", "date_to"),
		func(q query.ListQuery) (query.Page[query.MatchListItem], error) { return s.Q.Matches(ctx, q) })
	if err != nil {
		return Table{}, err
	}
	t := Table{Title: "Matches", Columns: []Column{{Label: "Date", Weight: 1}, {Label: "Tournament", Weight: 2}, {Label: "Team A", Weight: 1.6},
		{Label: "Team B", Weight: 1.6}, {Label: "Status", Weight: 1}, {Label: "Result", Weight: 1}, {Label: "Winner", Weight: 1.5}}}
	for _, m := range items {
		t.Rows = append(t.Rows, []string{m.MatchDate, m.Tournament.Name, m.TeamA.Name, m.TeamB.Name, statusLabel[m.Status], refName(m.Result), refName(m.Winner)})
	}
	return t, nil
}

func players(ctx context.Context, s Source, p map[string]string) (Table, error) {
	items, err := all(listQuery(p, "district_id", "zone_id", "player_type_id", "batting_style_id", "bowling_type_id", "team_id"),
		func(q query.ListQuery) (query.Page[query.PlayerListItem], error) { return s.Q.Players(ctx, q) })
	if err != nil {
		return Table{}, err
	}
	t := Table{Title: "Players", Columns: []Column{{Label: "Name", Weight: 2}, {Label: "District", Weight: 1.4}, {Label: "Zone", Weight: 1.2},
		{Label: "Type", Weight: 1}, {Label: "Batting style", Weight: 1.4}, {Label: "Age", Weight: .6, Numeric: true}}}
	for _, x := range items {
		t.Rows = append(t.Rows, []string{x.DisplayName, refName(x.District), refName(x.Zone), refName(x.PlayerType), refName(x.BattingStyle), intOr(x.Age)})
	}
	return t, nil
}

func teams(ctx context.Context, s Source, p map[string]string) (Table, error) {
	items, err := all(listQuery(p, "zone_id", "district_id"),
		func(q query.ListQuery) (query.Page[query.TeamListItem], error) { return s.Q.Teams(ctx, q) })
	if err != nil {
		return Table{}, err
	}
	t := Table{Title: "Teams", Columns: []Column{{Label: "Team", Weight: 2.2}, {Label: "Short name", Weight: 1}, {Label: "Zone", Weight: 1.4},
		{Label: "District", Weight: 1.4}, {Label: "Players", Weight: .8, Numeric: true}}}
	for _, x := range items {
		t.Rows = append(t.Rows, []string{x.TeamName, strOr(x.ShortName), refName(x.Zone), refName(x.District), strconv.Itoa(x.RosterCount)})
	}
	return t, nil
}

func masters(ctx context.Context, s Source, p map[string]string) (Table, error) {
	kind := p["kind"]
	if _, ok := query.MasterTables[kind]; !ok {
		return Table{}, apperr.WithMessage(apperr.ValidationFailed, "Unknown master kind.")
	}
	keys := []string{}
	if kind == "tournament" {
		keys = []string{"competition_category_id", "zone_id"}
	}
	items, err := all(listQuery(p, keys...), func(q query.ListQuery) (query.Page[query.MasterListItem], error) { return s.Q.Masters(ctx, kind, q) })
	if err != nil {
		return Table{}, err
	}
	title := map[string]string{"tournament": "Tournaments", "ground": "Grounds", "umpire": "Umpires", "referee": "Referees", "scorer": "Scorers"}[kind]
	if kind == "tournament" {
		t := Table{Title: title, Columns: []Column{{Label: "Name", Weight: 2.4}, {Label: "Season", Weight: .8}, {Label: "Category", Weight: 1.4},
			{Label: "Zone", Weight: 1.3}, {Label: "Start", Weight: 1}, {Label: "End", Weight: 1}}}
		for _, x := range items {
			t.Rows = append(t.Rows, []string{x.Name, strOr(x.Season), refName(x.CompetitionCategory), refName(x.Zone), strOr(x.StartDate), strOr(x.EndDate)})
		}
		return t, nil
	}
	t := Table{Title: title, Columns: []Column{{Label: "Name", Weight: 3}, {Label: "Sync", Weight: 1}}}
	for _, x := range items {
		t.Rows = append(t.Rows, []string{x.Name, x.SyncState})
	}
	return t, nil
}

func filters(p map[string]string) reports.Filters {
	return reports.Filters{TournamentID: p["tournament_id"], ZoneID: p["zone_id"], CategoryID: p["competition_category_id"],
		TeamID: p["team_id"], DateFrom: p["date_from"], DateTo: p["date_to"]}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func batting(ctx context.Context, s Source, p map[string]string) (Table, error) {
	rows, err := s.R.Batting(ctx, filters(p), p["sort"], atoi(p["min_innings"]), 0)
	if err != nil {
		return Table{}, err
	}
	n := func(i int) string { return strconv.Itoa(i) }
	t := Table{Title: "Batting leaderboard", Columns: []Column{{Label: "#", Weight: .4, Numeric: true}, {Label: "Batter", Weight: 2}, {Label: "Team", Weight: 1.5},
		{Label: "M", Weight: .5, Numeric: true}, {Label: "Inns", Weight: .55, Numeric: true}, {Label: "NO", Weight: .5, Numeric: true},
		{Label: "Runs", Weight: .7, Numeric: true}, {Label: "HS", Weight: .6, Figure: true}, {Label: "Avg", Weight: .7, Numeric: true},
		{Label: "SR", Weight: .7, Numeric: true}, {Label: "50s", Weight: .5, Numeric: true}, {Label: "100s", Weight: .55, Numeric: true},
		{Label: "4s", Weight: .5, Numeric: true}, {Label: "6s", Weight: .5, Numeric: true}}}
	for i, r := range rows {
		t.Rows = append(t.Rows, []string{n(i + 1), r.Player, r.Team, n(r.Matches), n(r.Innings), n(r.NotOuts), n(r.Runs), r.HighScore,
			r.Average.Display, r.StrikeRate.Display, n(r.Fifties), n(r.Hundreds), n(r.Fours), n(r.Sixes)})
	}
	return t, nil
}

func bowling(ctx context.Context, s Source, p map[string]string) (Table, error) {
	rows, err := s.R.Bowling(ctx, filters(p), p["sort"], atoi(p["min_balls"]), 0)
	if err != nil {
		return Table{}, err
	}
	n := func(i int) string { return strconv.Itoa(i) }
	t := Table{Title: "Bowling leaderboard", Columns: []Column{{Label: "#", Weight: .4, Numeric: true}, {Label: "Bowler", Weight: 2}, {Label: "Team", Weight: 1.5},
		{Label: "M", Weight: .5, Numeric: true}, {Label: "Overs", Weight: .7, Figure: true}, {Label: "Mdns", Weight: .6, Numeric: true},
		{Label: "Runs", Weight: .7, Numeric: true}, {Label: "Wkts", Weight: .6, Numeric: true}, {Label: "Best", Weight: .7, Figure: true},
		{Label: "Avg", Weight: .7, Numeric: true}, {Label: "Econ", Weight: .7, Numeric: true}, {Label: "SR", Weight: .7, Numeric: true}}}
	for i, r := range rows {
		t.Rows = append(t.Rows, []string{n(i + 1), r.Player, r.Team, n(r.Matches), r.Overs.Overs, n(r.Maidens), n(r.Runs), n(r.Wickets), r.Best,
			r.Average.Display, r.Economy.Display, r.StrikeRate.Display})
	}
	return t, nil
}

func fielding(ctx context.Context, s Source, p map[string]string) (Table, error) {
	rows, err := s.R.Fielding(ctx, filters(p), p["sort"], 0)
	if err != nil {
		return Table{}, err
	}
	n := func(i int) string { return strconv.Itoa(i) }
	t := Table{Title: "Fielding leaderboard", Columns: []Column{{Label: "#", Weight: .4, Numeric: true}, {Label: "Fielder", Weight: 2}, {Label: "Team", Weight: 1.5},
		{Label: "M", Weight: .5, Numeric: true}, {Label: "Dismissals", Weight: .9, Numeric: true}, {Label: "Catches", Weight: .8, Numeric: true},
		{Label: "Stumpings", Weight: .9, Numeric: true}, {Label: "Run outs", Weight: .8, Numeric: true}}}
	for i, r := range rows {
		t.Rows = append(t.Rows, []string{n(i + 1), r.Player, r.Team, n(r.Matches), n(r.Dismissals), n(r.Catches), n(r.Stumpings), n(r.RunOuts)})
	}
	t.Footnote = "Substitutes entered by name are not ranked."
	return t, nil
}

func standings(ctx context.Context, s Source, p map[string]string) (Table, error) {
	rows, err := s.R.Standings(ctx, filters(p), p["sort"])
	if err != nil {
		return Table{}, err
	}
	n := func(i int) string { return strconv.Itoa(i) }
	t := Table{Title: "Team standings", Columns: []Column{{Label: "#", Weight: .4, Numeric: true}, {Label: "Team", Weight: 2},
		{Label: "P", Weight: .45, Numeric: true}, {Label: "W", Weight: .45, Numeric: true}, {Label: "L", Weight: .45, Numeric: true},
		{Label: "ND", Weight: .5, Numeric: true}, {Label: "For", Weight: 1, Figure: true}, {Label: "Against", Weight: 1, Figure: true},
		{Label: "RR", Weight: .65, Numeric: true}, {Label: "NRR", Weight: .7, Numeric: true}, {Label: "RQ", Weight: .65, Numeric: true},
		{Label: "Over rate", Weight: .8, Numeric: true}}}
	for i, r := range rows {
		t.Rows = append(t.Rows, []string{n(i + 1), r.Team, n(r.Played), n(r.Won), n(r.Lost), n(r.NoDecision),
			n(r.RunsFor) + "/" + n(r.WicketsLost) + " (" + r.OversFor.Overs + ")", n(r.RunsAgainst) + "/" + n(r.WicketsTaken) + " (" + r.OversAgainst.Overs + ")",
			r.RunRate.Display, r.NetRunRate.Display, r.RunQuotient.Display, r.OverRate.Display})
	}
	t.Footnote = "ND = tied, no result or abandoned. Net run rate counts a side that was all out as facing its full overs."
	return t, nil
}

func results(ctx context.Context, s Source, p map[string]string) (Table, error) {
	rows, err := s.R.Results(ctx, filters(p), 0)
	if err != nil {
		return Table{}, err
	}
	t := Table{Title: "Match results", Columns: []Column{{Label: "Date", Weight: 1}, {Label: "Tournament", Weight: 1.8}, {Label: "Match", Weight: 2.6},
		{Label: "Result", Weight: 1}, {Label: "Winner", Weight: 1.5}, {Label: "Margin", Weight: 1}, {Label: "Player of the match", Weight: 1.6}}}
	for _, r := range rows {
		t.Rows = append(t.Rows, []string{r.MatchDate, r.Tournament, r.TeamA + " vs " + r.TeamB, r.ResultType, strOr(r.Winner), strOr(r.Margin), strOr(r.PlayerOfMatch)})
	}
	return t, nil
}

func groupingTable(title, first string, gs []reports.Grouping) Table {
	t := Table{Title: title, Columns: []Column{{Label: first, Weight: 2.2}, {Label: "Category", Weight: 1.4}, {Label: "Matches", Weight: .8, Numeric: true},
		{Label: "Completed", Weight: .9, Numeric: true}, {Label: "First match", Weight: 1}, {Label: "Last match", Weight: 1}}}
	for _, g := range gs {
		t.Rows = append(t.Rows, []string{g.Label, g.Secondary, strconv.Itoa(g.Matches), strconv.Itoa(g.Completed), g.FirstDate, g.LastDate})
	}
	return t
}

func byTournament(ctx context.Context, s Source, p map[string]string) (Table, error) {
	g, err := s.R.MatchesByTournament(ctx, filters(p))
	if err != nil {
		return Table{}, err
	}
	return groupingTable("Matches by tournament", "Tournament", g), nil
}

func byZoneCategory(ctx context.Context, s Source, p map[string]string) (Table, error) {
	g, err := s.R.MatchesByZoneCategory(ctx, filters(p))
	if err != nil {
		return Table{}, err
	}
	return groupingTable("Matches by zone and category", "Zone", g), nil
}

func playersBy(ctx context.Context, s Source, p map[string]string) (Table, error) {
	dim := p["dimension"]
	cs, err := s.R.PlayersBy(ctx, dim, p["team_id"])
	if err != nil {
		return Table{}, err
	}
	label := map[string]string{"district": "District", "zone": "Zone", "batting_style": "Batting style", "bowling_type": "Bowling type", "player_type": "Player type"}[dim]
	t := Table{Title: "Players by " + strings.ToLower(label), Columns: []Column{{Label: label, Weight: 3}, {Label: "Players", Weight: 1, Numeric: true}}}
	for _, c := range cs {
		t.Rows = append(t.Rows, []string{c.Label, strconv.Itoa(c.Count)})
	}
	return t, nil
}

func dataQuality(ctx context.Context, s Source, p map[string]string) (Table, error) {
	is, err := s.R.DataQuality(ctx, filters(p), atoi(p["limit"]))
	if err != nil {
		return Table{}, err
	}
	t := Table{Title: "Data quality", Columns: []Column{{Label: "Date", Weight: 1}, {Label: "Match", Weight: 2.4}, {Label: "Status", Weight: 1},
		{Label: "Warnings", Weight: .8, Numeric: true}, {Label: "Unsynced", Weight: .8, Numeric: true}, {Label: "Issues", Weight: 3}}}
	for _, i := range is {
		issues := append(append([]string{}, i.Incomplete...), i.WarningCodes...)
		t.Rows = append(t.Rows, []string{i.MatchDate, i.Title, statusLabel[i.Status], strconv.Itoa(i.Warnings), strconv.Itoa(i.PendingChanges), strings.Join(issues, ", ")})
	}
	return t, nil
}
