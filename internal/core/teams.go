package core

import (
	"context"
	"sort"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/rules"
)

// TeamInput is the editable team (BE §10.10).
type TeamInput struct {
	TeamName   string  `json:"team_name"`
	ShortName  *string `json:"short_name"`
	ZoneID     *string `json:"zone_id"`
	DistrictID *string `json:"district_id"`
}

func (in TeamInput) norm() TeamInput {
	in.TeamName = rules.NormalizeName(in.TeamName)
	if in.ShortName != nil {
		s := rules.NormalizeName(*in.ShortName)
		in.ShortName = &s
	}
	in.ShortName, in.ZoneID, in.DistrictID = blankToNil(in.ShortName), blankToNil(in.ZoneID), blankToNil(in.DistrictID)
	return in
}

func (in TeamInput) cols() map[string]any {
	return map[string]any{"team_name": in.TeamName, "short_name": in.ShortName, "zone_id": in.ZoneID, "district_id": in.DistrictID}
}

// CreateTeam creates a team.
func (e *Env) CreateTeam(ctx context.Context, in TeamInput) (string, error) {
	in = in.norm()
	id := e.NewID()
	return id, e.Exec(ctx, func(w *Writer) error {
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		if err := rules.ValidateTeam(rules.Team{TeamName: in.TeamName, ShortName: in.ShortName, ZoneID: in.ZoneID, DistrictID: in.DistrictID}, nil, ref); err != nil {
			return err
		}
		return w.Create("teams", id, in.cols())
	})
}

// UpdateTeam edits a team.
func (e *Env) UpdateTeam(ctx context.Context, id string, in TeamInput) error {
	in = in.norm()
	return e.Exec(ctx, func(w *Writer) error {
		row, err := w.requireParentEditable("teams", id)
		if err != nil {
			return err
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		cur := rules.Team{TeamName: asStr(row["team_name"]), ShortName: strPtr(row["short_name"]), ZoneID: strPtr(row["zone_id"]), DistrictID: strPtr(row["district_id"])}
		if err := rules.ValidateTeam(rules.Team{TeamName: in.TeamName, ShortName: in.ShortName, ZoneID: in.ZoneID, DistrictID: in.DistrictID}, &cur, ref); err != nil {
			return err
		}
		_, err = w.Update("teams", id, in.cols())
		return err
	})
}

func (w *Writer) roster(teamID string) (map[string]Row, error) {
	rows, err := w.Rows(`SELECT * FROM team_players WHERE team_id = ? AND deleted_at IS NULL`, teamID)
	if err != nil {
		return nil, err
	}
	out := map[string]Row{}
	for _, r := range rows {
		out[asStr(r["player_id"])] = r
	}
	return out, nil
}

// AddPlayers adds players to a roster in the lowest free slots, all or
// nothing; the 21st player adds nobody (BE §9.7).
func (e *Env) AddPlayers(ctx context.Context, teamID string, playerIDs []string) error {
	return e.Exec(ctx, func(w *Writer) error {
		if _, err := w.requireParentEditable("teams", teamID); err != nil {
			return err
		}
		ros, err := w.roster(teamID)
		if err != nil {
			return err
		}
		existing := map[string]int{}
		for pid, r := range ros {
			existing[pid] = int(asInt(r["slot"]))
		}
		slots, err := rules.PlanSlotAdd(rules.CodeTeamFull, "player_ids", existing, playerIDs)
		if err != nil {
			return err
		}
		var c rules.Collector
		for i, pid := range playerIDs {
			p, err := w.Get("players", pid)
			if err != nil {
				return err
			}
			if p == nil || p["deleted_at"] != nil {
				c.Add("player_ids."+itoa(i), "This player does not exist.")
			}
		}
		if err := c.Err(); err != nil {
			return err
		}
		for _, pid := range playerIDs {
			if err := w.Create("team_players", w.NewID(), map[string]any{"team_id": teamID, "player_id": pid, "slot": slots[pid],
				"is_default_captain": 0, "is_default_wicketkeeper": 0}); err != nil {
				return err
			}
		}
		return nil
	})
}

// CreatePlayerForTeam creates a player and puts them on the team's roster in
// the lowest free slot, in one transaction (the squad picker's add-player).
// playerID is the client-generated id for the create intent: retrying with
// the same id after an ambiguous failure returns the same player (adding the
// roster slot if that part had not committed). A full roster (BE §9.7)
// rejects before anything is inserted.
func (e *Env) CreatePlayerForTeam(ctx context.Context, teamID, playerID string, in PlayerInput) (string, error) {
	in = in.norm()
	var c rules.Collector
	checkClientID(&c, playerID)
	if err := c.Err(); err != nil {
		return "", err
	}
	id := playerID
	err := e.Exec(ctx, func(w *Writer) error {
		if _, err := w.requireParentEditable("teams", teamID); err != nil {
			return err
		}
		ros, err := w.roster(teamID)
		if err != nil {
			return err
		}
		if id == "" {
			id = w.NewID()
		}
		if _, onRoster := ros[id]; onRoster {
			return nil // retry of a committed intent
		}
		existing := map[string]int{}
		for pid, r := range ros {
			existing[pid] = int(asInt(r["slot"]))
		}
		slots, err := rules.PlanSlotAdd(rules.CodeTeamFull, "player_ids", existing, []string{id})
		if err != nil {
			return err
		}
		if row, err := w.Get("players", id); err != nil {
			return err
		} else if row != nil && row["deleted_at"] == nil {
			// Player exists (earlier attempt) but is not rostered: just add the slot.
			return w.Create("team_players", w.NewID(), map[string]any{"team_id": teamID, "player_id": id, "slot": slots[id],
				"is_default_captain": 0, "is_default_wicketkeeper": 0})
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		if err := rules.ValidatePlayer(in.rules(), nil, ref, w.today()); err != nil {
			return err
		}
		cols := in.cols()
		cols["display_name"] = in.Name // plain until the server allocates the real display name (BE §9.6)
		if err := w.Create("players", id, cols); err != nil {
			return err
		}
		if err := w.syncBowlingTypes(id, in.BowlingTypeIDs); err != nil {
			return err
		}
		return w.Create("team_players", w.NewID(), map[string]any{"team_id": teamID, "player_id": id, "slot": slots[id],
			"is_default_captain": 0, "is_default_wicketkeeper": 0})
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// SetRosterFlags sets the default captain and wicketkeeper flags; setting a
// flag clears it on every other roster row (one of each per team).
func (e *Env) SetRosterFlags(ctx context.Context, teamID, playerID string, captain, keeper bool) error {
	return e.Exec(ctx, func(w *Writer) error {
		if _, err := w.requireParentEditable("teams", teamID); err != nil {
			return err
		}
		ros, err := w.roster(teamID)
		if err != nil {
			return err
		}
		target, ok := ros[playerID]
		if !ok {
			return apperr.WithDetails(apperr.LocalValidation, map[string][]string{"player_id": {"This player is not on the team."}})
		}
		pids := make([]string, 0, len(ros))
		for pid := range ros {
			pids = append(pids, pid)
		}
		sort.Strings(pids)
		// Clear the others first so the server never sees two of a kind.
		for _, pid := range pids {
			if pid == playerID {
				continue
			}
			clear := map[string]any{}
			if captain && asInt(ros[pid]["is_default_captain"]) == 1 {
				clear["is_default_captain"] = 0
			}
			if keeper && asInt(ros[pid]["is_default_wicketkeeper"]) == 1 {
				clear["is_default_wicketkeeper"] = 0
			}
			if len(clear) > 0 {
				if _, err := w.Update("team_players", asStr(ros[pid]["id"]), clear); err != nil {
					return err
				}
			}
		}
		_, err = w.Update("team_players", asStr(target["id"]), map[string]any{"is_default_captain": captain, "is_default_wicketkeeper": keeper})
		return err
	})
}

// RemovePlayer removes a player from a roster.
func (e *Env) RemovePlayer(ctx context.Context, teamID, playerID string) error {
	return e.Exec(ctx, func(w *Writer) error {
		if _, err := w.requireParentEditable("teams", teamID); err != nil {
			return err
		}
		ros, err := w.roster(teamID)
		if err != nil {
			return err
		}
		r, ok := ros[playerID]
		if !ok {
			return apperr.New(apperr.NotFound)
		}
		return w.Delete("team_players", asStr(r["id"]))
	})
}

func itoa(n int) string {
	return asStr(int64(n))
}
