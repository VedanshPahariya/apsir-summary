package core

import (
	"context"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/rules"
)

// Edit modes (Section 6.3–6.4).
const (
	ModeDirect   = "direct"
	ModeReview   = "review"
	ModeReadOnly = "read_only"
)

// EditMode is returned by CanEdit so the UI can explain before typing.
type EditMode struct {
	Mode   string `json:"mode"`
	Reason string `json:"reason"`
}

func baseEditable(s Session, row Row) (bool, string) {
	switch {
	case asInt(row["l_is_stub"]) == 1:
		return false, "stub"
	case s.SuperAdmin():
		return true, "super_admin"
	case asStr(row["l_access_reason"]) == "local":
		return true, "local"
	case asStr(row["l_access_level"]) == "edit":
		return true, asStr(row["l_access_reason"])
	}
	return false, asStr(row["l_access_reason"])
}

// editMode computes the mode for any writable row: match children inherit
// from their match, roster and bowling-type rows from their root.
func (w *Writer) editMode(table string, row Row) (EditMode, error) {
	rootType, rootID, err := w.rootOf(table, row)
	if err != nil {
		return EditMode{}, err
	}
	root := row
	if rootID != asStr(row["id"]) {
		if root, err = w.Get(rootType, rootID); err != nil {
			return EditMode{}, err
		}
		if root == nil {
			return EditMode{ModeReadOnly, "missing"}, nil
		}
	}
	return modeFor(w.sess, rootType, root), nil
}

func modeFor(s Session, rootType string, root Row) EditMode {
	ok, reason := baseEditable(s, root)
	if !ok {
		return EditMode{ModeReadOnly, reason}
	}
	if rootType != "matches" {
		return EditMode{ModeDirect, reason}
	}
	switch {
	case asStr(root["l_access_reason"]) == "local":
		return EditMode{ModeDirect, "created_on_this_device"}
	case asStr(root["status"]) == "finalized":
		return EditMode{ModeReview, "finalized"}
	case s.ServerDeviceID != "" && asStr(root["locked_device_id"]) == s.ServerDeviceID:
		return EditMode{ModeDirect, "lock_held"}
	case root["locked_device_id"] == nil:
		return EditMode{ModeReview, "not_locked"}
	}
	return EditMode{ModeReview, "locked_by_another_device"}
}

// requireEdit refuses read-only rows and unconfirmed review-mode edits.
func (w *Writer) requireEdit(table string, row Row) error {
	m, err := w.editMode(table, row)
	if err != nil {
		return err
	}
	switch m.Mode {
	case ModeReadOnly:
		return apperr.WithMessage(apperr.ReadOnly, "You can view this record but not change it.")
	case ModeReview:
		_, matchID, err := w.rootOf(table, row)
		if err != nil {
			return err
		}
		if !w.env.reviewConfirmed(matchID) {
			e := apperr.New(apperr.ReviewRequired)
			e.Extra = map[string]any{"match_id": matchID, "reason": m.Reason}
			return e
		}
	}
	return nil
}

// requireDeleteRoot checks owner-or-admin for deleting a scoped root.
func (w *Writer) requireDeleteRoot(row Row) error {
	if asInt(row["l_is_stub"]) == 1 {
		return apperr.New(apperr.ReadOnly)
	}
	if w.sess.SuperAdmin() || asStr(row["owner_user_id"]) == w.sess.UserID {
		return nil
	}
	return apperr.WithMessage(apperr.Forbidden, "Only the owner or the Super Admin can delete this record.")
}

// inUseQueries find a live match that references a master, team or player.
var inUseQueries = map[string]string{
	"tournaments": "SELECT EXISTS (SELECT 1 FROM matches WHERE deleted_at IS NULL AND tournament_id = ?1)",
	"grounds":     "SELECT EXISTS (SELECT 1 FROM matches WHERE deleted_at IS NULL AND ground_id = ?1)",
	"umpires":     "SELECT EXISTS (SELECT 1 FROM matches WHERE deleted_at IS NULL AND (umpire_1_id = ?1 OR umpire_2_id = ?1))",
	"referees":    "SELECT EXISTS (SELECT 1 FROM matches WHERE deleted_at IS NULL AND referee_id = ?1)",
	"scorers":     "SELECT EXISTS (SELECT 1 FROM matches WHERE deleted_at IS NULL AND scorer_id = ?1)",
	"teams": `SELECT EXISTS (SELECT 1 FROM matches WHERE deleted_at IS NULL AND (team_a_id = ?1 OR team_b_id = ?1))`,
	"players": `SELECT EXISTS (SELECT 1 FROM match_squads s JOIN matches m ON m.id = s.match_id
		WHERE s.player_id = ?1 AND s.deleted_at IS NULL AND m.deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM matches WHERE deleted_at IS NULL AND player_of_match_id = ?1)`,
}

func (w *Writer) requireNotInUse(table, id string) error {
	q, ok := inUseQueries[table]
	if !ok {
		return nil
	}
	var used int
	if err := w.tx.QueryRowContext(w.ctx, q, id).Scan(&used); err != nil {
		return err
	}
	if used == 1 {
		return apperr.New(apperr.ResourceInUse)
	}
	return nil
}

// CanEdit is the read-side check for the UI (Section 6.3).
func (e *Env) CanEdit(ctx context.Context, table, id string) (EditMode, error) {
	if _, err := resource(table); err != nil {
		return EditMode{}, apperr.WithMessage(apperr.ValidationFailed, "Unknown record type.")
	}
	sess, err := e.Session()
	if err != nil {
		return EditMode{}, err
	}
	var mode EditMode
	err = e.DB.Read(ctx, func(q *sqlDB) error {
		w := &Writer{ctx: ctx, env: e, sess: sess, readQ: q}
		row, err := w.Get(table, id)
		if err != nil {
			return err
		}
		if row == nil || row["deleted_at"] != nil {
			return apperr.New(apperr.NotFound)
		}
		mode, err = w.editMode(table, row)
		return err
	})
	return mode, err
}

// loadRefData reads the reference flags rules need, once per command.
func (w *Writer) loadRefData() (rules.RefData, error) {
	ref := rules.RefData{
		Zones: map[string]bool{}, Districts: map[string]bool{}, BattingStyles: map[string]bool{}, BowlingTypes: map[string]bool{},
		Categories: map[string]rules.CategoryFlags{}, PlayerTypes: map[string]rules.PlayerTypeFlags{},
		Dismissals: map[string]rules.DismissalFlags{}, Results: map[string]rules.ResultFlags{},
	}
	simple := map[string]map[string]bool{"zones": ref.Zones, "districts": ref.Districts, "batting_styles": ref.BattingStyles, "bowling_types": ref.BowlingTypes}
	for t, m := range simple {
		rows, err := w.Rows("SELECT id, is_active FROM " + ident(t) + " WHERE deleted_at IS NULL")
		if err != nil {
			return ref, err
		}
		for _, r := range rows {
			m[asStr(r["id"])] = asInt(r["is_active"]) == 1
		}
	}
	rows, err := w.Rows("SELECT id, is_active, requires_zone FROM competition_categories WHERE deleted_at IS NULL")
	if err != nil {
		return ref, err
	}
	for _, r := range rows {
		ref.Categories[asStr(r["id"])] = rules.CategoryFlags{Active: asInt(r["is_active"]) == 1, RequiresZone: asInt(r["requires_zone"]) == 1}
	}
	if rows, err = w.Rows("SELECT id, is_active, requires_batting_style, requires_bowling_type FROM player_types WHERE deleted_at IS NULL"); err != nil {
		return ref, err
	}
	for _, r := range rows {
		ref.PlayerTypes[asStr(r["id"])] = rules.PlayerTypeFlags{Active: asInt(r["is_active"]) == 1,
			RequiresBattingStyle: asInt(r["requires_batting_style"]) == 1, RequiresBowlingType: asInt(r["requires_bowling_type"]) == 1}
	}
	if rows, err = w.Rows(`SELECT id, is_active, is_out, counts_as_wicket, credited_to_bowler, bowler_rule, fielder_rule,
		fielder_must_be_keeper FROM dismissal_types WHERE deleted_at IS NULL`); err != nil {
		return ref, err
	}
	for _, r := range rows {
		ref.Dismissals[asStr(r["id"])] = rules.DismissalFlags{Active: asInt(r["is_active"]) == 1, IsOut: asInt(r["is_out"]) == 1,
			CountsAsWicket: asInt(r["counts_as_wicket"]) == 1, CreditedToBowler: asInt(r["credited_to_bowler"]) == 1,
			BowlerRule: asStr(r["bowler_rule"]), FielderRule: asStr(r["fielder_rule"]), FielderMustBeKeeper: asInt(r["fielder_must_be_keeper"]) == 1}
	}
	if rows, err = w.Rows("SELECT id, is_active, requires_winner, allows_margin FROM result_types WHERE deleted_at IS NULL"); err != nil {
		return ref, err
	}
	for _, r := range rows {
		ref.Results[asStr(r["id"])] = rules.ResultFlags{Active: asInt(r["is_active"]) == 1,
			RequiresWinner: asInt(r["requires_winner"]) == 1, AllowsMargin: asInt(r["allows_margin"]) == 1}
	}
	return ref, nil
}
