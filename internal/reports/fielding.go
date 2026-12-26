package reports

import (
	"context"
	"database/sql"
	"sort"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/formulas"
)

// FieldingRow is one fielder on the leaderboard.
type FieldingRow struct {
	PlayerID   string `json:"player_id"`
	Player     string `json:"player"`
	Team       string `json:"team"`
	Matches    int    `json:"matches"` // counting matches in which the player was in the squad
	Dismissals int    `json:"dismissals"`
	Catches    int    `json:"catches"`
	Stumpings  int    `json:"stumpings"`
	RunOuts    int    `json:"run_outs"`
}

// FieldingSorts are the allowed sort keys.
var FieldingSorts = map[string]bool{"dismissals": true, "catches": true, "stumpings": true, "run_outs": true}

// Fielding returns the fielding leaderboard over counting matches. A
// dismissal is credited to the named fielder; its kind comes from the
// dismissal type's flags, never its code: a keeper-only dismissal is a
// stumping, one credited to the bowler is a catch, and the rest (run out)
// are run outs. Substitutes entered by name are not on the leaderboard.
func (r Reports) Fielding(ctx context.Context, f Filters, sortBy string, limit int) ([]FieldingRow, error) {
	if sortBy == "" {
		sortBy = "dismissals"
	}
	if !FieldingSorts[sortBy] {
		return nil, apperr.WithMessage(apperr.ValidationFailed, "Sorting by %q is not supported.", sortBy)
	}
	s := formulas.Active()
	where, args := matchWhere(f, true, s)
	q := `WITH fm AS (
			SELECT m.id FROM matches m LEFT JOIN tournaments t ON t.id = m.tournament_id WHERE ` + where + `),
		d AS (
			SELECT b.fielder_player_id AS player_id, i.bowling_team_id AS team_id,
				coalesce(dt.fielder_must_be_keeper, 0) AS keeper, coalesce(dt.credited_to_bowler, 0) AS credited
			FROM batting_entries b
			JOIN innings i ON i.id = b.innings_id AND i.deleted_at IS NULL
			JOIN fm ON fm.id = i.match_id
			JOIN dismissal_types dt ON dt.id = b.dismissal_type_id
			WHERE b.deleted_at IS NULL AND b.fielder_player_id IS NOT NULL AND dt.counts_as_wicket = 1)
		SELECT d.player_id, coalesce(p.display_name, ''), coalesce(max(tm.team_name), ''),
			(SELECT count(DISTINCT ms.match_id) FROM match_squads ms JOIN fm ON fm.id = ms.match_id
				WHERE ms.player_id = d.player_id AND ms.deleted_at IS NULL),
			count(*), sum(d.keeper = 0 AND d.credited = 1), sum(d.keeper = 1), sum(d.keeper = 0 AND d.credited = 0)
		FROM d
		LEFT JOIN players p ON p.id = d.player_id
		LEFT JOIN teams tm ON tm.id = d.team_id
		GROUP BY d.player_id`
	// The WHERE fragment appears once (in fm); its args are passed once.
	out := []FieldingRow{}
	err := r.rows(ctx, q, args, func(rows *sql.Rows) error {
		var x FieldingRow
		if err := rows.Scan(&x.PlayerID, &x.Player, &x.Team, &x.Matches, &x.Dismissals, &x.Catches, &x.Stumpings, &x.RunOuts); err != nil {
			return err
		}
		out = append(out, x)
		return nil
	})
	if err != nil {
		return nil, fail(err)
	}
	key := func(x FieldingRow) int {
		switch sortBy {
		case "catches":
			return x.Catches
		case "stumpings":
			return x.Stumpings
		case "run_outs":
			return x.RunOuts
		}
		return x.Dismissals
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := key(out[i]), key(out[j]); a != b {
			return a > b
		}
		if out[i].Dismissals != out[j].Dismissals {
			return out[i].Dismissals > out[j].Dismissals
		}
		// Fewer matches for the same tally ranks higher.
		if out[i].Matches != out[j].Matches {
			return out[i].Matches < out[j].Matches
		}
		return out[i].Player < out[j].Player
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
