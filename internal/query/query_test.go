package query_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/upca/cricketsummary/internal/clock"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/devseed"
	"github.com/upca/cricketsummary/internal/query"
	"github.com/upca/cricketsummary/internal/store"
)

const user = "0193b5e8-7c1a-7f00-8000-0000000000aa"

type fx struct {
	ctx context.Context
	db  *store.DB
	env *core.Env
	q   query.Queries
}

func setup(t *testing.T) *fx {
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
	if err := devseed.Seed(ctx, db, devseed.Options{UserID: user, UserName: "T"}); err != nil {
		t.Fatal(err)
	}
	env := core.NewEnv(db, func() (core.Session, error) {
		return core.Session{UserID: user, ServerDeviceID: "dev-1", Roles: []string{"user"}}, nil
	})
	env.Clock = clock.NewFake(time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
	return &fx{ctx: ctx, db: db, env: env, q: query.Queries{DB: db}}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sp(s string) *string { return &s }
func ip(n int) *int       { return &n }

func TestD10T1S1_ListsFiltersAndPaging(t *testing.T) {
	f := setup(t)
	tour, err := f.env.CreateTournament(f.ctx, core.TournamentInput{Name: "Paging Cup", CompetitionCategoryID: devseed.ID("competition_categories", "INTER_DISTRICT")})
	must(t, err)
	var teams []string
	for i := 0; i < 5; i++ {
		id, err := f.env.CreateTeam(f.ctx, core.TeamInput{TeamName: "Team " + string(rune('A'+i))})
		must(t, err)
		teams = append(teams, id)
	}
	ground, err := f.env.CreateMaster(f.ctx, "ground", core.MasterInput{Name: "Paging Ground"})
	must(t, err)
	// 23 matches on distinct dates, team 0 plays in all.
	for d := 1; d <= 23; d++ {
		_, err := f.env.CreateMatch(f.ctx, core.MatchHeaderInput{TournamentID: tour, TeamAID: teams[0], TeamBID: teams[1+d%4],
			MatchDate: "2026-11-" + twoDigit(d), OversPerInnings: ip(20), TossWinnerTeamID: &teams[0], TossDecision: sp("bat"), GroundID: &ground})
		must(t, err)
	}
	seen := map[string]bool{}
	var dates []string
	cur := ""
	for pages := 0; ; pages++ {
		p, err := f.q.Matches(f.ctx, query.ListQuery{Limit: 10, Cursor: cur})
		must(t, err)
		for _, m := range p.Items {
			if seen[m.ID] {
				t.Fatalf("duplicate %s across pages", m.ID)
			}
			seen[m.ID] = true
			dates = append(dates, m.MatchDate)
		}
		if !p.HasMore {
			break
		}
		cur = p.NextCursor
	}
	if len(seen) != 23 {
		t.Fatalf("paged %d matches, want 23", len(seen))
	}
	for i := 1; i < len(dates); i++ {
		if dates[i] > dates[i-1] {
			t.Fatalf("not sorted by -match_date: %v", dates)
		}
	}
	p, err := f.q.Matches(f.ctx, query.ListQuery{Filters: map[string]string{"team_id": teams[2], "date_from": "2026-11-05", "date_to": "2026-11-15"}})
	must(t, err)
	for _, m := range p.Items {
		if m.TeamB.ID != teams[2] || m.MatchDate < "2026-11-05" || m.MatchDate > "2026-11-15" {
			t.Fatalf("filter leak %+v", m)
		}
	}
	if len(p.Items) == 0 {
		t.Fatal("filter returned nothing")
	}
	p, err = f.q.Matches(f.ctx, query.ListQuery{Q: "team c"})
	must(t, err)
	if len(p.Items) == 0 {
		t.Fatal("search by team name found nothing")
	}
	if _, err := f.q.Matches(f.ctx, query.ListQuery{Sort: "drop table"}); err == nil {
		t.Fatal("unknown sort accepted")
	}
	if _, err := f.q.Matches(f.ctx, query.ListQuery{Filters: map[string]string{"owner_user_id": "x"}}); err == nil {
		t.Fatal("unknown filter accepted")
	}
	if p, _ := f.q.Matches(f.ctx, query.ListQuery{Limit: 1000}); len(p.Items) != 23 {
		t.Fatalf("limit clamp: %d", len(p.Items))
	}
	tp, err := f.q.Teams(f.ctx, query.ListQuery{Q: "%"}) // LIKE wildcards are escaped
	must(t, err)
	if len(tp.Items) != 0 {
		t.Fatalf("wildcard not escaped: %d", len(tp.Items))
	}
	d, err := f.q.DashboardSummary(f.ctx, nil)
	must(t, err)
	if d.Matches != 23 || d.Teams != 5 || d.Tournaments != 1 || d.MatchesByStatus["draft"] != 23 || !d.SnapshotComplete || d.PendingChanges == 0 {
		t.Fatalf("dashboard %+v", d)
	}
	ref, err := f.q.AllReference(f.ctx, false)
	must(t, err)
	if len(ref.DismissalTypes) != 12 || len(ref.BowlingTypes) != 8 || ref.DismissalTypes[2].Flags["fielder_must_be_keeper"] != true {
		t.Fatalf("reference %d %d %+v", len(ref.DismissalTypes), len(ref.BowlingTypes), ref.DismissalTypes[2])
	}
}

func twoDigit(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func TestD10T1S2_ScorecardReadModel(t *testing.T) {
	f := setup(t)
	tour, _ := f.env.CreateTournament(f.ctx, core.TournamentInput{Name: "Card Cup", CompetitionCategoryID: devseed.ID("competition_categories", "INTER_DISTRICT")})
	mk := func(name string) (string, []string) {
		team, err := f.env.CreateTeam(f.ctx, core.TeamInput{TeamName: name})
		must(t, err)
		var ps []string
		for i := 0; i < 11; i++ {
			p, err := f.env.CreatePlayer(f.ctx, core.PlayerInput{Name: name + " P" + string(rune('a'+i)), DistrictID: devseed.ID("districts", "Agra (dev)"),
				PlayerTypeID: devseed.ID("player_types", "BATTER"), BattingStyleID: sp(devseed.ID("batting_styles", "RHB")), Age: 25})
			must(t, err)
			ps = append(ps, p)
		}
		must(t, f.env.AddPlayers(f.ctx, team, ps))
		return team, ps
	}
	ta, pa := mk("Agra Kings")
	tb, pb := mk("Bareilly Bulls")
	ground, err := f.env.CreateMaster(f.ctx, "ground", core.MasterInput{Name: "Card Ground"})
	must(t, err)
	m, err := f.env.CreateMatch(f.ctx, core.MatchHeaderInput{TournamentID: tour, TeamAID: ta, TeamBID: tb, MatchDate: "2026-12-05", OversPerInnings: ip(20),
		TossWinnerTeamID: &ta, TossDecision: sp("bat"), GroundID: &ground})
	must(t, err)
	must(t, f.env.SetSquad(f.ctx, m, ta, pa))
	must(t, f.env.SetSquad(f.ctx, m, tb, pb))
	inn, err := f.env.CreateInnings(f.ctx, m, core.InningsInput{InningsNumber: 1, BattingTeamID: ta, Overs: sp("2"), StartedAt: sp("10:00")})
	must(t, err)
	must(t, f.env.ReplaceBatting(f.ctx, inn, []core.BattingEntryInput{
		{BattingPosition: 1, PlayerID: pa[0], DismissalTypeID: sp(devseed.ID("dismissal_types", "BOWLED")), BowlerPlayerID: &pb[0], Runs: 8, Balls: ip(6), Fours: 2},
		{BattingPosition: 2, PlayerID: pa[1], DismissalTypeID: sp(devseed.ID("dismissal_types", "NOT_OUT")), Runs: 4, Balls: ip(6)},
		{BattingPosition: 3, PlayerID: pa[2]},
	}))
	must(t, f.env.ReplaceBowling(f.ctx, inn, []core.BowlingEntryInput{{BowlingOrder: 1, PlayerID: pb[0], Overs: "2", RunsConceded: 12, Wickets: 1}}))
	sc0, err := f.q.Scorecard(f.ctx, m)
	must(t, err)
	must(t, f.env.ReplaceFallOfWickets(f.ctx, inn, []core.FOWInput{{WicketNumber: 1, Score: 8, Over: sp("1"), OutgoingBattingEntryID: &sc0.Innings[0].Batting[0].ID}}))

	sc, err := f.q.Scorecard(f.ctx, m)
	must(t, err)
	if sc.Match.TeamA.Name != "Agra Kings" || sc.Match.Tournament.Name != "Card Cup" || len(sc.Squads) != 2 || len(sc.Squads[0].Players) != 11 {
		t.Fatalf("header/squads %+v", sc.Match)
	}
	iv := sc.Innings[0]
	if len(iv.Batting) != 3 || !iv.Batting[2].DidNotBat || iv.Batting[0].HowOut.Name != "Bowled" || iv.Batting[0].Bowler.ID != pb[0] {
		t.Fatalf("batting %+v", iv.Batting)
	}
	if iv.Batting[0].StrikeRate.Display != "133.33" || iv.Bowling[0].Overs.Overs != "2" || iv.Bowling[0].Economy.Display != "6.00" {
		t.Fatalf("row figures %+v %+v", iv.Batting[0].StrikeRate, iv.Bowling[0])
	}
	if len(iv.FallOfWickets) != 1 || iv.FallOfWickets[0].OGBat == nil || *iv.FallOfWickets[0].OGBat != 1 || iv.FallOfWickets[0].Over.Overs != "1" {
		t.Fatalf("FOW %+v", iv.FallOfWickets)
	}
	s := iv.Summary
	if s.GrandTotal.Display != "12" || s.GrandTotal.Source != "local" || s.RunRate.Display != "6.00" || !s.RunRate.Provisional || s.RunRate.FormulaSet != "be_v1" {
		t.Fatalf("summary %+v", s)
	}
	if !iv.Dirty || !sc.HasUnsyncedChanges || !sc.Provisional {
		t.Fatal("dirty/unsynced flags")
	}
	codes := map[string]bool{}
	for _, f := range sc.Findings {
		codes[f.Code] = true
	}
	if !codes["RESULT_MISSING"] || codes["BOWLING_RUNS_MISMATCH"] {
		t.Fatalf("findings %+v", sc.Findings)
	}
	// Clean innings with server caches show source "server".
	must(t, f.db.Write(f.ctx, func(tx store.Tx) error {
		for _, q := range []string{
			"UPDATE outbox SET status = 'applied'",
			"UPDATE innings SET l_sync_state = 'synced', runs_by_bat = 12, extras_total = 0, grand_total = 12, computed_wickets = 1",
			"UPDATE batting_entries SET l_sync_state = 'synced'", "UPDATE bowling_entries SET l_sync_state = 'synced'",
			"UPDATE fall_of_wickets SET l_sync_state = 'synced'",
		} {
			if _, err := tx.ExecContext(f.ctx, q); err != nil {
				return err
			}
		}
		return nil
	}))
	sc, err = f.q.Scorecard(f.ctx, m)
	must(t, err)
	if g := sc.Innings[0].Summary.GrandTotal; g.Source != "server" || g.Display != "12" {
		t.Fatalf("clean innings total %+v", g)
	}
	if _, err := f.q.Scorecard(f.ctx, "00000000-0000-0000-0000-000000000000"); err == nil {
		t.Fatal("missing match found")
	}
}

// The scorecard runs a fixed number of SQL statements, none inside a loop.
func TestD10T1S2_ScorecardQueryCount(t *testing.T) {
	src, err := os.ReadFile("scorecard.go")
	must(t, err)
	n := len(regexp.MustCompile(`\.(QueryContext|QueryRowContext)\(`).FindAllIndex(src, -1))
	if n > 12 {
		t.Fatalf("scorecard issues %d statements, budget 12", n)
	}
	if strings.Contains(string(src), "for rows.Next() {\n\t\trows2") {
		t.Fatal("query inside a row loop")
	}
}

// Regression: the outbox and conflict views page without an "id" column.
func TestSyncViewsPage(t *testing.T) {
	f := setup(t)
	for _, n := range []string{"Green Park", "Ekana"} {
		if _, err := f.env.CreateMaster(f.ctx, "ground", core.MasterInput{Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	p1, err := f.q.Outbox(f.ctx, []string{"pending"}, "", query.ListQuery{Limit: 1})
	if err != nil || !p1.HasMore {
		t.Fatalf("outbox page 1: %v %+v", err, p1)
	}
	p2, err := f.q.Outbox(f.ctx, []string{"pending"}, "", query.ListQuery{Limit: 1, Cursor: p1.NextCursor})
	if err != nil || len(p2.Items) != 1 || p2.Items[0].MutationID == p1.Items[0].MutationID {
		t.Fatalf("outbox page 2: %v %+v", err, p2)
	}
	if _, err := f.q.Conflicts(f.ctx, []string{"auto_resolved"}, "", query.ListQuery{Limit: 1}); err != nil {
		t.Fatalf("conflicts: %v", err)
	}
}
