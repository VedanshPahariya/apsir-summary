package core

import (
	"context"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/rules"
)

// MasterKinds maps the binding's kind names to tables (Section 10.2).
var MasterKinds = map[string]string{
	"tournament": "tournaments", "ground": "grounds", "umpire": "umpires", "referee": "referees", "scorer": "scorers",
}

// MasterInput is a ground, umpire, referee or scorer.
type MasterInput struct {
	Name string `json:"name"`
}

// TournamentInput is the editable tournament.
type TournamentInput struct {
	Name                  string  `json:"name"`
	Season                *string `json:"season"`
	CompetitionCategoryID string  `json:"competition_category_id"`
	ZoneID                *string `json:"zone_id"`
	StartDate             *string `json:"start_date"`
	EndDate               *string `json:"end_date"`
}

func simpleTable(kind string) (string, error) {
	t, ok := MasterKinds[kind]
	if !ok || t == "tournaments" {
		return "", apperr.WithMessage(apperr.ValidationFailed, "Unknown master kind.")
	}
	return t, nil
}

// CreateMaster creates a ground, umpire, referee or scorer.
func (e *Env) CreateMaster(ctx context.Context, kind string, in MasterInput) (string, error) {
	table, err := simpleTable(kind)
	if err != nil {
		return "", err
	}
	in.Name = rules.NormalizeName(in.Name)
	if err := rules.ValidateSimpleMaster(rules.SimpleMaster{Name: in.Name}); err != nil {
		return "", err
	}
	id := e.NewID()
	return id, e.Exec(ctx, func(w *Writer) error {
		return w.Create(table, id, map[string]any{"name": in.Name})
	})
}

// UpdateMaster renames a ground, umpire, referee or scorer.
func (e *Env) UpdateMaster(ctx context.Context, kind, id string, in MasterInput) error {
	table, err := simpleTable(kind)
	if err != nil {
		return err
	}
	in.Name = rules.NormalizeName(in.Name)
	if err := rules.ValidateSimpleMaster(rules.SimpleMaster{Name: in.Name}); err != nil {
		return err
	}
	return e.Exec(ctx, func(w *Writer) error {
		row, err := w.requireParentEditable(table, id)
		if err != nil {
			return err
		}
		_ = row
		_, err = w.Update(table, id, map[string]any{"name": in.Name})
		return err
	})
}

func tournamentCols(in TournamentInput) map[string]any {
	return map[string]any{"name": in.Name, "season": in.Season, "competition_category_id": in.CompetitionCategoryID,
		"zone_id": in.ZoneID, "start_date": in.StartDate, "end_date": in.EndDate}
}

func toRulesTournament(in TournamentInput) rules.Tournament {
	return rules.Tournament{Name: in.Name, Season: in.Season, CompetitionCategoryID: in.CompetitionCategoryID,
		ZoneID: in.ZoneID, StartDate: in.StartDate, EndDate: in.EndDate}
}

func blankToNil(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

func normTournament(in TournamentInput) TournamentInput {
	in.Name = rules.NormalizeName(in.Name)
	in.Season, in.ZoneID, in.StartDate, in.EndDate = blankToNil(in.Season), blankToNil(in.ZoneID), blankToNil(in.StartDate), blankToNil(in.EndDate)
	return in
}

// CreateTournament creates a tournament.
func (e *Env) CreateTournament(ctx context.Context, in TournamentInput) (string, error) {
	in = normTournament(in)
	id := e.NewID()
	return id, e.Exec(ctx, func(w *Writer) error {
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		if err := rules.ValidateTournament(toRulesTournament(in), nil, ref); err != nil {
			return err
		}
		return w.Create("tournaments", id, tournamentCols(in))
	})
}

// UpdateTournament edits a tournament.
func (e *Env) UpdateTournament(ctx context.Context, id string, in TournamentInput) error {
	in = normTournament(in)
	return e.Exec(ctx, func(w *Writer) error {
		row, err := w.requireParentEditable("tournaments", id)
		if err != nil {
			return err
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		cur := rules.Tournament{Name: asStr(row["name"]), Season: strPtr(row["season"]), CompetitionCategoryID: asStr(row["competition_category_id"]),
			ZoneID: strPtr(row["zone_id"]), StartDate: strPtr(row["start_date"]), EndDate: strPtr(row["end_date"])}
		if err := rules.ValidateTournament(toRulesTournament(in), &cur, ref); err != nil {
			return err
		}
		_, err = w.Update("tournaments", id, tournamentCols(in))
		return err
	})
}

// DeleteRoot deletes a master, player or team (Section 6.3): owner or Super
// Admin only, never while a live match references it.
func (e *Env) DeleteRoot(ctx context.Context, table, id string) error {
	r, err := resource(table)
	if err != nil || !r.Scoped || r.Match {
		return apperr.WithMessage(apperr.ValidationFailed, "Unknown record type.")
	}
	return e.Exec(ctx, func(w *Writer) error {
		row, err := w.Live(table, id)
		if err != nil {
			return err
		}
		if err := w.requireDeleteRoot(row); err != nil {
			return err
		}
		if err := w.requireNotInUse(table, id); err != nil {
			return err
		}
		return w.Delete(table, id)
	})
}
