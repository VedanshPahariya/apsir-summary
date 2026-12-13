package core

import (
	"context"

	"github.com/google/uuid"

	"github.com/upca/cricketsummary/internal/rules"
)

// Resolve* are the type-to-create commands behind the creatable comboboxes in
// the match flow: the user types a name, and on blur/Enter the record is
// created immediately — unless a live record with the same normalized name
// already exists, in which case that record is reused and nothing is
// inserted. Matching is exact after normalization (trim + collapse spaces,
// case-insensitive); near-matches are never merged. The optional client ID
// makes a retry of the same intent (double blur/Enter, lost response)
// idempotent: a live row with that ID is returned as-is.

// ResolveResult reports the resolved record and whether this call created it.
type ResolveResult struct {
	ID      string `json:"id"`
	Created bool   `json:"created"`
}

// ResolveMasterInput is a ground, umpire, referee or scorer to resolve by name.
type ResolveMasterInput struct {
	ID   string `json:"id,omitempty"` // client-generated UUID for the create intent; "" lets Go generate one
	Name string `json:"name"`
}

// ResolveTournamentInput is a tournament to resolve by name. The remaining
// fields are only used when a new tournament must be created.
type ResolveTournamentInput struct {
	ID                    string  `json:"id,omitempty"`
	Name                  string  `json:"name"`
	Season                *string `json:"season"`
	CompetitionCategoryID string  `json:"competition_category_id"`
	ZoneID                *string `json:"zone_id"`
	StartDate             *string `json:"start_date"`
	EndDate               *string `json:"end_date"`
}

// ResolveTeamInput is a team to resolve by name.
type ResolveTeamInput struct {
	ID         string  `json:"id,omitempty"`
	TeamName   string  `json:"team_name"`
	ShortName  *string `json:"short_name"`
	ZoneID     *string `json:"zone_id"`
	DistrictID *string `json:"district_id"`
}

func checkClientID(c *rules.Collector, id string) {
	if id == "" {
		return
	}
	if _, err := uuid.Parse(id); err != nil {
		c.Add("id", "The id is not a valid UUID.")
	}
}

// findExactName returns the id of a live, non-stub row whose name column
// equals the normalized name case-insensitively. Table and column come from
// internal constants only, never from the caller.
func (w *Writer) findExactName(table, col, name string) (string, bool, error) {
	rows, err := w.Rows("SELECT id FROM "+ident(table)+" WHERE "+ident(col)+" = ? COLLATE NOCASE AND deleted_at IS NULL AND l_is_stub = 0 ORDER BY created_at, id LIMIT 1", name)
	if err != nil {
		return "", false, err
	}
	if len(rows) == 0 {
		return "", false, nil
	}
	return asStr(rows[0]["id"]), true, nil
}

// resolvedByID returns the result when a live row already carries the client
// ID (a retry of an intent that already committed).
func (w *Writer) resolvedByID(table, id string) (ResolveResult, bool, error) {
	if id == "" {
		return ResolveResult{}, false, nil
	}
	row, err := w.Get(table, id)
	if err != nil {
		return ResolveResult{}, false, err
	}
	if row != nil && row["deleted_at"] == nil && asInt(row["l_is_stub"]) == 0 {
		return ResolveResult{ID: id, Created: false}, true, nil
	}
	return ResolveResult{}, false, nil
}

func intentID(w *Writer, id string) string {
	if id != "" {
		return id
	}
	return w.NewID()
}

// ResolveMaster resolves a ground, umpire, referee or scorer by name:
// reuse on exact normalized match, otherwise create.
func (e *Env) ResolveMaster(ctx context.Context, kind string, in ResolveMasterInput) (ResolveResult, error) {
	table, err := simpleTable(kind)
	if err != nil {
		return ResolveResult{}, err
	}
	name := rules.NormalizeName(in.Name)
	var c rules.Collector
	checkClientID(&c, in.ID)
	if err := rules.ValidateSimpleMaster(rules.SimpleMaster{Name: name}); err != nil {
		return ResolveResult{}, err
	}
	if err := c.Err(); err != nil {
		return ResolveResult{}, err
	}
	var res ResolveResult
	err = e.Exec(ctx, func(w *Writer) error {
		if r, ok, err := w.resolvedByID(table, in.ID); err != nil {
			return err
		} else if ok {
			res = r
			return nil
		}
		if id, ok, err := w.findExactName(table, "name", name); err != nil {
			return err
		} else if ok {
			res = ResolveResult{ID: id}
			return nil
		}
		id := intentID(w, in.ID)
		if err := w.Create(table, id, map[string]any{"name": name}); err != nil {
			return err
		}
		res = ResolveResult{ID: id, Created: true}
		return nil
	})
	return res, err
}

// ResolveTournament resolves a tournament by name: reuse on exact normalized
// match (the category fields are then ignored), otherwise validate and create.
func (e *Env) ResolveTournament(ctx context.Context, in ResolveTournamentInput) (ResolveResult, error) {
	tin := normTournament(TournamentInput{
		Name: in.Name, Season: in.Season, CompetitionCategoryID: in.CompetitionCategoryID,
		ZoneID: in.ZoneID, StartDate: in.StartDate, EndDate: in.EndDate,
	})
	var c rules.Collector
	checkClientID(&c, in.ID)
	if err := c.Err(); err != nil {
		return ResolveResult{}, err
	}
	var res ResolveResult
	err := e.Exec(ctx, func(w *Writer) error {
		if r, ok, err := w.resolvedByID("tournaments", in.ID); err != nil {
			return err
		} else if ok {
			res = r
			return nil
		}
		if id, ok, err := w.findExactName("tournaments", "name", tin.Name); err != nil {
			return err
		} else if ok {
			res = ResolveResult{ID: id}
			return nil
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		if err := rules.ValidateTournament(toRulesTournament(tin), nil, ref); err != nil {
			return err
		}
		id := intentID(w, in.ID)
		if err := w.Create("tournaments", id, tournamentCols(tin)); err != nil {
			return err
		}
		res = ResolveResult{ID: id, Created: true}
		return nil
	})
	return res, err
}

// ResolveTeam resolves a team by name: reuse on exact normalized match,
// otherwise validate and create.
func (e *Env) ResolveTeam(ctx context.Context, in ResolveTeamInput) (ResolveResult, error) {
	tin := TeamInput{
		TeamName: in.TeamName, ShortName: in.ShortName, ZoneID: in.ZoneID, DistrictID: in.DistrictID,
	}.norm()
	var c rules.Collector
	checkClientID(&c, in.ID)
	if err := c.Err(); err != nil {
		return ResolveResult{}, err
	}
	var res ResolveResult
	err := e.Exec(ctx, func(w *Writer) error {
		if r, ok, err := w.resolvedByID("teams", in.ID); err != nil {
			return err
		} else if ok {
			res = r
			return nil
		}
		if id, ok, err := w.findExactName("teams", "team_name", tin.TeamName); err != nil {
			return err
		} else if ok {
			res = ResolveResult{ID: id}
			return nil
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		if err := rules.ValidateTeam(rules.Team{TeamName: tin.TeamName, ShortName: tin.ShortName, ZoneID: tin.ZoneID, DistrictID: tin.DistrictID}, nil, ref); err != nil {
			return err
		}
		id := intentID(w, in.ID)
		if err := w.Create("teams", id, tin.cols()); err != nil {
			return err
		}
		res = ResolveResult{ID: id, Created: true}
		return nil
	})
	return res, err
}
