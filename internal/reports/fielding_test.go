package reports

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/upca/cricketsummary/internal/store"
)

// TestFielding checks fielding counts against hand-worked figures. Kinds come
// from dismissal flags: keeper-only = stumping, credited to the bowler =
// catch, otherwise run out. Substitutes named by text are not ranked, and an
// in-progress match does not count.
func TestFielding(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "upca.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(ctx, store.MigrateOptions{AppVersion: "t"}); err != nil {
		t.Fatal(err)
	}
	id := func() string { return uuid.NewString() }
	owner, cat, t1, t2 := id(), id(), id(), id()
	lko, knp := id(), id()
	caught, stumped, runOut, bowled := id(), id(), id(), id()
	keeper, fielder, lkoFielder := id(), id(), id()
	err = db.Write(ctx, func(tx store.Tx) error {
		ex := func(q string, args ...any) {
			if err == nil {
				_, err = tx.ExecContext(ctx, q, args...)
			}
		}
		ex(`INSERT INTO competition_categories (id, code, name) VALUES (?, 'U23', 'Under-23')`, cat)
		ex(`INSERT INTO tournaments (id, name, competition_category_id, owner_user_id) VALUES (?, 'T1', ?, ?), (?, 'T2', ?, ?)`, t1, cat, owner, t2, cat, owner)
		ex(`INSERT INTO teams (id, team_name, owner_user_id) VALUES (?, 'Lucknow', ?), (?, 'Kanpur', ?)`, lko, owner, knp, owner)
		ex(`INSERT INTO dismissal_types (id, code, name, is_out, counts_as_wicket, credited_to_bowler, bowler_rule, fielder_rule, fielder_must_be_keeper) VALUES
			(?, 'CAUGHT', 'Caught', 1, 1, 1, 'required', 'required', 0),
			(?, 'STUMPED', 'Stump', 1, 1, 1, 'required', 'required', 1),
			(?, 'RUN_OUT', 'Run Out', 1, 1, 0, 'forbidden', 'optional', 0),
			(?, 'BOWLED', 'Bowled', 1, 1, 1, 'required', 'forbidden', 0)`, caught, stumped, runOut, bowled)
		player := func(name string) string {
			p := id()
			ex(`INSERT INTO players (id, name, display_name, l_is_stub) VALUES (?, ?, ?, 1)`, p, name, name)
			return p
		}
		ex(`INSERT INTO players (id, name, display_name, l_is_stub) VALUES (?, 'Kanpur Keeper', 'Kanpur Keeper', 1), (?, 'Kanpur Fielder', 'Kanpur Fielder', 1), (?, 'Lucknow Fielder', 'Lucknow Fielder', 1)`, keeper, fielder, lkoFielder)
		match := func(tour, a, b, status string) string {
			m := id()
			ex(`INSERT INTO matches (id, tournament_id, team_a_id, team_b_id, match_date, owner_user_id, status, overs_per_innings) VALUES (?, ?, ?, ?, '2026-12-01', ?, ?, 20)`, m, tour, a, b, owner, status)
			return m
		}
		squad := func(m, team string, players ...string) {
			for i, p := range players {
				ex(`INSERT INTO match_squads (id, match_id, team_id, player_id, slot) VALUES (?, ?, ?, ?, ?)`, id(), m, team, p, i+1)
			}
		}
		innings := func(m string, bat, bowl string) string {
			i := id()
			ex(`INSERT INTO innings (id, match_id, innings_number, batting_team_id, bowling_team_id, status) VALUES (?, ?, 1, ?, ?, 'closed')`, i, m, bat, bowl)
			return i
		}
		pos := map[string]int{}
		out := func(inn, how string, fielderID, fielderName any) {
			pos[inn]++
			ex(`INSERT INTO batting_entries (id, innings_id, batting_position, player_id, dismissal_type_id, fielder_player_id, fielder_name, runs)
				VALUES (?, ?, ?, ?, ?, ?, ?, 0)`, id(), inn, pos[inn], player("Batter"), how, fielderID, fielderName)
		}
		m1 := match(t1, lko, knp, "completed")
		squad(m1, knp, keeper, fielder)
		i1 := innings(m1, lko, knp)
		out(i1, stumped, keeper, nil)
		out(i1, stumped, keeper, nil)
		out(i1, caught, keeper, nil)
		out(i1, caught, fielder, nil)
		out(i1, caught, fielder, nil)
		out(i1, runOut, fielder, nil)
		out(i1, caught, nil, "Sub Fielder")
		out(i1, bowled, nil, nil)
		m2 := match(t1, lko, knp, "completed")
		squad(m2, lko, lkoFielder)
		out(innings(m2, knp, lko), runOut, lkoFielder, nil)
		m3 := match(t2, lko, knp, "completed")
		squad(m3, knp, keeper)
		m4 := match(t1, lko, knp, "in_progress")
		squad(m4, knp, fielder)
		out(innings(m4, lko, knp), caught, fielder, nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	r := Reports{DB: db}
	type want struct {
		player          string
		m, d, c, st, ro int
	}
	check := func(label string, f Filters, sort string, wants []want) {
		t.Helper()
		rows, err := r.Fielding(ctx, f, sort, 0)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if len(rows) != len(wants) {
			t.Fatalf("%s: %d rows, want %d: %+v", label, len(rows), len(wants), rows)
		}
		for i, w := range wants {
			x := rows[i]
			if got := (want{x.Player, x.Matches, x.Dismissals, x.Catches, x.Stumpings, x.RunOuts}); got != w {
				t.Errorf("%s row %d:\n got %+v\nwant %+v", label, i+1, got, w)
			}
		}
	}
	check("dismissals", Filters{}, "", []want{
		{"Kanpur Fielder", 1, 3, 2, 0, 1},
		{"Kanpur Keeper", 2, 3, 1, 2, 0},
		{"Lucknow Fielder", 1, 1, 0, 0, 1},
	})
	check("stumpings", Filters{}, "stumpings", []want{
		{"Kanpur Keeper", 2, 3, 1, 2, 0},
		{"Kanpur Fielder", 1, 3, 2, 0, 1},
		{"Lucknow Fielder", 1, 1, 0, 0, 1},
	})
	check("tournament 2 has no dismissals", Filters{TournamentID: t2}, "", []want{})
	if _, err := r.Fielding(ctx, Filters{}, "nonsense", 0); err == nil {
		t.Fatal("unknown sort accepted")
	}
}
