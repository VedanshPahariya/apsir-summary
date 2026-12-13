package core

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/upca/cricketsummary/internal/clock"
	"github.com/upca/cricketsummary/internal/devseed"
	"github.com/upca/cricketsummary/internal/store"
)

const (
	testUser   = "0193b5e8-7c1a-7f00-8000-0000000000aa"
	otherUser  = "0193b5e8-7c1a-7f00-8000-0000000000bb"
	testDevice = "0193b5e8-7c1a-7f00-8000-0000000000dd"
)

type harness struct {
	t       *testing.T
	ctx     context.Context
	db      *store.DB
	env     *Env
	sess    Session
	commits [][]Change
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "upca.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(ctx, store.MigrateOptions{AppVersion: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := devseed.Seed(ctx, db, devseed.Options{UserID: testUser, UserName: "Tester"}); err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, ctx: ctx, db: db, sess: Session{UserID: testUser, ServerDeviceID: testDevice, Roles: []string{"user"}}}
	h.env = NewEnv(db, func() (Session, error) { return h.sess, nil })
	h.env.Clock = clock.NewFake(time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC))
	h.env.OnCommit = func(c []Change) { h.commits = append(h.commits, c) }
	return h
}

func (h *harness) must(err error) {
	h.t.Helper()
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) row(table, id string) Row {
	h.t.Helper()
	r, err := loadRow(h.ctx, h.db.Reader(), table, id)
	h.must(err)
	return r
}

func (h *harness) rows(q string, args ...any) []Row {
	h.t.Helper()
	r, err := queryRows(h.ctx, h.db.Reader(), q, args...)
	h.must(err)
	return r
}

func (h *harness) count(q string, args ...any) int {
	h.t.Helper()
	var n int
	h.must(h.db.Reader().QueryRowContext(h.ctx, q, args...).Scan(&n))
	return n
}

// outbox returns non-cancelled mutations for a resource in seq order.
func (h *harness) outbox(table, id string) []Row {
	return h.rows(`SELECT * FROM outbox WHERE resource_type = ? AND resource_id = ? AND status <> 'cancelled' ORDER BY seq`, table, id)
}

func fieldsOf(r Row) map[string]any {
	m := map[string]any{}
	if r["fields"] != nil {
		_ = json.Unmarshal([]byte(asStr(r["fields"])), &m)
	}
	return m
}

// confirm simulates the server applying every pending mutation: outbox rows
// become applied, rows become synced at version 1 with owner access.
func (h *harness) confirmAll() {
	h.t.Helper()
	h.must(h.db.Write(h.ctx, func(tx store.Tx) error {
		rows, err := queryRows(h.ctx, tx, `SELECT DISTINCT resource_type, resource_id FROM outbox WHERE status IN ('pending','in_flight','deferred')`)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(h.ctx, `UPDATE outbox SET status = 'applied', resulting_version = 1, first_sent_at = coalesce(first_sent_at, 'x'), batch_id = coalesce(batch_id, 'b')
			WHERE status IN ('pending','in_flight','deferred')`); err != nil {
			return err
		}
		for _, r := range rows {
			if _, err := tx.ExecContext(h.ctx, "UPDATE "+ident(asStr(r["resource_type"]))+` SET l_sync_state = 'synced', l_dirty_fields = '[]',
				version = max(version, 1), l_access_level = 'edit', l_access_reason = 'owner' WHERE id = ?`, r["resource_id"]); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(h.ctx, `DELETE FROM row_shadows`)
		return err
	}))
	// Server gives the creating device the lock (BE §8.6).
	h.must(h.db.Write(h.ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(h.ctx, `UPDATE matches SET locked_device_id = ? WHERE l_access_reason = 'owner' AND created_device_id = ?`, testDevice, testDevice)
		return err
	}))
}

// markSent marks a record's pending mutations as sent (in a batch, no result yet).
func (h *harness) markSent(table, id string) {
	h.t.Helper()
	h.must(h.db.Write(h.ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(h.ctx, `UPDATE outbox SET status = 'in_flight', batch_id = 'b1', first_sent_at = 'now'
			WHERE resource_type = ? AND resource_id = ? AND status = 'pending'`, table, id)
		return err
	}))
}

func ref(table, code string) string { return devseed.ID(table, code) }

func sp(s string) *string { return &s }
func ip(n int) *int       { return &n }

// matchFixture builds two teams of 11 with rosters and squads, a tournament
// and a match, all confirmed by the "server" unless keepPending.
type matchFixture struct {
	tournament, teamA, teamB, match string
	ground                          string
	playersA, playersB              []string
}

func (h *harness) buildMatch(keepPending bool) matchFixture {
	h.t.Helper()
	var f matchFixture
	var err error
	f.tournament, err = h.env.CreateTournament(h.ctx, TournamentInput{Name: "UP T20 League", CompetitionCategoryID: ref("competition_categories", "INTER_DISTRICT")})
	h.must(err)
	mk := func(name string) (string, []string) {
		team, err := h.env.CreateTeam(h.ctx, TeamInput{TeamName: name})
		h.must(err)
		var ps []string
		for i := 0; i < 11; i++ {
			p, err := h.env.CreatePlayer(h.ctx, PlayerInput{Name: name + " Player " + itoa(i+1), DistrictID: ref("districts", "Kanpur Nagar (dev)"),
				PlayerTypeID: ref("player_types", "BATTER"), BattingStyleID: sp(ref("batting_styles", "RHB")), Age: 20 + i})
			h.must(err)
			ps = append(ps, p)
		}
		h.must(h.env.AddPlayers(h.ctx, team, ps))
		return team, ps
	}
	f.teamA, f.playersA = mk("Kanpur")
	f.teamB, f.playersB = mk("Lucknow")
	f.ground, err = h.env.CreateMaster(h.ctx, "ground", MasterInput{Name: "Harness Ground"})
	h.must(err)
	f.match, err = h.env.CreateMatch(h.ctx, MatchHeaderInput{TournamentID: f.tournament, TeamAID: f.teamA, TeamBID: f.teamB,
		MatchDate: "2026-12-01", OversPerInnings: ip(20), TossWinnerTeamID: sp(f.teamA), TossDecision: sp("bat"), GroundID: sp(f.ground)})
	h.must(err)
	h.must(h.env.SetSquad(h.ctx, f.match, f.teamA, f.playersA))
	h.must(h.env.SetSquad(h.ctx, f.match, f.teamB, f.playersB))
	if !keepPending {
		h.confirmAll()
	}
	return f
}
