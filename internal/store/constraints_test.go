package store

import (
	"context"
	"fmt"
	"testing"
)

// uid builds a deterministic 36-char id for fixtures: "00000000-0000-7000-8000-<12 hex>".
func uid(n int) string { return fmt.Sprintf("00000000-0000-7000-8000-%012d", n) }

// seedFixture inserts a minimal valid graph: reference rows, a tournament,
// two teams with players, a match with squads, one innings with a batter.
func seedFixture(t *testing.T, db *DB) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		`INSERT INTO zones (id, zone_name, code) VALUES ('` + uid(1) + `', 'Kanpur Zone', 'KNP')`,
		`INSERT INTO districts (id, name, zone_id) VALUES ('` + uid(2) + `', 'Kanpur Nagar', '` + uid(1) + `')`,
		`INSERT INTO competition_categories (id, code, name, requires_zone) VALUES ('` + uid(3) + `', 'ZONE', 'Zone', 1)`,
		`INSERT INTO player_types (id, code, name, requires_batting_style) VALUES ('` + uid(4) + `', 'BATTER', 'Batter', 1)`,
		`INSERT INTO batting_styles (id, code, name) VALUES ('` + uid(5) + `', 'RHB', 'Right Hand Batsman')`,
		`INSERT INTO bowling_types (id, code, name, family) VALUES ('` + uid(6) + `', 'RAF', 'Right Arm Fast', 'fast')`,
		`INSERT INTO bowling_types (id, code, name, family) VALUES ('` + uid(7) + `', 'RAOB', 'Right Arm Off Break', 'spin')`,
		`INSERT INTO bowling_types (id, code, name, family) VALUES ('` + uid(8) + `', 'LAO', 'Left Arm Orthodox', 'spin')`,
		`INSERT INTO dismissal_types (id, code, name, is_out, counts_as_wicket, credited_to_bowler, bowler_rule, fielder_rule)
		 VALUES ('` + uid(9) + `', 'BOWLED', 'Bowled', 1, 1, 1, 'required', 'forbidden')`,
		`INSERT INTO result_types (id, code, name, requires_winner, allows_margin) VALUES ('` + uid(10) + `', 'WIN', 'Win', 1, 1)`,
		`INSERT INTO tournaments (id, name, competition_category_id, zone_id, owner_user_id) VALUES ('` + uid(20) + `', 'UP T20', '` + uid(3) + `', '` + uid(1) + `', 'owner')`,
		`INSERT INTO teams (id, team_name, owner_user_id) VALUES ('` + uid(30) + `', 'Team A', 'owner')`,
		`INSERT INTO teams (id, team_name, owner_user_id) VALUES ('` + uid(31) + `', 'Team B', 'owner')`,
	}
	for i := 0; i < 22; i++ {
		stmts = append(stmts, fmt.Sprintf(`INSERT INTO players (id, name, display_name, district_id, player_type_id, batting_style_id, age, owner_user_id)
			VALUES ('%s', 'P%d', 'P%d', '%s', '%s', '%s', 20, 'owner')`, uid(100+i), i, i, uid(2), uid(4), uid(5)))
	}
	for i := 0; i < 20; i++ {
		stmts = append(stmts, fmt.Sprintf(`INSERT INTO team_players (id, team_id, player_id, slot) VALUES ('%s', '%s', '%s', %d)`, uid(200+i), uid(30), uid(100+i), i+1))
	}
	stmts = append(stmts,
		`INSERT INTO matches (id, tournament_id, team_a_id, team_b_id, match_date, owner_user_id) VALUES ('`+uid(40)+`', '`+uid(20)+`', '`+uid(30)+`', '`+uid(31)+`', '2026-12-01', 'owner')`,
		`INSERT INTO match_squads (id, match_id, team_id, player_id, slot) VALUES ('`+uid(300)+`', '`+uid(40)+`', '`+uid(30)+`', '`+uid(100)+`', 1)`,
		`INSERT INTO innings (id, match_id, innings_number, batting_team_id, bowling_team_id) VALUES ('`+uid(50)+`', '`+uid(40)+`', 1, '`+uid(30)+`', '`+uid(31)+`')`,
		`INSERT INTO batting_entries (id, innings_id, batting_position, player_id) VALUES ('`+uid(60)+`', '`+uid(50)+`', 1, '`+uid(100)+`')`,
		`INSERT INTO bowling_entries (id, innings_id, bowling_order, player_id) VALUES ('`+uid(70)+`', '`+uid(50)+`', 1, '`+uid(101)+`')`,
		`INSERT INTO player_bowling_types (id, player_id, bowling_type_id, slot) VALUES ('`+uid(80)+`', '`+uid(101)+`', '`+uid(6)+`', 1)`,
		`INSERT INTO player_bowling_types (id, player_id, bowling_type_id, slot) VALUES ('`+uid(81)+`', '`+uid(101)+`', '`+uid(7)+`', 2)`,
		`INSERT INTO fall_of_wickets (id, innings_id, wicket_number, score, outgoing_batting_entry_id) VALUES ('`+uid(90)+`', '`+uid(50)+`', 1, 10, '`+uid(60)+`')`,
	)
	if err := db.Write(ctx, func(tx Tx) error {
		for _, s := range stmts {
			if _, err := tx.ExecContext(ctx, s); err != nil {
				return fmt.Errorf("%s: %w", s, err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestD2T2S2_ConstraintsRejectViolations(t *testing.T) {
	db := openMigrated(t)
	seedFixture(t, db)
	ctx := context.Background()
	cases := map[string]string{
		"roster slot 21":         `INSERT INTO team_players (id, team_id, player_id, slot) VALUES ('` + uid(999) + `', '` + uid(30) + `', '` + uid(120) + `', 21)`,
		"roster slot taken":      `INSERT INTO team_players (id, team_id, player_id, slot) VALUES ('` + uid(999) + `', '` + uid(30) + `', '` + uid(120) + `', 1)`,
		"roster player twice":    `INSERT INTO team_players (id, team_id, player_id, slot) VALUES ('` + uid(999) + `', '` + uid(30) + `', '` + uid(100) + `', 1)`,
		"bowling type slot 3":    `INSERT INTO player_bowling_types (id, player_id, bowling_type_id, slot) VALUES ('` + uid(999) + `', '` + uid(101) + `', '` + uid(8) + `', 3)`,
		"bowling type twice":     `INSERT INTO player_bowling_types (id, player_id, bowling_type_id, slot) VALUES ('` + uid(999) + `', '` + uid(102) + `', '` + uid(6) + `', 1), ('` + uid(998) + `', '` + uid(102) + `', '` + uid(6) + `', 2)`,
		"same team twice":        `INSERT INTO matches (id, tournament_id, team_a_id, team_b_id, match_date, owner_user_id) VALUES ('` + uid(999) + `', '` + uid(20) + `', '` + uid(30) + `', '` + uid(30) + `', '2026-12-01', 'o')`,
		"milestone 75":           `INSERT INTO innings_milestones (id, innings_id, milestone_runs) VALUES ('` + uid(999) + `', '` + uid(50) + `', 75)`,
		"batter milestone 0":     `INSERT INTO batting_milestones (id, batting_entry_id, milestone_runs) VALUES ('` + uid(999) + `', '` + uid(60) + `', 0)`,
		"batting position 21":    `INSERT INTO batting_entries (id, innings_id, batting_position, player_id) VALUES ('` + uid(999) + `', '` + uid(50) + `', 21, '` + uid(102) + `')`,
		"batting position taken": `INSERT INTO batting_entries (id, innings_id, batting_position, player_id) VALUES ('` + uid(999) + `', '` + uid(50) + `', 1, '` + uid(102) + `')`,
		"batter twice":           `INSERT INTO batting_entries (id, innings_id, batting_position, player_id) VALUES ('` + uid(999) + `', '` + uid(50) + `', 2, '` + uid(100) + `')`,
		"innings number 5":       `INSERT INTO innings (id, match_id, innings_number, batting_team_id, bowling_team_id) VALUES ('` + uid(999) + `', '` + uid(40) + `', 5, '` + uid(30) + `', '` + uid(31) + `')`,
		"innings number taken":   `INSERT INTO innings (id, match_id, innings_number, batting_team_id, bowling_team_id) VALUES ('` + uid(999) + `', '` + uid(40) + `', 1, '` + uid(31) + `', '` + uid(30) + `')`,
		"batting = bowling team": `INSERT INTO innings (id, match_id, innings_number, batting_team_id, bowling_team_id) VALUES ('` + uid(999) + `', '` + uid(40) + `', 2, '` + uid(30) + `', '` + uid(30) + `')`,
		"extras 1000":            `UPDATE innings SET byes = 1000`,
		"bowler twice":           `INSERT INTO bowling_entries (id, innings_id, bowling_order, player_id) VALUES ('` + uid(999) + `', '` + uid(50) + `', 2, '` + uid(101) + `')`,
		"bowling order taken":    `INSERT INTO bowling_entries (id, innings_id, bowling_order, player_id) VALUES ('` + uid(999) + `', '` + uid(50) + `', 1, '` + uid(102) + `')`,
		"fow number taken":       `INSERT INTO fall_of_wickets (id, innings_id, wicket_number, score) VALUES ('` + uid(999) + `', '` + uid(50) + `', 1, 20)`,
		"fow outgoing twice":     `INSERT INTO fall_of_wickets (id, innings_id, wicket_number, score, outgoing_batting_entry_id) VALUES ('` + uid(999) + `', '` + uid(50) + `', 2, 20, '` + uid(60) + `')`,
		"squad slot 21":          `INSERT INTO match_squads (id, match_id, team_id, player_id, slot) VALUES ('` + uid(999) + `', '` + uid(40) + `', '` + uid(30) + `', '` + uid(101) + `', 21)`,
		"squad player twice":     `INSERT INTO match_squads (id, match_id, team_id, player_id, slot) VALUES ('` + uid(999) + `', '` + uid(40) + `', '` + uid(30) + `', '` + uid(100) + `', 2)`,
		"player age 4":           `INSERT INTO players (id, name, display_name, district_id, player_type_id, age, owner_user_id) VALUES ('` + uid(999) + `', 'X', 'X', '` + uid(2) + `', '` + uid(4) + `', 4, 'o')`,
		"player without district": `INSERT INTO players (id, name, display_name, player_type_id, age, owner_user_id) VALUES ('` + uid(999) + `', 'X', 'X', '` + uid(4) + `', 20, 'o')`,
		"bad enum status":        `UPDATE matches SET status = 'paused'`,
		"bad toss decision":      `UPDATE matches SET toss_decision = 'field'`,
		"bad dismissal rule":     `UPDATE dismissal_types SET bowler_rule = 'optional'`,
		"unknown FK team":        `INSERT INTO matches (id, tournament_id, team_a_id, team_b_id, match_date, owner_user_id) VALUES ('` + uid(999) + `', '` + uid(20) + `', '` + uid(30) + `', '` + uid(777) + `', '2026-12-01', 'o')`,
		"short id":               `INSERT INTO grounds (id, name, owner_user_id) VALUES ('abc', 'G', 'o')`,
		"bad json":               `UPDATE grounds SET l_dirty_fields = 'not json'`,
		"non-STRICT type":        `UPDATE innings SET byes = 'many'`,
		"overs per innings 0":    `UPDATE matches SET overs_per_innings = 0`,
		"bad sync state":         `UPDATE teams SET l_sync_state = 'maybe'`,
	}
	// A grounds row so "bad json" has something to update.
	_ = db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO grounds (id, name, owner_user_id) VALUES ('`+uid(15)+`', 'Green Park', 'o')`)
		return err
	})
	for name, q := range cases {
		t.Run(name, func(t *testing.T) {
			err := db.Write(ctx, func(tx Tx) error { _, err := tx.ExecContext(ctx, q); return err })
			if err == nil {
				t.Fatalf("violation accepted: %s", q)
			}
		})
	}
	// Stubs pass the relaxed checks.
	if err := db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO players (id, name, display_name, l_is_stub, l_access_reason) VALUES ('`+uid(998)+`', 'Unavailable', 'Unavailable', 1, 'stub')`)
		return err
	}); err != nil {
		t.Fatalf("stub refused: %v", err)
	}
	// A soft-deleted roster row frees its slot.
	if err := db.Write(ctx, func(tx Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE team_players SET deleted_at = 'now' WHERE id = '`+uid(200)+`'`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO team_players (id, team_id, player_id, slot) VALUES ('`+uid(997)+`', '`+uid(30)+`', '`+uid(120)+`', 1)`)
		return err
	}); err != nil {
		t.Fatalf("slot of a soft-deleted row not reusable: %v", err)
	}
	// Aggregate children cascade on hard delete; deferred FKs allow out-of-order apply.
	if err := db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM matches WHERE id = '`+uid(40)+`'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = db.Reader().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM innings) + (SELECT count(*) FROM batting_entries) + (SELECT count(*) FROM fall_of_wickets) + (SELECT count(*) FROM match_squads)`).Scan(&n)
	if n != 0 {
		t.Fatalf("cascade left %d child rows", n)
	}
	if err := db.Write(ctx, func(tx Tx) error {
		// child first, parent second: legal with deferred FKs
		if _, err := tx.ExecContext(ctx, `INSERT INTO teams (id, team_name, owner_user_id, zone_id) VALUES ('`+uid(32)+`', 'Team C', 'o', '`+uid(33)+`')`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO zones (id, zone_name, code) VALUES ('`+uid(33)+`', 'Agra Zone', 'AGR')`)
		return err
	}); err != nil {
		t.Fatalf("deferred FK insert order refused: %v", err)
	}
}
