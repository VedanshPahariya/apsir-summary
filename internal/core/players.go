package core

import (
	"context"
	"time"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/rules"
)

// PlayerInput is the editable player (BE §10.9).
type PlayerInput struct {
	Name           string   `json:"name"`
	DistrictID     string   `json:"district_id"`
	ZoneID         *string  `json:"zone_id"`
	PlayerTypeID   string   `json:"player_type_id"`
	BattingStyleID *string  `json:"batting_style_id"`
	BowlingTypeIDs []string `json:"bowling_type_ids"`
	Age            int      `json:"age"`
	DateOfBirth    *string  `json:"date_of_birth"`
}

func (in PlayerInput) norm() PlayerInput {
	in.Name = rules.NormalizeName(in.Name)
	in.ZoneID, in.BattingStyleID, in.DateOfBirth = blankToNil(in.ZoneID), blankToNil(in.BattingStyleID), blankToNil(in.DateOfBirth)
	if in.BowlingTypeIDs == nil {
		in.BowlingTypeIDs = []string{}
	}
	return in
}

func (in PlayerInput) rules() rules.Player {
	return rules.Player{Name: in.Name, DistrictID: in.DistrictID, ZoneID: in.ZoneID, PlayerTypeID: in.PlayerTypeID,
		BattingStyleID: in.BattingStyleID, BowlingTypeIDs: in.BowlingTypeIDs, Age: in.Age, DateOfBirth: in.DateOfBirth}
}

func (in PlayerInput) cols() map[string]any {
	return map[string]any{"name": in.Name, "district_id": in.DistrictID, "zone_id": in.ZoneID, "player_type_id": in.PlayerTypeID,
		"batting_style_id": in.BattingStyleID, "age": in.Age, "date_of_birth": in.DateOfBirth}
}

// today is the local date used for date-of-birth checks.
func (w *Writer) today() time.Time {
	t := w.env.Clock.Now()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// CreatePlayer creates a player. display_name is the plain name until the
// server returns the real one (BE §9.6 step 8).
func (e *Env) CreatePlayer(ctx context.Context, in PlayerInput) (string, error) {
	in = in.norm()
	id := e.NewID()
	return id, e.Exec(ctx, func(w *Writer) error {
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		if err := rules.ValidatePlayer(in.rules(), nil, ref, w.today()); err != nil {
			return err
		}
		cols := in.cols()
		cols["display_name"] = in.Name
		if err := w.Create("players", id, cols); err != nil {
			return err
		}
		return w.syncBowlingTypes(id, in.BowlingTypeIDs)
	})
}

func (w *Writer) currentBowlingTypes(playerID string) ([]string, error) {
	rows, err := w.Rows(`SELECT bowling_type_id FROM player_bowling_types WHERE player_id = ? AND deleted_at IS NULL ORDER BY slot`, playerID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, asStr(r["bowling_type_id"]))
	}
	return out, nil
}

func (w *Writer) loadPlayerInput(row Row) (rules.Player, error) {
	bts, err := w.currentBowlingTypes(asStr(row["id"]))
	if err != nil {
		return rules.Player{}, err
	}
	return rules.Player{Name: asStr(row["name"]), DistrictID: asStr(row["district_id"]), ZoneID: strPtr(row["zone_id"]),
		PlayerTypeID: asStr(row["player_type_id"]), BattingStyleID: strPtr(row["batting_style_id"]), BowlingTypeIDs: bts,
		Age: int(asInt(row["age"])), DateOfBirth: strPtr(row["date_of_birth"])}, nil
}

// UpdatePlayer edits a player and its bowling types.
func (e *Env) UpdatePlayer(ctx context.Context, id string, in PlayerInput) error {
	in = in.norm()
	return e.Exec(ctx, func(w *Writer) error {
		row, err := w.requireParentEditable("players", id)
		if err != nil {
			return err
		}
		cur, err := w.loadPlayerInput(row)
		if err != nil {
			return err
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		if err := rules.ValidatePlayer(in.rules(), &cur, ref, w.today()); err != nil {
			return err
		}
		if _, err := w.Update("players", id, in.cols()); err != nil {
			return err
		}
		return w.syncBowlingTypes(id, in.BowlingTypeIDs)
	})
}

// SetBowlingTypes replaces a player's 1–2 bowling types (slot 1 = primary).
func (e *Env) SetBowlingTypes(ctx context.Context, id string, ids []string) error {
	return e.Exec(ctx, func(w *Writer) error {
		row, err := w.requireParentEditable("players", id)
		if err != nil {
			return err
		}
		p, err := w.loadPlayerInput(row)
		if err != nil {
			return err
		}
		cur := p
		p.BowlingTypeIDs = ids
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		if err := rules.ValidatePlayer(p, &cur, ref, w.today()); err != nil {
			return err
		}
		return w.syncBowlingTypes(id, ids)
	})
}

func (w *Writer) syncBowlingTypes(playerID string, ids []string) error {
	if len(ids) > 2 {
		return apperr.New(apperr.TooManyBowlingTypes)
	}
	existing, err := w.Rows(`SELECT id, bowling_type_id FROM player_bowling_types WHERE player_id = ? AND deleted_at IS NULL`, playerID)
	if err != nil {
		return err
	}
	byType := map[string]string{}
	for _, r := range existing {
		byType[asStr(r["bowling_type_id"])] = asStr(r["id"])
	}
	entries := make([]sectionEntry, len(ids))
	for i, bt := range ids {
		entries[i] = sectionEntry{ID: byType[bt], Cols: map[string]any{"bowling_type_id": bt, "slot": i + 1}}
	}
	_, _, err = w.replaceSection(sectionSpec{table: "player_bowling_types", parentCol: "player_id", parentID: playerID,
		slotCol: "slot", uniqueCols: []string{"bowling_type_id"}}, entries)
	return err
}
