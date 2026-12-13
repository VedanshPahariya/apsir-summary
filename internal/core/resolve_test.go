package core

import "testing"

// Resolve-or-create (the creatable combobox commands): exact normalized
// reuse, near-match creates new, invalid input inserts nothing, and a retry
// with the same client id returns the same row.

func TestResolveMasterCreatesThenReuses(t *testing.T) {
	h := newHarness(t)
	before := h.count(`SELECT count(*) FROM grounds WHERE name = 'Green Park Resolve Test'`)

	r1, err := h.env.ResolveMaster(h.ctx, "ground", ResolveMasterInput{Name: "  Green   Park Resolve Test "})
	h.must(err)
	if !r1.Created || r1.ID == "" {
		t.Fatalf("first resolve = %+v, want created with id", r1)
	}
	if got := h.count(`SELECT count(*) FROM grounds WHERE name = 'Green Park Resolve Test'`); got != before+1 {
		t.Fatalf("grounds after create = %d, want %d", got, before+1)
	}
	if rows := h.outbox("grounds", r1.ID); len(rows) != 1 {
		t.Fatalf("outbox for created ground = %d rows, want 1 create mutation", len(rows))
	}

	// Same name, different case/spacing: reuse, insert nothing.
	r2, err := h.env.ResolveMaster(h.ctx, "ground", ResolveMasterInput{Name: "green park resolve test"})
	h.must(err)
	if r2.Created || r2.ID != r1.ID {
		t.Fatalf("exact-match resolve = %+v, want reuse of %s", r2, r1.ID)
	}
	if got := h.count(`SELECT count(*) FROM grounds WHERE name = 'Green Park Resolve Test'`); got != before+1 {
		t.Fatalf("grounds after reuse = %d, want %d (no duplicate)", got, before+1)
	}

	// Near-match is a different name: creates a new record.
	r3, err := h.env.ResolveMaster(h.ctx, "ground", ResolveMasterInput{Name: "Green Park Resolve Test 2"})
	h.must(err)
	if !r3.Created || r3.ID == r1.ID {
		t.Fatalf("near-match resolve = %+v, want new record", r3)
	}

	// Retry with the same client id returns the same row, creates nothing.
	intent := h.env.NewID()
	r4, err := h.env.ResolveMaster(h.ctx, "umpire", ResolveMasterInput{ID: intent, Name: "Resolve Umpire"})
	h.must(err)
	r5, err := h.env.ResolveMaster(h.ctx, "umpire", ResolveMasterInput{ID: intent, Name: "Resolve Umpire"})
	h.must(err)
	if !r4.Created || r5.Created || r5.ID != intent {
		t.Fatalf("client-id retry = %+v then %+v, want create then reuse of intent id", r4, r5)
	}

	// Invalid name inserts nothing.
	if _, err := h.env.ResolveMaster(h.ctx, "ground", ResolveMasterInput{Name: "x"}); err == nil {
		t.Fatal("short name resolved without error")
	}
	if got := h.count(`SELECT count(*) FROM grounds WHERE name = 'x'`); got != 0 {
		t.Fatalf("invalid ground was inserted (%d rows)", got)
	}
}

func TestResolveTournamentReuseAndValidation(t *testing.T) {
	h := newHarness(t)
	cat := ref("competition_categories", "INTER_DISTRICT")

	r1, err := h.env.ResolveTournament(h.ctx, ResolveTournamentInput{Name: "Resolve T20 Trophy", CompetitionCategoryID: cat})
	h.must(err)
	if !r1.Created {
		t.Fatalf("first tournament resolve = %+v, want created", r1)
	}

	// Exact reuse wins even when the caller supplies no category this time.
	r2, err := h.env.ResolveTournament(h.ctx, ResolveTournamentInput{Name: "resolve t20 trophy"})
	h.must(err)
	if r2.Created || r2.ID != r1.ID {
		t.Fatalf("tournament reuse = %+v, want reuse of %s", r2, r1.ID)
	}

	// New name without a category: rejected, nothing inserted.
	if _, err := h.env.ResolveTournament(h.ctx, ResolveTournamentInput{Name: "Resolve No Category Cup"}); err == nil {
		t.Fatal("category-less tournament resolved without error")
	}
	if got := h.count(`SELECT count(*) FROM tournaments WHERE name = 'Resolve No Category Cup'`); got != 0 {
		t.Fatalf("invalid tournament was inserted (%d rows)", got)
	}

	// Zone category without a zone: rejected; with a zone: created.
	zoneCat := ref("competition_categories", "ZONE")
	if _, err := h.env.ResolveTournament(h.ctx, ResolveTournamentInput{Name: "Resolve Zone Cup", CompetitionCategoryID: zoneCat}); err == nil {
		t.Fatal("zone-less zone-category tournament resolved without error")
	}
	r3, err := h.env.ResolveTournament(h.ctx, ResolveTournamentInput{Name: "Resolve Zone Cup", CompetitionCategoryID: zoneCat, ZoneID: sp(ref("zones", "DEV_KANPUR"))})
	h.must(err)
	if !r3.Created {
		t.Fatalf("zone tournament resolve = %+v, want created", r3)
	}
}

func TestResolveTeamCreatesThenReuses(t *testing.T) {
	h := newHarness(t)
	r1, err := h.env.ResolveTeam(h.ctx, ResolveTeamInput{TeamName: "Resolve XI"})
	h.must(err)
	if !r1.Created {
		t.Fatalf("first team resolve = %+v, want created", r1)
	}
	r2, err := h.env.ResolveTeam(h.ctx, ResolveTeamInput{TeamName: "  resolve   xi "})
	h.must(err)
	if r2.Created || r2.ID != r1.ID {
		t.Fatalf("team reuse = %+v, want reuse of %s", r2, r1.ID)
	}
	if got := h.count(`SELECT count(*) FROM teams WHERE team_name = 'Resolve XI' AND deleted_at IS NULL`); got != 1 {
		t.Fatalf("Resolve XI rows = %d, want exactly 1", got)
	}
}

func validPlayer(name string) PlayerInput {
	return PlayerInput{Name: name, DistrictID: ref("districts", "Kanpur Nagar (dev)"),
		PlayerTypeID: ref("player_types", "BATTER"), BattingStyleID: sp(ref("batting_styles", "RHB")), Age: 21}
}

func TestCreatePlayerForTeamAtomic(t *testing.T) {
	h := newHarness(t)
	team, err := h.env.CreateTeam(h.ctx, TeamInput{TeamName: "Atomic XI"})
	h.must(err)

	intent := h.env.NewID()
	pid, err := h.env.CreatePlayerForTeam(h.ctx, team, intent, validPlayer("Atomic Player"))
	h.must(err)
	if pid != intent {
		t.Fatalf("player id = %s, want client intent %s", pid, intent)
	}
	if got := h.count(`SELECT count(*) FROM team_players WHERE team_id = ? AND player_id = ? AND deleted_at IS NULL`, team, pid); got != 1 {
		t.Fatalf("roster entries = %d, want 1", got)
	}
	// Retry with the same intent id: same player, still one roster row.
	pid2, err := h.env.CreatePlayerForTeam(h.ctx, team, intent, validPlayer("Atomic Player"))
	h.must(err)
	if pid2 != pid || h.count(`SELECT count(*) FROM team_players WHERE team_id = ? AND player_id = ? AND deleted_at IS NULL`, team, pid) != 1 {
		t.Fatalf("retry = %s with roster count not 1", pid2)
	}

	// Invalid player: nothing inserted on either side.
	badID := h.env.NewID()
	bad := validPlayer("Bad Age Player")
	bad.Age = 999
	if _, err := h.env.CreatePlayerForTeam(h.ctx, team, badID, bad); err == nil {
		t.Fatal("invalid player created without error")
	}
	if row := h.row("players", badID); row != nil {
		t.Fatal("invalid player row exists after failed create")
	}
	if got := h.count(`SELECT count(*) FROM team_players WHERE team_id = ? AND deleted_at IS NULL`, team); got != 1 {
		t.Fatalf("roster after failed create = %d, want 1", got)
	}
}

func TestCreatePlayerForTeamFullRoster(t *testing.T) {
	h := newHarness(t)
	team, err := h.env.CreateTeam(h.ctx, TeamInput{TeamName: "Full XI"})
	h.must(err)
	for i := 0; i < 20; i++ {
		pid := h.env.NewID()
		if _, err := h.env.CreatePlayerForTeam(h.ctx, team, pid, validPlayer("Full Player")); err != nil {
			t.Fatalf("adding player %d: %v", i+1, err)
		}
	}
	extra := h.env.NewID()
	if _, err := h.env.CreatePlayerForTeam(h.ctx, team, extra, validPlayer("Twenty First")); err == nil {
		t.Fatal("21st roster player created without error")
	}
	if row := h.row("players", extra); row != nil {
		t.Fatal("21st player row exists after TEAM_FULL rejection")
	}
	if got := h.count(`SELECT count(*) FROM team_players WHERE team_id = ? AND deleted_at IS NULL`, team); got != 20 {
		t.Fatalf("roster = %d, want 20", got)
	}
}

// A match summary cannot be created (or its header edited) without overs, a
// ground, the toss winner and the toss decision; rejected attempts insert
// and change nothing.
func TestMatchHeaderRequiresCompleteFields(t *testing.T) {
	h := newHarness(t)
	f := h.buildMatch(true)
	base := func() MatchHeaderInput {
		return MatchHeaderInput{TournamentID: f.tournament, TeamAID: f.teamA, TeamBID: f.teamB,
			MatchDate: "2026-12-04", OversPerInnings: ip(20), TossWinnerTeamID: sp(f.teamA), TossDecision: sp("bat"), GroundID: sp(f.ground)}
	}
	matches := func() int { return h.count(`SELECT count(*) FROM matches WHERE deleted_at IS NULL`) }
	before := matches()

	mutations := map[string]func(*MatchHeaderInput){
		"no overs":         func(in *MatchHeaderInput) { in.OversPerInnings = nil },
		"no ground":        func(in *MatchHeaderInput) { in.GroundID = nil },
		"no toss winner":   func(in *MatchHeaderInput) { in.TossWinnerTeamID = nil },
		"no toss decision": func(in *MatchHeaderInput) { in.TossDecision = nil },
		"overs zero":       func(in *MatchHeaderInput) { in.OversPerInnings = ip(0) },
		"overs too many":   func(in *MatchHeaderInput) { in.OversPerInnings = ip(1000) },
	}
	for name, mutate := range mutations {
		in := base()
		mutate(&in)
		if _, err := h.env.CreateMatch(h.ctx, in); err == nil {
			t.Fatalf("%s: match created without complete header", name)
		}
		if got := matches(); got != before {
			t.Fatalf("%s: match count = %d, want %d (nothing inserted)", name, got, before)
		}
		// Edit is held to the same standard.
		if err := h.env.UpdateMatchHeader(h.ctx, f.match, in); err == nil {
			t.Fatalf("%s: header update accepted incomplete header", name)
		}
	}

	// The complete header creates and updates fine (sanity).
	id, err := h.env.CreateMatch(h.ctx, base())
	h.must(err)
	if got := matches(); got != before+1 {
		t.Fatalf("complete create: matches = %d, want %d", got, before+1)
	}
	if err := h.env.UpdateMatchHeader(h.ctx, id, base()); err != nil {
		t.Fatalf("complete update rejected: %v", err)
	}
}
