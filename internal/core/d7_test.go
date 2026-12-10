package core

import (
	"errors"
	"testing"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/store"
)

func code(err error) apperr.Code {
	if err == nil {
		return ""
	}
	return apperr.From(err).Code
}

func TestD7T1S1_FailedCommandLeavesNothing(t *testing.T) {
	for _, step := range []string{"rows", "outbox", "revision", "calc"} {
		t.Run(step, func(t *testing.T) {
			h := newHarness(t)
			f := h.buildMatch(false)
			before := h.count("SELECT count(*) FROM outbox") + 1000*h.count("SELECT count(*) FROM local_revisions") + 100000*h.count("SELECT count(*) FROM innings")
			h.env.FailAfter = func(s string) error {
				if s == step {
					return errors.New("injected at " + s)
				}
				return nil
			}
			_, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 1, BattingTeamID: f.teamA, StartedAt: sp("10:00")})
			if err == nil {
				t.Fatal("injected failure did not fail the command")
			}
			after := h.count("SELECT count(*) FROM outbox") + 1000*h.count("SELECT count(*) FROM local_revisions") + 100000*h.count("SELECT count(*) FROM innings")
			if after != before {
				t.Fatalf("failure at %s left rows behind (%d -> %d)", step, before, after)
			}
			if st := asStr(h.row("matches", f.match)["status"]); st != "draft" {
				t.Fatalf("status changed to %s", st)
			}
		})
	}
}

func TestD7T1S2_OutboxCoalescing(t *testing.T) {
	h := newHarness(t)
	ground := func() string {
		id, err := h.env.CreateMaster(h.ctx, "ground", MasterInput{Name: "Green Park"})
		h.must(err)
		return id
	}

	t.Run("none + create = create with every field", func(t *testing.T) {
		id := ground()
		ob := h.outbox("grounds", id)
		if len(ob) != 1 || ob[0]["op"] != "create" || fieldsOf(ob[0])["name"] != "Green Park" || ob[0]["base_version"] != nil {
			t.Fatalf("%+v", ob)
		}
		if r := h.row("grounds", id); r["l_sync_state"] != "pending" || r["l_access_reason"] != "local" || asInt(r["version"]) != 0 {
			t.Fatalf("row %+v", r)
		}
	})
	t.Run("create + update = one create", func(t *testing.T) {
		id := ground()
		h.must(h.env.UpdateMaster(h.ctx, "ground", id, MasterInput{Name: "Kamla Club"}))
		ob := h.outbox("grounds", id)
		if len(ob) != 1 || ob[0]["op"] != "create" || fieldsOf(ob[0])["name"] != "Kamla Club" {
			t.Fatalf("%+v", ob)
		}
	})
	t.Run("create + delete = both cancelled, row gone", func(t *testing.T) {
		id := ground()
		h.must(h.env.DeleteRoot(h.ctx, "grounds", id))
		if len(h.outbox("grounds", id)) != 0 || h.row("grounds", id) != nil {
			t.Fatal("create+delete left something")
		}
	})
	t.Run("none + update = update with diff only", func(t *testing.T) {
		id, err := h.env.CreateTournament(h.ctx, TournamentInput{Name: "Cup", Season: sp("2026"), CompetitionCategoryID: ref("competition_categories", "INTER_ZONAL")})
		h.must(err)
		h.confirmAll()
		h.must(h.env.UpdateTournament(h.ctx, id, TournamentInput{Name: "Cup", Season: sp("2027"), CompetitionCategoryID: ref("competition_categories", "INTER_ZONAL")}))
		ob := h.outbox("tournaments", id)
		last := ob[len(ob)-1]
		f := fieldsOf(last)
		if last["op"] != "update" || len(f) != 1 || f["season"] != "2027" {
			t.Fatalf("%+v", f)
		}
		if h.count("SELECT count(*) FROM row_shadows WHERE resource_id = ?", id) != 1 {
			t.Fatal("no shadow saved")
		}
	})
	t.Run("update + update merges, later wins; revert cancels", func(t *testing.T) {
		id := ground()
		h.confirmAll()
		h.must(h.env.UpdateMaster(h.ctx, "ground", id, MasterInput{Name: "A Ground"}))
		h.must(h.env.UpdateMaster(h.ctx, "ground", id, MasterInput{Name: "B Ground"}))
		pending := h.rows(`SELECT * FROM outbox WHERE resource_id = ? AND status = 'pending'`, id)
		if len(pending) != 1 || fieldsOf(pending[0])["name"] != "B Ground" {
			t.Fatalf("%+v", pending)
		}
		h.must(h.env.UpdateMaster(h.ctx, "ground", id, MasterInput{Name: "Green Park"})) // back to the shadow
		if n := h.count(`SELECT count(*) FROM outbox WHERE resource_id = ? AND status = 'pending'`, id); n != 0 {
			t.Fatalf("revert left %d pending", n)
		}
		r := h.row("grounds", id)
		if r["l_sync_state"] != "synced" || h.count("SELECT count(*) FROM row_shadows WHERE resource_id = ?", id) != 0 {
			t.Fatalf("revert: %v shadow=%d", r["l_sync_state"], h.count("SELECT count(*) FROM row_shadows WHERE resource_id = ?", id))
		}
	})
	t.Run("update + delete = delete without fields; then anything is READ_ONLY", func(t *testing.T) {
		id := ground()
		h.confirmAll()
		h.must(h.env.UpdateMaster(h.ctx, "ground", id, MasterInput{Name: "Changed"}))
		h.must(h.env.DeleteRoot(h.ctx, "grounds", id))
		pending := h.rows(`SELECT * FROM outbox WHERE resource_id = ? AND status = 'pending'`, id)
		if len(pending) != 1 || pending[0]["op"] != "delete" || pending[0]["fields"] != nil {
			t.Fatalf("%+v", pending)
		}
		// The row is soft-deleted, so a further edit finds nothing to edit.
		if c := code(h.env.UpdateMaster(h.ctx, "ground", id, MasterInput{Name: "Again"})); c != apperr.NotFound {
			t.Fatalf("edit after delete: %s", c)
		}
	})
	t.Run("none + delete = delete", func(t *testing.T) {
		id := ground()
		h.confirmAll()
		h.must(h.env.DeleteRoot(h.ctx, "grounds", id))
		pending := h.rows(`SELECT * FROM outbox WHERE resource_id = ? AND status = 'pending'`, id)
		if len(pending) != 1 || pending[0]["op"] != "delete" {
			t.Fatalf("%+v", pending)
		}
		if h.row("grounds", id)["deleted_at"] == nil {
			t.Fatal("not soft-deleted")
		}
	})
	t.Run("sent mutation + change = new pending mutation", func(t *testing.T) {
		id := ground()
		h.markSent("grounds", id)
		h.must(h.env.UpdateMaster(h.ctx, "ground", id, MasterInput{Name: "While Sending"}))
		all := h.rows(`SELECT op, status FROM outbox WHERE resource_id = ? ORDER BY seq`, id)
		if len(all) != 2 || all[0]["status"] != "in_flight" || all[1]["status"] != "pending" || all[1]["op"] != "update" {
			t.Fatalf("%+v", all)
		}
		// A sent mutation is frozen: its fields are unchanged.
		frozen := h.rows(`SELECT fields FROM outbox WHERE resource_id = ? AND status = 'in_flight'`, id)
		if fieldsOf(frozen[0])["name"] != "Green Park" {
			t.Fatal("sent mutation was modified")
		}
	})
}

func TestD7T1S3_MutationsCarryOnlyAllowedFields(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(true)
	inn, err := h.env.CreateInnings(h.ctx, f.match, InningsInput{InningsNumber: 1, BattingTeamID: f.teamA, Overs: sp("19.4")})
	h.must(err)
	h.must(h.env.ReplaceBowling(h.ctx, inn, []BowlingEntryInput{{BowlingOrder: 1, PlayerID: f.playersB[0], Overs: "4.2"}}))
	h.must(h.env.ReplaceFallOfWickets(h.ctx, inn, []FOWInput{{WicketNumber: 1, Score: 5, Over: sp("1.3")}}))
	for _, m := range h.rows(`SELECT resource_type, fields FROM outbox WHERE fields IS NOT NULL`) {
		table := asStr(m["resource_type"])
		allowed := map[string]bool{}
		for _, c := range Resources[table].PushFields {
			allowed[PushName(table, c)] = true
		}
		for k := range fieldsOf(m) {
			if !allowed[k] {
				t.Errorf("%s mutation carries %q", table, k)
			}
			if NeverSent[k] {
				t.Errorf("%s mutation carries never-sent %q", table, k)
			}
		}
	}
	bowl := h.rows(`SELECT fields FROM outbox WHERE resource_type = 'bowling_entries'`)
	if fieldsOf(bowl[0])["overs"] != "4.2" {
		t.Fatalf("bowling overs not sent as notation: %v", fieldsOf(bowl[0]))
	}
	if fow := h.rows(`SELECT fields FROM outbox WHERE resource_type = 'fall_of_wickets'`); fieldsOf(fow[0])["over"] != "1.3" {
		t.Fatalf("fow over: %v", fieldsOf(fow[0]))
	}
	if r := h.rows(`SELECT legal_balls FROM bowling_entries`); asInt(r[0]["legal_balls"]) != 26 {
		t.Fatal(`"4.2" not stored as 26 balls`)
	}
	m := h.rows(`SELECT fields FROM outbox WHERE resource_type = 'matches'`)
	if _, has := fieldsOf(m[0])["status"]; has {
		t.Fatal("match status was pushed")
	}
}

func TestD7T1S4_AccessAndCanEdit(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(false)
	setAccess := func(table, id, level, reason string, stub int) {
		h.must(h.db.Write(h.ctx, func(tx store.Tx) error {
			_, err := tx.ExecContext(h.ctx, "UPDATE "+table+" SET l_access_level = ?, l_access_reason = ?, l_is_stub = ? WHERE id = ?", level, reason, stub, id)
			return err
		}))
	}
	setAccess("teams", f.teamB, "view", "dependency", 0)
	if c := code(h.env.UpdateTeam(h.ctx, f.teamB, TeamInput{TeamName: "Renamed"})); c != apperr.ReadOnly {
		t.Fatalf("dependency edit: %s", c)
	}
	m, err := h.env.CanEdit(h.ctx, "teams", f.teamB)
	h.must(err)
	if m.Mode != ModeReadOnly {
		t.Fatalf("CanEdit dependency = %+v", m)
	}
	setAccess("players", f.playersB[0], "view", "stub", 1)
	if c := code(h.env.UpdatePlayer(h.ctx, f.playersB[0], PlayerInput{Name: "X Y", DistrictID: ref("districts", "Agra (dev)"),
		PlayerTypeID: ref("player_types", "BATTER"), BattingStyleID: sp(ref("batting_styles", "LHB")), Age: 30})); c != apperr.ReadOnly {
		t.Fatalf("stub edit: %s", c)
	}
	// A master used by a live match.
	if c := code(h.env.DeleteRoot(h.ctx, "tournaments", f.tournament)); c != apperr.ResourceInUse {
		t.Fatalf("in-use delete: %s", c)
	}
	// Delete by a non-owner.
	g, err := h.env.CreateMaster(h.ctx, "ground", MasterInput{Name: "Owned Ground"})
	h.must(err)
	h.confirmAll()
	h.must(h.db.Write(h.ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(h.ctx, "UPDATE grounds SET owner_user_id = ? WHERE id = ?", otherUser, g)
		return err
	}))
	if c := code(h.env.DeleteRoot(h.ctx, "grounds", g)); c != apperr.Forbidden {
		t.Fatalf("non-owner delete: %s", c)
	}
	h.sess.Roles = []string{"super_admin"}
	h.must(h.env.DeleteRoot(h.ctx, "grounds", g))
}

func TestD7T2S1_MasterCommandsExactOutbox(t *testing.T) {
	h := newHarness(t)
	for _, kind := range []string{"ground", "umpire", "referee", "scorer"} {
		id, err := h.env.CreateMaster(h.ctx, kind, MasterInput{Name: "  Ram   Kumar  "})
		h.must(err)
		table := MasterKinds[kind]
		r := h.row(table, id)
		if r["name"] != "Ram Kumar" || r["owner_user_id"] != testUser || r["created_device_id"] != testDevice {
			t.Fatalf("%s row %+v", kind, r)
		}
		ob := h.outbox(table, id)
		if len(ob) != 1 || asStr(ob[0]["fields"]) != `{"name":"Ram Kumar"}` || ob[0]["root_type"] != table || ob[0]["root_id"] != id {
			t.Fatalf("%s outbox %+v", kind, ob[0])
		}
	}
	if c := code(func() error { _, err := h.env.CreateMaster(h.ctx, "ground", MasterInput{Name: "x"}); return err }()); c != apperr.LocalValidation {
		t.Fatalf("short name: %s", c)
	}
	_, err := h.env.CreateTournament(h.ctx, TournamentInput{Name: "Zonal Cup", CompetitionCategoryID: ref("competition_categories", "ZONE")})
	if e := apperr.From(err); e.Code != apperr.LocalValidation || e.Details["zone_id"] == nil {
		t.Fatalf("zone rule: %+v", e)
	}
	id, err := h.env.CreateTournament(h.ctx, TournamentInput{Name: "Zonal Cup", CompetitionCategoryID: ref("competition_categories", "ZONE"),
		ZoneID: sp(ref("zones", "DEV_KANPUR")), StartDate: sp("2026-12-01"), EndDate: sp("2026-12-20")})
	h.must(err)
	f := fieldsOf(h.outbox("tournaments", id)[0])
	want := map[string]any{"name": "Zonal Cup", "season": nil, "competition_category_id": ref("competition_categories", "ZONE"),
		"zone_id": ref("zones", "DEV_KANPUR"), "start_date": "2026-12-01", "end_date": "2026-12-20"}
	if len(f) != len(want) {
		t.Fatalf("fields %v", f)
	}
	for k, v := range want {
		if f[k] != v {
			t.Errorf("%s = %v, want %v", k, f[k], v)
		}
	}
}

func TestD7T2S2_PlayerCommands(t *testing.T) {
	h := newHarness(t)
	bowler := PlayerInput{Name: "Kuldeep  Yadav", DistrictID: ref("districts", "Kanpur Nagar (dev)"), PlayerTypeID: ref("player_types", "BOWLER"), Age: 28}
	if c := code(func() error { _, err := h.env.CreatePlayer(h.ctx, bowler); return err }()); c != apperr.LocalValidation {
		t.Fatalf("bowler without types: %s", c)
	}
	bowler.BowlingTypeIDs = []string{ref("bowling_types", "LAC"), ref("bowling_types", "LAO"), ref("bowling_types", "RAOB")}
	if c := code(func() error { _, err := h.env.CreatePlayer(h.ctx, bowler); return err }()); c != apperr.TooManyBowlingTypes {
		t.Fatalf("third type: %s", c)
	}
	bowler.BowlingTypeIDs = bowler.BowlingTypeIDs[:2]
	id, err := h.env.CreatePlayer(h.ctx, bowler)
	h.must(err)
	r := h.row("players", id)
	if r["display_name"] != "Kuldeep Yadav" || r["l_sync_state"] != "pending" || r["name_seq"] != nil {
		t.Fatalf("new player %+v", r)
	}
	pbt := h.rows(`SELECT bowling_type_id, slot FROM player_bowling_types WHERE player_id = ? AND deleted_at IS NULL ORDER BY slot`, id)
	if len(pbt) != 2 || pbt[0]["bowling_type_id"] != ref("bowling_types", "LAC") || asInt(pbt[1]["slot"]) != 2 {
		t.Fatalf("bowling types %+v", pbt)
	}
	// Swap primary and secondary after sync: never two rows in one slot.
	h.confirmAll()
	h.must(h.env.SetBowlingTypes(h.ctx, id, []string{ref("bowling_types", "LAO"), ref("bowling_types", "LAC")}))
	pbt = h.rows(`SELECT bowling_type_id FROM player_bowling_types WHERE player_id = ? AND deleted_at IS NULL ORDER BY slot`, id)
	if pbt[0]["bowling_type_id"] != ref("bowling_types", "LAO") || pbt[1]["bowling_type_id"] != ref("bowling_types", "LAC") {
		t.Fatalf("swap %+v", pbt)
	}
	replayOnServer(t, h, "player_bowling_types", "player_id", "slot", "bowling_type_id")
}

func TestD7T2S3_RosterCommands(t *testing.T) {
	h := newHarness(t)
	team, err := h.env.CreateTeam(h.ctx, TeamInput{TeamName: "Meerut Mavericks"})
	h.must(err)
	var ps []string
	for i := 0; i < 21; i++ {
		p, err := h.env.CreatePlayer(h.ctx, PlayerInput{Name: "P " + itoa(i), DistrictID: ref("districts", "Agra (dev)"),
			PlayerTypeID: ref("player_types", "BATTER"), BattingStyleID: sp(ref("batting_styles", "RHB")), Age: 20})
		h.must(err)
		ps = append(ps, p)
	}
	h.must(h.env.AddPlayers(h.ctx, team, ps[:20]))
	if c := code(h.env.AddPlayers(h.ctx, team, ps[20:])); c != apperr.TeamFull {
		t.Fatalf("21st: %s", c)
	}
	if n := h.count(`SELECT count(*) FROM team_players WHERE team_id = ? AND deleted_at IS NULL`, team); n != 20 {
		t.Fatalf("roster %d", n)
	}
	h.must(h.env.SetRosterFlags(h.ctx, team, ps[0], true, false))
	h.must(h.env.SetRosterFlags(h.ctx, team, ps[1], true, true))
	caps := h.rows(`SELECT player_id FROM team_players WHERE team_id = ? AND is_default_captain = 1`, team)
	if len(caps) != 1 || caps[0]["player_id"] != ps[1] {
		t.Fatalf("captains %+v", caps)
	}
	// Removing frees the slot for the 21st player.
	h.must(h.env.RemovePlayer(h.ctx, team, ps[5]))
	h.must(h.env.AddPlayers(h.ctx, team, ps[20:]))
	r := h.rows(`SELECT slot FROM team_players WHERE team_id = ? AND player_id = ?`, team, ps[20])
	if asInt(r[0]["slot"]) != 6 {
		t.Fatalf("lowest free slot not reused: %v", r)
	}
}

func TestD7T2S4_DeleteSemantics(t *testing.T) {
	h := newHarness(t)
	id, err := h.env.CreateTeam(h.ctx, TeamInput{TeamName: "Temp Team"})
	h.must(err)
	h.must(h.env.DeleteRoot(h.ctx, "teams", id))
	if n := h.count(`SELECT count(*) FROM outbox WHERE status NOT IN ('cancelled')`); n != 0 {
		t.Fatalf("outbox not empty after create+delete: %d", n)
	}
	id2, err := h.env.CreateTeam(h.ctx, TeamInput{TeamName: "Synced Team"})
	h.must(err)
	h.confirmAll()
	h.must(h.env.DeleteRoot(h.ctx, "teams", id2))
	if h.count(`SELECT count(*) FROM teams WHERE deleted_at IS NULL AND id = ?`, id2) != 0 {
		t.Fatal("deleted team still visible")
	}
}
