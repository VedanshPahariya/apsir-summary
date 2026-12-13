package bindings

import (
	"context"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/query"
)

// ── MasterService ───────────────────────────────────────────────────────

// MasterService covers tournaments, grounds, umpires, referees and scorers.
type MasterService struct{ base }

// List lists one kind ("tournament", "ground", "umpire", "referee", "scorer").
// Example: MasterService.List("ground", {q: "park", limit: 50}) → {items, next_cursor, has_more}
func (s *MasterService) List(ctx context.Context, kind string, q query.ListQuery) (query.Page[query.MasterListItem], error) {
	qq, err := s.q()
	if err != nil {
		return query.Page[query.MasterListItem]{}, err
	}
	p, err := qq.Masters(ctx, kind, q)
	return p, fail(err)
}

// Get returns one master.
// Example: MasterService.Get("ground", "<id>") → {id, name, …}
func (s *MasterService) Get(ctx context.Context, kind, id string) (*query.MasterListItem, error) {
	qq, err := s.q()
	if err != nil {
		return nil, err
	}
	m, err := qq.Master(ctx, kind, id)
	return m, fail(err)
}

// Create creates a ground, umpire, referee or scorer and returns its id.
// Example: MasterService.Create("ground", {name: "Green Park"}) → "0193…"
func (s *MasterService) Create(ctx context.Context, kind string, in core.MasterInput) (string, error) {
	e, err := s.env()
	if err != nil {
		return "", err
	}
	id, err := e.CreateMaster(ctx, kind, in)
	return id, fail(err)
}

// ResolveOrCreate returns the existing ground/umpire/referee/scorer with the
// same normalized name, or creates it. Example: MasterService.ResolveOrCreate("umpire", {name: "R. Kumar"}) → {id: "0193…", created: true}
func (s *MasterService) ResolveOrCreate(ctx context.Context, kind string, in core.ResolveMasterInput) (core.ResolveResult, error) {
	e, err := s.env()
	if err != nil {
		return core.ResolveResult{}, err
	}
	r, err := e.ResolveMaster(ctx, kind, in)
	return r, fail(err)
}

// Update renames a ground, umpire, referee or scorer.
// Example: MasterService.Update("ground", "<id>", {name: "Kamla Club"}) → null
func (s *MasterService) Update(ctx context.Context, kind, id string, in core.MasterInput) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.UpdateMaster(ctx, kind, id, in))
}

// CreateTournament creates a tournament.
// Example: MasterService.CreateTournament({name: "UP T20", competition_category_id: "…"}) → "0193…"
func (s *MasterService) CreateTournament(ctx context.Context, in core.TournamentInput) (string, error) {
	e, err := s.env()
	if err != nil {
		return "", err
	}
	id, err := e.CreateTournament(ctx, in)
	return id, fail(err)
}

// ResolveOrCreateTournament returns the existing tournament with the same
// normalized name, or creates it from the given fields.
// Example: MasterService.ResolveOrCreateTournament({name: "UP T20", competition_category_id: "…"}) → {id: "0193…", created: true}
func (s *MasterService) ResolveOrCreateTournament(ctx context.Context, in core.ResolveTournamentInput) (core.ResolveResult, error) {
	e, err := s.env()
	if err != nil {
		return core.ResolveResult{}, err
	}
	r, err := e.ResolveTournament(ctx, in)
	return r, fail(err)
}

// UpdateTournament edits a tournament.
// Example: MasterService.UpdateTournament("<id>", {name: "UP T20", …}) → null
func (s *MasterService) UpdateTournament(ctx context.Context, id string, in core.TournamentInput) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.UpdateTournament(ctx, id, in))
}

// Delete deletes a master (owner or Super Admin; not while a match uses it).
// Example: MasterService.Delete("ground", "<id>") → null
func (s *MasterService) Delete(ctx context.Context, kind, id string) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	table, ok := core.MasterKinds[kind]
	if !ok {
		return apperr.WithMessage(apperr.ValidationFailed, "Unknown master kind.")
	}
	return fail(e.DeleteRoot(ctx, table, id))
}

// CanEdit says whether a record can be changed, and how.
// Example: MasterService.CanEdit("tournaments", "<id>") → {mode: "direct", reason: "owner"}
func (s *MasterService) CanEdit(ctx context.Context, resourceType, id string) (core.EditMode, error) {
	e, err := s.env()
	if err != nil {
		return core.EditMode{}, err
	}
	m, err := e.CanEdit(ctx, resourceType, id)
	return m, fail(err)
}

// ── PlayerService ───────────────────────────────────────────────────────

// PlayerService covers players and their bowling types.
type PlayerService struct{ base }

// List lists players (filters district_id, zone_id, player_type_id,
// batting_style_id, bowling_type_id, team_id; q).
// Example: PlayerService.List({q: "kumar", filters: {district_id: "…"}}) → {items, …}
func (s *PlayerService) List(ctx context.Context, q query.ListQuery) (query.Page[query.PlayerListItem], error) {
	qq, err := s.q()
	if err != nil {
		return query.Page[query.PlayerListItem]{}, err
	}
	p, err := qq.Players(ctx, q)
	return p, fail(err)
}

// Get returns one player with bowling types and teams.
// Example: PlayerService.Get("<id>") → {id, display_name, bowling_types: […]}
func (s *PlayerService) Get(ctx context.Context, id string) (*query.PlayerDetail, error) {
	qq, err := s.q()
	if err != nil {
		return nil, err
	}
	p, err := qq.Player(ctx, id)
	return p, fail(err)
}

// Create creates a player and returns its id.
// Example: PlayerService.Create({name: "Ravi Kumar", district_id: "…", player_type_id: "…", batting_style_id: "…", age: 21}) → "0193…"
func (s *PlayerService) Create(ctx context.Context, in core.PlayerInput) (string, error) {
	e, err := s.env()
	if err != nil {
		return "", err
	}
	id, err := e.CreatePlayer(ctx, in)
	return id, fail(err)
}

// Update edits a player.
// Example: PlayerService.Update("<id>", {…same shape as Create…}) → null
func (s *PlayerService) Update(ctx context.Context, id string, in core.PlayerInput) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.UpdatePlayer(ctx, id, in))
}

// Delete deletes a player (owner or Super Admin; not while in a match).
// Example: PlayerService.Delete("<id>") → null
func (s *PlayerService) Delete(ctx context.Context, id string) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.DeleteRoot(ctx, "players", id))
}

// SetBowlingTypes replaces the player's 1–2 bowling types.
// Example: PlayerService.SetBowlingTypes("<id>", ["<LAO id>"]) → null
func (s *PlayerService) SetBowlingTypes(ctx context.Context, id string, ids []string) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.SetBowlingTypes(ctx, id, ids))
}

// ── TeamService ─────────────────────────────────────────────────────────

// TeamService covers teams and rosters.
type TeamService struct{ base }

// List lists teams (filters zone_id, district_id; q).
// Example: TeamService.List({q: "kanpur"}) → {items, …}
func (s *TeamService) List(ctx context.Context, q query.ListQuery) (query.Page[query.TeamListItem], error) {
	qq, err := s.q()
	if err != nil {
		return query.Page[query.TeamListItem]{}, err
	}
	p, err := qq.Teams(ctx, q)
	return p, fail(err)
}

// Get returns one team with its roster.
// Example: TeamService.Get("<id>") → {id, team_name, roster: […]}
func (s *TeamService) Get(ctx context.Context, id string) (*query.TeamDetail, error) {
	qq, err := s.q()
	if err != nil {
		return nil, err
	}
	t, err := qq.Team(ctx, id)
	return t, fail(err)
}

// Create creates a team and returns its id.
// Example: TeamService.Create({team_name: "Kanpur XI"}) → "0193…"
func (s *TeamService) Create(ctx context.Context, in core.TeamInput) (string, error) {
	e, err := s.env()
	if err != nil {
		return "", err
	}
	id, err := e.CreateTeam(ctx, in)
	return id, fail(err)
}

// ResolveOrCreate returns the existing team with the same normalized name,
// or creates it. Example: TeamService.ResolveOrCreate({team_name: "Kanpur XI"}) → {id: "0193…", created: true}
func (s *TeamService) ResolveOrCreate(ctx context.Context, in core.ResolveTeamInput) (core.ResolveResult, error) {
	e, err := s.env()
	if err != nil {
		return core.ResolveResult{}, err
	}
	r, err := e.ResolveTeam(ctx, in)
	return r, fail(err)
}

// CreatePlayerForTeam creates a player and adds them to the team's roster in
// one transaction, returning the player id.
// Example: TeamService.CreatePlayerForTeam("<team id>", "<uuid>", {name: "Ravi Kumar", district_id: "…", player_type_id: "…", age: 21}) → "0193…"
func (s *TeamService) CreatePlayerForTeam(ctx context.Context, teamID, playerID string, in core.PlayerInput) (string, error) {
	e, err := s.env()
	if err != nil {
		return "", err
	}
	id, err := e.CreatePlayerForTeam(ctx, teamID, playerID, in)
	return id, fail(err)
}

// Update edits a team.
// Example: TeamService.Update("<id>", {team_name: "Kanpur XI"}) → null
func (s *TeamService) Update(ctx context.Context, id string, in core.TeamInput) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.UpdateTeam(ctx, id, in))
}

// Delete deletes a team.
// Example: TeamService.Delete("<id>") → null
func (s *TeamService) Delete(ctx context.Context, id string) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.DeleteRoot(ctx, "teams", id))
}

// Roster returns a team's roster.
// Example: TeamService.Roster("<team id>") → [{slot: 1, player: {…}}]
func (s *TeamService) Roster(ctx context.Context, teamID string) ([]query.RosterEntry, error) {
	qq, err := s.q()
	if err != nil {
		return nil, err
	}
	r, err := qq.Roster(ctx, teamID)
	return r, fail(err)
}

// AddPlayers adds players in the lowest free slots, all or nothing.
// Example: TeamService.AddPlayers("<team id>", ["<player id>", …]) → null
func (s *TeamService) AddPlayers(ctx context.Context, teamID string, playerIDs []string) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.AddPlayers(ctx, teamID, playerIDs))
}

// SetRosterFlags sets the default captain and wicketkeeper.
// Example: TeamService.SetRosterFlags("<team id>", "<player id>", true, false) → null
func (s *TeamService) SetRosterFlags(ctx context.Context, teamID, playerID string, captain, keeper bool) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.SetRosterFlags(ctx, teamID, playerID, captain, keeper))
}

// RemovePlayer removes a player from the roster.
// Example: TeamService.RemovePlayer("<team id>", "<player id>") → null
func (s *TeamService) RemovePlayer(ctx context.Context, teamID, playerID string) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.RemovePlayer(ctx, teamID, playerID))
}
