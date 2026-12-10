// Package reports computes BI reports locally from SQLite (spec D13, O6).
// Sums and counts are aggregated in SQL with GROUP BY; every derived figure
// (average, strike rate, economy, best bowling, which matches count) comes
// from the active formula set. Reports cover only what this device holds.
package reports

import (
	"context"
	"database/sql"
	"sort"
	"strings"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/overs"
	"github.com/upca/cricketsummary/internal/store"
)

// Filters narrow every report to a set of matches.
type Filters struct {
	TournamentID string `json:"tournament_id"`
	ZoneID       string `json:"zone_id"`
	CategoryID   string `json:"competition_category_id"`
	TeamID       string `json:"team_id"`
	DateFrom     string `json:"date_from"`
	DateTo       string `json:"date_to"`
}

// Reports runs reports on one user database.
type Reports struct {
	DB *store.DB
}

var allStatuses = []string{"draft", "in_progress", "completed", "finalized"}

// countingStatuses asks the active set which statuses count for statistics.
func countingStatuses(s *formulas.Set) []string {
	var out []string
	for _, st := range allStatuses {
		if s.MatchCounts(s, st) {
			out = append(out, st)
		}
	}
	return out
}

// matchWhere returns the WHERE fragment for matches aliased m (joined to
// tournaments t) and its args. stats restricts to counting matches.
func matchWhere(f Filters, stats bool, s *formulas.Set) (string, []any) {
	w := []string{"m.deleted_at IS NULL", "m.l_is_stub = 0"}
	var args []any
	add := func(c string, v ...any) { w = append(w, c); args = append(args, v...) }
	if f.TournamentID != "" {
		add("m.tournament_id = ?", f.TournamentID)
	}
	if f.ZoneID != "" {
		add("m.zone_id = ?", f.ZoneID)
	}
	if f.CategoryID != "" {
		add("t.competition_category_id = ?", f.CategoryID)
	}
	if f.TeamID != "" {
		add("(m.team_a_id = ? OR m.team_b_id = ?)", f.TeamID, f.TeamID)
	}
	if f.DateFrom != "" {
		add("m.match_date >= ?", f.DateFrom)
	}
	if f.DateTo != "" {
		add("m.match_date <= ?", f.DateTo)
	}
	if stats {
		st := countingStatuses(s)
		if len(st) == 0 {
			w = append(w, "0")
		} else {
			ph := strings.TrimSuffix(strings.Repeat("?, ", len(st)), ", ")
			w = append(w, "m.status IN ("+ph+")")
			for _, x := range st {
				args = append(args, x)
			}
		}
	}
	return strings.Join(w, " AND "), args
}

func (r Reports) rows(ctx context.Context, q string, args []any, scan func(*sql.Rows) error) error {
	return r.DB.Read(ctx, func(db *sql.DB) error {
		rows, err := db.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	})
}

func fail(err error) error {
	if err == nil {
		return nil
	}
	return apperr.From(err)
}

// ── Batting ────────────────────────────────────────────────────────────

// BattingRow is one batter on the leaderboard.
type BattingRow struct {
	PlayerID   string            `json:"player_id"`
	Player     string            `json:"player"`
	Team       string            `json:"team"`
	Matches    int               `json:"matches"`
	Innings    int               `json:"innings"`
	NotOuts    int               `json:"not_outs"`
	Runs       int               `json:"runs"`
	Balls      int               `json:"balls"`
	HighScore  string            `json:"high_score"`
	Average    formulas.Computed `json:"average"`
	StrikeRate formulas.Computed `json:"strike_rate"`
	Fifties    int               `json:"fifties"`
	Hundreds   int               `json:"hundreds"`
	Fours      int               `json:"fours"`
	Sixes      int               `json:"sixes"`
}

// BattingSorts are the allowed sort keys.
var BattingSorts = map[string]bool{"runs": true, "average": true, "strike_rate": true, "innings": true, "hundreds": true, "fifties": true, "sixes": true, "high_score": true}

// Batting returns the batting leaderboard over counting matches.
func (r Reports) Batting(ctx context.Context, f Filters, sortBy string, minInnings, limit int) ([]BattingRow, error) {
	if sortBy == "" {
		sortBy = "runs"
	}
	if !BattingSorts[sortBy] {
		return nil, apperr.WithMessage(apperr.ValidationFailed, "Sorting by %q is not supported.", sortBy)
	}
	s := formulas.Active()
	where, args := matchWhere(f, true, s)
	p := s.Params
	q := `WITH rows AS (
		SELECT b.player_id, b.runs, b.balls, b.fours, b.sixes, i.match_id, i.batting_team_id,
			b.dismissal_type_id IS NOT NULL AS batted, coalesce(d.counts_as_wicket, 0) AS out
		FROM batting_entries b
		JOIN innings i ON i.id = b.innings_id AND i.deleted_at IS NULL
		JOIN matches m ON m.id = i.match_id
		LEFT JOIN tournaments t ON t.id = m.tournament_id
		LEFT JOIN dismissal_types d ON d.id = b.dismissal_type_id
		WHERE b.deleted_at IS NULL AND ` + where + `),
	best AS (
		SELECT player_id, runs, out, ROW_NUMBER() OVER (PARTITION BY player_id ORDER BY runs DESC, out ASC) AS rn
		FROM rows WHERE batted)
	SELECT r.player_id, coalesce(p.display_name, ''), coalesce(max(tm.team_name), ''),
		count(DISTINCT r.match_id), sum(r.batted), sum(r.batted AND r.out), sum(r.runs), sum(coalesce(r.balls, 0)),
		sum(r.batted AND r.runs >= ? AND r.runs < ?), sum(r.batted AND r.runs >= ?), sum(r.fours), sum(r.sixes),
		coalesce(bs.runs, -1), coalesce(bs.out, 0)
	FROM rows r
	LEFT JOIN players p ON p.id = r.player_id
	LEFT JOIN teams tm ON tm.id = r.batting_team_id
	LEFT JOIN best bs ON bs.player_id = r.player_id AND bs.rn = 1
	GROUP BY r.player_id
	HAVING sum(r.batted) >= ?`
	args = append(args, p.FiftyThreshold, p.HundredThreshold, p.HundredThreshold, minInnings)
	var out []BattingRow
	err := r.rows(ctx, q, args, func(rows *sql.Rows) error {
		var x BattingRow
		var wickets, best, bestOut int
		if err := rows.Scan(&x.PlayerID, &x.Player, &x.Team, &x.Matches, &x.Innings, &wickets, &x.Runs, &x.Balls,
			&x.Fifties, &x.Hundreds, &x.Fours, &x.Sixes, &best, &bestOut); err != nil {
			return err
		}
		st := s.Batting(formulas.BattingAgg{BattedRows: x.Innings, WicketRows: wickets, Runs: x.Runs, Balls: x.Balls})
		x.NotOuts = st.NotOuts
		x.Average = s.Ratio(st.Average, formulas.SourceLocal)
		x.StrikeRate = s.Ratio(st.StrikeRate, formulas.SourceLocal)
		x.HighScore = "—"
		if best >= 0 {
			x.HighScore = s.HighScore(s, best, bestOut == 0)
		}
		out = append(out, x)
		return nil
	})
	if err != nil {
		return nil, fail(err)
	}
	key := func(x BattingRow) formulas.Ratio {
		switch sortBy {
		case "average":
			return st(s, formulas.BattingAgg{BattedRows: x.Innings, WicketRows: x.Innings - x.NotOuts, Runs: x.Runs, Balls: x.Balls}).Average
		case "strike_rate":
			return st(s, formulas.BattingAgg{BattedRows: x.Innings, WicketRows: x.Innings - x.NotOuts, Runs: x.Runs, Balls: x.Balls}).StrikeRate
		case "innings":
			return formulas.Int(x.Innings)
		case "hundreds":
			return formulas.Int(x.Hundreds)
		case "fifties":
			return formulas.Int(x.Fifties)
		case "sixes":
			return formulas.Int(x.Sixes)
		case "high_score":
			return formulas.Int(highScoreRuns(x.HighScore))
		}
		return formulas.Int(x.Runs)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if c := key(out[i]).Cmp(key(out[j])); c != 0 {
			return c > 0
		}
		if out[i].Runs != out[j].Runs {
			return out[i].Runs > out[j].Runs
		}
		return out[i].Player < out[j].Player
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []BattingRow{}
	}
	return out, nil
}

func st(s *formulas.Set, a formulas.BattingAgg) formulas.BattingStats { return s.Batting(a) }

func highScoreRuns(hs string) int {
	n := 0
	for _, c := range hs {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// ── Bowling ────────────────────────────────────────────────────────────

// BowlingRow is one bowler on the leaderboard.
type BowlingRow struct {
	PlayerID   string            `json:"player_id"`
	Player     string            `json:"player"`
	Team       string            `json:"team"`
	Matches    int               `json:"matches"`
	Overs      overs.Value       `json:"overs"`
	Maidens    int               `json:"maidens"`
	Runs       int               `json:"runs"`
	Wickets    int               `json:"wickets"`
	Best       string            `json:"best"`
	Average    formulas.Computed `json:"average"`
	Economy    formulas.Computed `json:"economy"`
	StrikeRate formulas.Computed `json:"strike_rate"`
}

// BowlingSorts are the allowed sort keys.
var BowlingSorts = map[string]bool{"wickets": true, "average": true, "economy": true, "strike_rate": true, "runs": true, "maidens": true, "overs": true}

// Bowling returns the bowling leaderboard. minBalls filters by legal balls.
func (r Reports) Bowling(ctx context.Context, f Filters, sortBy string, minBalls, limit int) ([]BowlingRow, error) {
	if sortBy == "" {
		sortBy = "wickets"
	}
	if !BowlingSorts[sortBy] {
		return nil, apperr.WithMessage(apperr.ValidationFailed, "Sorting by %q is not supported.", sortBy)
	}
	s := formulas.Active()
	where, args := matchWhere(f, true, s)
	// One row per spell; best figures are chosen with the set's BetterBowling.
	q := `SELECT b.player_id, coalesce(p.display_name, ''), coalesce(tm.team_name, ''), i.match_id,
			b.legal_balls, b.maidens, b.runs_conceded, b.wickets
		FROM bowling_entries b
		JOIN innings i ON i.id = b.innings_id AND i.deleted_at IS NULL
		JOIN matches m ON m.id = i.match_id
		LEFT JOIN tournaments t ON t.id = m.tournament_id
		LEFT JOIN players p ON p.id = b.player_id
		LEFT JOIN teams tm ON tm.id = i.bowling_team_id
		WHERE b.deleted_at IS NULL AND ` + where
	type acc struct {
		row     BowlingRow
		balls   int
		matches map[string]bool
		best    *formulas.Figure
	}
	accs := map[string]*acc{}
	var order []string
	err := r.rows(ctx, q, args, func(rows *sql.Rows) error {
		var id, name, team, match string
		var balls, maidens, runs, wkts int
		if err := rows.Scan(&id, &name, &team, &match, &balls, &maidens, &runs, &wkts); err != nil {
			return err
		}
		a := accs[id]
		if a == nil {
			a = &acc{row: BowlingRow{PlayerID: id, Player: name, Team: team}, matches: map[string]bool{}}
			accs[id] = a
			order = append(order, id)
		}
		a.balls += balls
		a.row.Maidens += maidens
		a.row.Runs += runs
		a.row.Wickets += wkts
		a.matches[match] = true
		fig := formulas.Figure{Wickets: wkts, Runs: runs}
		if a.best == nil || s.BetterBowling(s, fig, *a.best) {
			a.best = &fig
		}
		return nil
	})
	if err != nil {
		return nil, fail(err)
	}
	out := []BowlingRow{}
	stats := map[string]formulas.BowlingStats{}
	for _, id := range order {
		a := accs[id]
		if a.balls < minBalls {
			continue
		}
		x := a.row
		x.Matches, x.Overs = len(a.matches), overs.FromBalls(a.balls)
		bs := s.Bowling(formulas.BowlingAgg{Balls: a.balls, Maidens: x.Maidens, Runs: x.Runs, Wickets: x.Wickets})
		stats[id] = bs
		x.Average, x.Economy, x.StrikeRate = s.Ratio(bs.Average, formulas.SourceLocal), s.Ratio(bs.Economy, formulas.SourceLocal), s.Ratio(bs.StrikeRate, formulas.SourceLocal)
		x.Best = "—"
		if a.best != nil {
			x.Best = itoa(a.best.Wickets) + "/" + itoa(a.best.Runs)
		}
		out = append(out, x)
	}
	// Lower is better for average, economy and strike rate; nulls go last.
	lowerBetter := sortBy == "average" || sortBy == "economy" || sortBy == "strike_rate"
	key := func(x BowlingRow) formulas.Ratio {
		bs := stats[x.PlayerID]
		switch sortBy {
		case "average":
			return bs.Average
		case "economy":
			return bs.Economy
		case "strike_rate":
			return bs.StrikeRate
		case "runs":
			return formulas.Int(x.Runs)
		case "maidens":
			return formulas.Int(x.Maidens)
		case "overs":
			return formulas.Int(x.Overs.LegalBalls)
		}
		return formulas.Int(x.Wickets)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ki, kj := key(out[i]), key(out[j])
		if ki.IsNull() != kj.IsNull() {
			return !ki.IsNull()
		}
		if c := ki.Cmp(kj); c != 0 {
			if lowerBetter {
				return c < 0
			}
			return c > 0
		}
		if out[i].Wickets != out[j].Wickets {
			return out[i].Wickets > out[j].Wickets
		}
		// Ties: the set's best-figures rule (more wickets, then fewer runs).
		a, b := formulas.Figure{Wickets: out[i].Wickets, Runs: out[i].Runs}, formulas.Figure{Wickets: out[j].Wickets, Runs: out[j].Runs}
		if s.BetterBowling(s, a, b) != s.BetterBowling(s, b, a) {
			return s.BetterBowling(s, a, b)
		}
		return out[i].Player < out[j].Player
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
