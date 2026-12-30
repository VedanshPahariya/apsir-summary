package query

import (
	"context"
	"database/sql"
)

// NamedPlayersSQL is the CTE "named (player_id, team_id)": every player the
// innings of match ?1 name, with the side they appear for. Batters, captain and
// keeper are the batting side; bowlers and fielders are the bowling side.
const NamedPlayersSQL = `WITH inn AS (SELECT * FROM innings WHERE match_id = ?1 AND deleted_at IS NULL),
	bat AS (SELECT b.*, i.batting_team_id, i.bowling_team_id FROM batting_entries b JOIN inn i ON i.id = b.innings_id WHERE b.deleted_at IS NULL),
	named (player_id, team_id) AS (
		SELECT player_id, batting_team_id FROM bat
		UNION SELECT fielder_player_id, bowling_team_id FROM bat WHERE fielder_player_id IS NOT NULL
		UNION SELECT bowler_player_id, bowling_team_id FROM bat WHERE bowler_player_id IS NOT NULL
		UNION SELECT w.player_id, i.bowling_team_id FROM bowling_entries w JOIN inn i ON i.id = w.innings_id WHERE w.deleted_at IS NULL
		UNION SELECT captain_player_id, batting_team_id FROM inn WHERE captain_player_id IS NOT NULL
		UNION SELECT wicketkeeper_player_id, batting_team_id FROM inn WHERE wicketkeeper_player_id IS NOT NULL)`

// TeamConflicts are the players of one match whose side is in doubt.
type TeamConflicts struct {
	WrongSide []string // named for a side whose squad they are not in
	BothLists []string // in one side's squad and on the opponents' team list
}

// TeamConflicts checks which side every player of a match appears for.
func (qq Queries) TeamConflicts(ctx context.Context, matchID string) (TeamConflicts, error) {
	var out TeamConflicts
	err := qq.DB.Read(ctx, func(r *sql.DB) error {
		names := func(q string) ([]string, error) {
			rows, err := r.QueryContext(ctx, q, matchID)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var l []string
			for rows.Next() {
				var n string
				if err := rows.Scan(&n); err != nil {
					return nil, err
				}
				l = append(l, n)
			}
			return l, rows.Err()
		}
		var err error
		if out.WrongSide, err = names(NamedPlayersSQL + ` SELECT DISTINCT coalesce(p.display_name, '?') FROM named n LEFT JOIN players p ON p.id = n.player_id
			WHERE NOT EXISTS (SELECT 1 FROM match_squads s WHERE s.match_id = ?1 AND s.team_id = n.team_id AND s.player_id = n.player_id AND s.deleted_at IS NULL)
			ORDER BY 1`); err != nil {
			return err
		}
		out.BothLists, err = names(`SELECT DISTINCT coalesce(p.display_name, '?') FROM match_squads s JOIN matches m ON m.id = s.match_id
			JOIN team_players tp ON tp.player_id = s.player_id AND tp.deleted_at IS NULL AND tp.team_id <> s.team_id AND tp.team_id IN (m.team_a_id, m.team_b_id)
			LEFT JOIN players p ON p.id = s.player_id WHERE s.match_id = ?1 AND s.deleted_at IS NULL ORDER BY 1`)
		return err
	})
	return out, err
}
