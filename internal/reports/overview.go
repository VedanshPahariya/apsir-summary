package reports

import (
	"context"
	"database/sql"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/query"
)

// Count is one labelled count (a bar or a table row).
type Count struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Overview is the dashboard headline (all matches, not only counting ones).
type Overview struct {
	Matches         int            `json:"matches"`
	MatchesByStatus map[string]int `json:"matches_by_status"`
	Teams           int            `json:"teams"`
	Players         int            `json:"players"`
	Tournaments     int            `json:"tournaments"`
	Innings         int            `json:"innings"`
	RunsScored      int            `json:"runs_scored"`
	WicketsTaken    int            `json:"wickets_taken"`
	PendingChanges  int            `json:"pending_changes"`
	LastSyncAt      *string        `json:"last_sync_at"`
	FormulaSet      string         `json:"formula_set"`
	Provisional     bool           `json:"provisional"`
}

// Overview counts matches (filtered) and global records.
func (r Reports) Overview(ctx context.Context, f Filters) (Overview, error) {
	s := formulas.Active()
	o := Overview{MatchesByStatus: map[string]int{}, FormulaSet: string(s.ID), Provisional: s.Status == formulas.Provisional}
	for _, st := range allStatuses {
		o.MatchesByStatus[st] = 0
	}
	where, args := matchWhere(f, false, s)
	err := r.rows(ctx, `SELECT m.status, count(*) FROM matches m LEFT JOIN tournaments t ON t.id = m.tournament_id WHERE `+where+` GROUP BY m.status`, args,
		func(rows *sql.Rows) error {
			var st string
			var n int
			if err := rows.Scan(&st, &n); err != nil {
				return err
			}
			o.MatchesByStatus[st] = n
			o.Matches += n
			return nil
		})
	if err != nil {
		return o, fail(err)
	}
	sw, sargs := matchWhere(f, true, s)
	err = r.DB.Read(ctx, func(db *sql.DB) error {
		if err := db.QueryRowContext(ctx, `SELECT
			(SELECT count(*) FROM teams WHERE deleted_at IS NULL AND l_is_stub = 0),
			(SELECT count(*) FROM players WHERE deleted_at IS NULL AND l_is_stub = 0),
			(SELECT count(*) FROM tournaments WHERE deleted_at IS NULL AND l_is_stub = 0),
			(SELECT count(*) FROM outbox WHERE status IN ('pending', 'in_flight', 'deferred')),
			(SELECT last_success_at FROM sync_state WHERE id = 1)`).Scan(&o.Teams, &o.Players, &o.Tournaments, &o.PendingChanges, &o.LastSyncAt); err != nil {
			return err
		}
		// Runs by bat and wickets from dismissals in counting matches.
		return db.QueryRowContext(ctx, `SELECT count(DISTINCT i.id), coalesce(sum(b.runs), 0), coalesce(sum(coalesce(d.counts_as_wicket, 0)), 0)
			FROM innings i JOIN matches m ON m.id = i.match_id LEFT JOIN tournaments t ON t.id = m.tournament_id
			LEFT JOIN batting_entries b ON b.innings_id = i.id AND b.deleted_at IS NULL
			LEFT JOIN dismissal_types d ON d.id = b.dismissal_type_id
			WHERE i.deleted_at IS NULL AND `+sw, sargs...).Scan(&o.Innings, &o.RunsScored, &o.WicketsTaken)
	})
	return o, fail(err)
}

// MonthCount is matches in one month split by status.
type MonthCount struct {
	Month    string         `json:"month"` // YYYY-MM
	Total    int            `json:"total"`
	ByStatus map[string]int `json:"by_status"`
}

// MatchesByMonth groups matches by calendar month.
func (r Reports) MatchesByMonth(ctx context.Context, f Filters) ([]MonthCount, error) {
	where, args := matchWhere(f, false, formulas.Active())
	out := []MonthCount{}
	idx := map[string]int{}
	err := r.rows(ctx, `SELECT substr(m.match_date, 1, 7) AS mon, m.status, count(*) FROM matches m
		LEFT JOIN tournaments t ON t.id = m.tournament_id WHERE `+where+` GROUP BY mon, m.status ORDER BY mon`, args,
		func(rows *sql.Rows) error {
			var mon, st string
			var n int
			if err := rows.Scan(&mon, &st, &n); err != nil {
				return err
			}
			i, ok := idx[mon]
			if !ok {
				out = append(out, MonthCount{Month: mon, ByStatus: map[string]int{}})
				i = len(out) - 1
				idx[mon] = i
			}
			out[i].ByStatus[st] = n
			out[i].Total += n
			return nil
		})
	return out, fail(err)
}

// Grouping is a breakdown row: matches per group, split by status.
type Grouping struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Secondary string `json:"secondary,omitempty"`
	Matches   int    `json:"matches"`
	Completed int    `json:"completed"`
	FirstDate string `json:"first_date"`
	LastDate  string `json:"last_date"`
}

// MatchesByTournament groups matches per tournament (BE /reports/matches/by-tournament).
func (r Reports) MatchesByTournament(ctx context.Context, f Filters) ([]Grouping, error) {
	s := formulas.Active()
	where, args := matchWhere(f, false, s)
	counting := countingStatuses(s)
	return r.grouping(ctx, `SELECT m.tournament_id, coalesce(t.name, '—'), coalesce(cc.name, ''), count(*),
		sum(m.status IN (`+placeholders(len(counting))+`)), min(m.match_date), max(m.match_date)
		FROM matches m LEFT JOIN tournaments t ON t.id = m.tournament_id LEFT JOIN competition_categories cc ON cc.id = t.competition_category_id
		WHERE `+where+` GROUP BY m.tournament_id ORDER BY count(*) DESC, 2`, append(toAny(counting), args...))
}

// MatchesByZoneCategory groups matches per zone × category.
func (r Reports) MatchesByZoneCategory(ctx context.Context, f Filters) ([]Grouping, error) {
	s := formulas.Active()
	where, args := matchWhere(f, false, s)
	counting := countingStatuses(s)
	return r.grouping(ctx, `SELECT coalesce(m.zone_id, '') || '|' || coalesce(t.competition_category_id, ''), coalesce(z.zone_name, 'No zone'),
		coalesce(cc.name, '—'), count(*), sum(m.status IN (`+placeholders(len(counting))+`)), min(m.match_date), max(m.match_date)
		FROM matches m LEFT JOIN tournaments t ON t.id = m.tournament_id LEFT JOIN zones z ON z.id = m.zone_id
		LEFT JOIN competition_categories cc ON cc.id = t.competition_category_id
		WHERE `+where+` GROUP BY 1 ORDER BY count(*) DESC, 2`, append(toAny(counting), args...))
}

func (r Reports) grouping(ctx context.Context, q string, args []any) ([]Grouping, error) {
	out := []Grouping{}
	err := r.rows(ctx, q, args, func(rows *sql.Rows) error {
		var g Grouping
		var key sql.NullString
		if err := rows.Scan(&key, &g.Label, &g.Secondary, &g.Matches, &g.Completed, &g.FirstDate, &g.LastDate); err != nil {
			return err
		}
		g.Key = key.String
		out = append(out, g)
		return nil
	})
	return out, fail(err)
}

func placeholders(n int) string {
	if n == 0 {
		return "NULL"
	}
	s := "?"
	for i := 1; i < n; i++ {
		s += ", ?"
	}
	return s
}

func toAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// PlayerDimensions are the allowed player breakdowns.
var PlayerDimensions = map[string]string{
	"district":      `SELECT x.district_id, coalesce(d.name, 'No district'), count(*) FROM players x LEFT JOIN districts d ON d.id = x.district_id WHERE %s GROUP BY 1 ORDER BY 3 DESC, 2`,
	"zone":          `SELECT x.zone_id, coalesce(z.zone_name, 'No zone'), count(*) FROM players x LEFT JOIN zones z ON z.id = x.zone_id WHERE %s GROUP BY 1 ORDER BY 3 DESC, 2`,
	"batting_style": `SELECT x.batting_style_id, coalesce(b.name, 'Not set'), count(*) FROM players x LEFT JOIN batting_styles b ON b.id = x.batting_style_id WHERE %s GROUP BY 1 ORDER BY 3 DESC, 2`,
	"player_type":   `SELECT x.player_type_id, coalesce(pt.name, 'Not set'), count(*) FROM players x LEFT JOIN player_types pt ON pt.id = x.player_type_id WHERE %s GROUP BY 1 ORDER BY 3 DESC, 2`,
	"bowling_type": `SELECT bt.id, bt.name, count(*) FROM player_bowling_types pb JOIN players x ON x.id = pb.player_id
		JOIN bowling_types bt ON bt.id = pb.bowling_type_id WHERE pb.deleted_at IS NULL AND %s GROUP BY 1 ORDER BY 3 DESC, 2`,
}

// PlayersBy counts players by a dimension (a player with two bowling types
// counts in both). teamID optionally restricts to one roster.
func (r Reports) PlayersBy(ctx context.Context, dimension, teamID string) ([]Count, error) {
	tmpl, ok := PlayerDimensions[dimension]
	if !ok {
		return nil, apperr.WithMessage(apperr.ValidationFailed, "Unknown breakdown %q.", dimension)
	}
	cond := "x.deleted_at IS NULL AND x.l_is_stub = 0"
	var args []any
	if teamID != "" {
		cond += " AND EXISTS (SELECT 1 FROM team_players tp WHERE tp.player_id = x.id AND tp.team_id = ? AND tp.deleted_at IS NULL)"
		args = append(args, teamID)
	}
	out := []Count{}
	err := r.rows(ctx, sprintf(tmpl, cond), args, func(rows *sql.Rows) error {
		var c Count
		var key sql.NullString
		if err := rows.Scan(&key, &c.Label, &c.Count); err != nil {
			return err
		}
		c.Key = key.String
		out = append(out, c)
		return nil
	})
	return out, fail(err)
}

func sprintf(tmpl, cond string) string {
	for i := 0; i+1 < len(tmpl); i++ {
		if tmpl[i] == '%' && tmpl[i+1] == 's' {
			return tmpl[:i] + cond + tmpl[i+2:]
		}
	}
	return tmpl
}

// Result is one completed match result.
type Result struct {
	MatchID       string  `json:"match_id"`
	MatchDate     string  `json:"match_date"`
	Tournament    string  `json:"tournament"`
	TeamA         string  `json:"team_a"`
	TeamB         string  `json:"team_b"`
	Status        string  `json:"status"`
	ResultType    string  `json:"result_type"`
	Winner        *string `json:"winner"`
	Margin        *string `json:"margin"`
	PlayerOfMatch *string `json:"player_of_match"`
	ResultText    *string `json:"result_text"`
}

// Results lists matches with a result, newest first (BE /reports/matches/results).
func (r Reports) Results(ctx context.Context, f Filters, limit int) ([]Result, error) {
	where, args := matchWhere(f, false, formulas.Active())
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	out := []Result{}
	err := r.rows(ctx, `SELECT m.id, m.match_date, coalesce(t.name, ''), coalesce(ta.team_name, ''), coalesce(tb.team_name, ''), m.status,
		coalesce(rt.name, ''), tw.team_name, CASE WHEN m.win_margin IS NULL THEN NULL ELSE m.win_margin || ' ' || coalesce(m.win_margin_type, '') END,
		pm.display_name, m.result_text
		FROM matches m LEFT JOIN tournaments t ON t.id = m.tournament_id LEFT JOIN teams ta ON ta.id = m.team_a_id
		LEFT JOIN teams tb ON tb.id = m.team_b_id LEFT JOIN result_types rt ON rt.id = m.result_type_id
		LEFT JOIN teams tw ON tw.id = m.winner_team_id LEFT JOIN players pm ON pm.id = m.player_of_match_id
		WHERE m.result_type_id IS NOT NULL AND `+where+` ORDER BY m.match_date DESC, m.id DESC LIMIT `+itoa(limit), args,
		func(rows *sql.Rows) error {
			var x Result
			var w, mg, pom, txt sql.NullString
			if err := rows.Scan(&x.MatchID, &x.MatchDate, &x.Tournament, &x.TeamA, &x.TeamB, &x.Status, &x.ResultType, &w, &mg, &pom, &txt); err != nil {
				return err
			}
			x.Winner, x.Margin, x.PlayerOfMatch, x.ResultText = nsp(w), nsp(mg), nsp(pom), nsp(txt)
			out = append(out, x)
			return nil
		})
	return out, fail(err)
}

func nsp(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	v := s.String
	return &v
}

// QualityIssue is one match that needs attention.
type QualityIssue struct {
	MatchID        string   `json:"match_id"`
	MatchDate      string   `json:"match_date"`
	Title          string   `json:"title"`
	Status         string   `json:"status"`
	Warnings       int      `json:"warnings"`
	WarningCodes   []string `json:"warning_codes"`
	PendingChanges int      `json:"pending_changes"`
	Incomplete     []string `json:"incomplete"` // human-readable gaps
}

// DataQuality checks the most recent matches (bounded by limit, default 100):
// consistency warnings, unsynced changes and missing parts of the card.
func (r Reports) DataQuality(ctx context.Context, f Filters, limit int) ([]QualityIssue, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	where, args := matchWhere(f, false, formulas.Active())
	type m struct{ id, date, title, status string }
	var ms []m
	err := r.rows(ctx, `SELECT m.id, m.match_date, coalesce(ta.team_name, '?') || ' vs ' || coalesce(tb.team_name, '?'), m.status
		FROM matches m LEFT JOIN tournaments t ON t.id = m.tournament_id LEFT JOIN teams ta ON ta.id = m.team_a_id LEFT JOIN teams tb ON tb.id = m.team_b_id
		WHERE `+where+` ORDER BY m.match_date DESC LIMIT `+itoa(limit), args, func(rows *sql.Rows) error {
		var x m
		if err := rows.Scan(&x.id, &x.date, &x.title, &x.status); err != nil {
			return err
		}
		ms = append(ms, x)
		return nil
	})
	if err != nil {
		return nil, fail(err)
	}
	q := query.Queries{DB: r.DB}
	out := []QualityIssue{}
	for _, x := range ms {
		sc, err := q.Scorecard(ctx, x.id)
		if err != nil {
			if ae, ok := err.(*apperr.Error); ok && ae.Code == apperr.NotFound {
				continue
			}
			return nil, fail(err)
		}
		is := QualityIssue{MatchID: x.id, MatchDate: x.date, Title: x.title, Status: x.status, WarningCodes: []string{}, Incomplete: []string{}}
		for _, fd := range sc.Findings {
			if fd.Code == formulas.ResultMissing && x.status != "completed" && x.status != "finalized" {
				continue // a match still being scored is not "missing" its result yet
			}
			is.Warnings++
			is.WarningCodes = append(is.WarningCodes, fd.Code)
		}
		if len(sc.Innings) == 0 {
			is.Incomplete = append(is.Incomplete, "No innings entered")
		}
		if len(sc.Squads) < 2 {
			is.Incomplete = append(is.Incomplete, "Squads not complete")
		}
		tc, err := q.TeamConflicts(ctx, x.id)
		if err != nil {
			return nil, fail(err)
		}
		for _, n := range tc.WrongSide {
			is.Incomplete = append(is.Incomplete, "Wrong side: "+n)
		}
		for _, n := range tc.BothLists {
			is.Incomplete = append(is.Incomplete, "On both team lists: "+n)
		}
		if sc.Match.Umpire1 == nil || sc.Match.Umpire2 == nil {
			is.Incomplete = append(is.Incomplete, "Umpires missing")
		}
		_ = r.DB.Reader().QueryRowContext(ctx, `SELECT count(*) FROM outbox WHERE root_id = ? AND status IN ('pending', 'in_flight', 'deferred')`, x.id).Scan(&is.PendingChanges)
		if is.Warnings > 0 || is.PendingChanges > 0 || len(is.Incomplete) > 0 {
			out = append(out, is)
		}
	}
	return out, nil
}
