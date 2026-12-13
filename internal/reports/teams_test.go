package reports

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/upca/cricketsummary/internal/store"
)

// TestStandings checks the team table against hand-worked figures:
//
//	M1 (T1, completed): Lucknow 168/7 (20 ov, 86 min) beat Kanpur 162/9 (20 ov, 89 min)
//	M2 (T1, completed): Agra 140 all out (17.2 ov, 70 min) lost to Lucknow 141/4 (18 ov, 75 min)
//	M3 (T2, completed): Kanpur 150/6 (20 ov) tied with Agra 150/8 (20 ov), no times
//	M4 (T1, in progress): ignored for statistics
//
// Agra's all-out innings counts as 20 overs for net run rate (owner's choice).
func TestStandings(t *testing.T) {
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
	owner, cat, zone, t1, t2 := id(), id(), id(), id(), id()
	lko, knp, agr, win, tie := id(), id(), id(), id(), id()
	err = db.Write(ctx, func(tx store.Tx) error {
		ex := func(q string, args ...any) {
			if err == nil {
				_, err = tx.ExecContext(ctx, q, args...)
			}
		}
		ex(`INSERT INTO competition_categories (id, code, name) VALUES (?, 'U23', 'Under-23')`, cat)
		ex(`INSERT INTO zones (id, code, zone_name) VALUES (?, 'C', 'Central')`, zone)
		ex(`INSERT INTO tournaments (id, name, competition_category_id, owner_user_id) VALUES (?, 'Inter-District U-23', ?, ?), (?, 'Senior Zonal', ?, ?)`, t1, cat, owner, t2, cat, owner)
		ex(`INSERT INTO teams (id, team_name, owner_user_id) VALUES (?, 'Lucknow', ?), (?, 'Kanpur', ?), (?, 'Agra', ?)`, lko, owner, knp, owner, agr, owner)
		ex(`INSERT INTO result_types (id, code, name, requires_winner, allows_margin) VALUES (?, 'WIN', 'Won', 1, 1), (?, 'TIE', 'Tie', 0, 0)`, win, tie)
		match := func(tour, a, b, status string, winner, rt any) string {
			m := id()
			ex(`INSERT INTO matches (id, tournament_id, team_a_id, team_b_id, match_date, owner_user_id, status, winner_team_id, result_type_id, overs_per_innings, zone_id)
				VALUES (?, ?, ?, ?, '2026-12-01', ?, ?, ?, ?, 20, ?)`, m, tour, a, b, owner, status, winner, rt, zone)
			return m
		}
		innings := func(m string, n int, bat, bowl string, runs, balls, wkts int, closure, minutes any) {
			calc, _ := json.Marshal(map[string]any{"grand_total": runs, "balls_for_rate": balls, "computed_wickets": wkts, "duration_from_times": minutes})
			ex(`INSERT INTO innings (id, match_id, innings_number, batting_team_id, bowling_team_id, closure, duration_minutes, status, l_calc)
				VALUES (?, ?, ?, ?, ?, ?, ?, 'closed', ?)`, id(), m, n, bat, bowl, closure, minutes, string(calc))
		}
		m1 := match(t1, lko, knp, "completed", lko, win)
		innings(m1, 1, lko, knp, 168, 120, 7, "overs_complete", 86)
		innings(m1, 2, knp, lko, 162, 120, 9, "overs_complete", 89)
		m2 := match(t1, agr, lko, "completed", lko, win)
		innings(m2, 1, agr, lko, 140, 104, 10, "all_out", 70)
		innings(m2, 2, lko, agr, 141, 108, 4, "target_reached", 75)
		m3 := match(t2, knp, agr, "completed", nil, tie)
		innings(m3, 1, knp, agr, 150, 120, 6, nil, nil)
		innings(m3, 2, agr, knp, 150, 120, 8, nil, nil)
		m4 := match(t1, knp, lko, "in_progress", nil, nil)
		innings(m4, 1, knp, lko, 50, 30, 1, nil, nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	r := Reports{DB: db}
	type want struct {
		team               string
		p, w, l, nd        int
		forOv, againstOv   string
		rr, nrr, rq, orate string
	}
	check := func(label string, f Filters, sort string, wants []want) {
		t.Helper()
		rows, err := r.Standings(ctx, f, sort)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if len(rows) != len(wants) {
			t.Fatalf("%s: %d rows, want %d", label, len(rows), len(wants))
		}
		for i, w := range wants {
			x := rows[i]
			got := want{x.Team, x.Played, x.Won, x.Lost, x.NoDecision, x.OversFor.Overs, x.OversAgainst.Overs,
				x.RunRate.Display, x.NetRunRate.Display, x.RunQuotient.Display, x.OverRate.Display}
			if got != w {
				t.Errorf("%s row %d:\n got %+v\nwant %+v", label, i+1, got, w)
			}
		}
	}
	check("all", Filters{}, "", []want{
		{"Lucknow", 2, 2, 0, 0, "38", "40", "8.13", "0.58", "1.77", "14.09"},
		{"Kanpur", 2, 0, 1, 1, "40", "40", "7.80", "-0.15", "0.98", "13.95"},
		{"Agra", 2, 0, 1, 1, "40", "38", "7.77", "-0.41", "0.55", "14.40"},
	})
	check("tournament 1", Filters{TournamentID: t1}, "net_run_rate", []want{
		{"Lucknow", 2, 2, 0, 0, "38", "40", "8.13", "0.58", "1.77", "14.09"},
		{"Kanpur", 1, 0, 1, 0, "20", "20", "8.10", "-0.30", "0.75", "13.95"},
		{"Agra", 1, 0, 1, 0, "20", "18", "8.08", "-0.83", "0.40", "14.40"},
	})
	if _, err := r.Standings(ctx, Filters{}, "nonsense"); err == nil {
		t.Fatal("unknown sort accepted")
	}
}
