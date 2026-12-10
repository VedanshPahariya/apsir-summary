package bindings

import (
	"context"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/query"
)

func formulaSetID() string { return string(formulas.Active().ID) }

// ── MatchService ────────────────────────────────────────────────────────

// MatchService covers match headers, squads, officials, results and views.
type MatchService struct{ base }

// List lists matches (filters tournament_id, zone_id, competition_category_id,
// team_id, status, date_from, date_to; q; sort "-match_date" | "match_date").
// Example: MatchService.List({filters: {status: "in_progress"}}) → {items, …}
func (s *MatchService) List(ctx context.Context, q query.ListQuery) (query.Page[query.MatchListItem], error) {
	qq, err := s.q()
	if err != nil {
		return query.Page[query.MatchListItem]{}, err
	}
	p, err := qq.Matches(ctx, q)
	return p, fail(err)
}

// DashboardSummary counts what this device holds.
// Example: MatchService.DashboardSummary({}) → {teams, players, matches_by_status, …}
func (s *MatchService) DashboardSummary(ctx context.Context, filters map[string]string) (query.Dashboard, error) {
	qq, err := s.q()
	if err != nil {
		return query.Dashboard{}, err
	}
	d, err := qq.DashboardSummary(ctx, filters)
	return d, fail(err)
}

// Get returns the full scorecard (every BE §2 field, both innings, computed
// summaries labelled with source and formula set).
// Example: MatchService.Get("<match id>") → {match, squads, innings, findings}
func (s *MatchService) Get(ctx context.Context, id string) (*query.Scorecard, error) {
	qq, err := s.q()
	if err != nil {
		return nil, err
	}
	sc, err := qq.Scorecard(ctx, id)
	return sc, fail(err)
}

// CanEdit returns direct | review | read_only for the match.
// Example: MatchService.CanEdit("<match id>") → {mode: "direct", reason: "lock_held"}
func (s *MatchService) CanEdit(ctx context.Context, id string) (core.EditMode, error) {
	e, err := s.env()
	if err != nil {
		return core.EditMode{}, err
	}
	m, err := e.CanEdit(ctx, "matches", id)
	return m, fail(err)
}

// ConfirmReview accepts review mode for a match for this session (edits go
// to the Super Admin's review queue).
// Example: MatchService.ConfirmReview("<match id>") → null
func (s *MatchService) ConfirmReview(_ context.Context, id string) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	e.ConfirmReview(id)
	return nil
}

// Create creates a match header; this device holds the lock.
// Example: MatchService.Create({tournament_id, team_a_id, team_b_id, match_date: "2026-12-01"}) → "0193…"
func (s *MatchService) Create(ctx context.Context, in core.MatchHeaderInput) (string, error) {
	e, err := s.env()
	if err != nil {
		return "", err
	}
	id, err := e.CreateMatch(ctx, in)
	return id, fail(err)
}

// UpdateHeader edits the match header.
// Example: MatchService.UpdateHeader("<id>", {…same shape as Create…}) → null
func (s *MatchService) UpdateHeader(ctx context.Context, id string, in core.MatchHeaderInput) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.UpdateMatchHeader(ctx, id, in))
}

// Delete deletes a match that is not finalized.
// Example: MatchService.Delete("<id>") → null
func (s *MatchService) Delete(ctx context.Context, id string) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.DeleteMatch(ctx, id))
}

// SetSquad replaces one team's squad, in order (max 20, on the roster).
// Example: MatchService.SetSquad("<match>", "<team>", ["<player>", …]) → null
func (s *MatchService) SetSquad(ctx context.Context, matchID, teamID string, playerIDs []string) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.SetSquad(ctx, matchID, teamID, playerIDs))
}

// SetOfficials sets umpires, referee and scorer.
// Example: MatchService.SetOfficials("<match>", {umpire_1_id, umpire_2_id}) → null
func (s *MatchService) SetOfficials(ctx context.Context, matchID string, in core.OfficialsInput) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.SetOfficials(ctx, matchID, in))
}

// SetResult sets or clears the result.
// Example: MatchService.SetResult("<match>", {result_type_id, winner_team_id, win_margin: 7, win_margin_type: "wickets"}) → null
func (s *MatchService) SetResult(ctx context.Context, matchID string, in core.ResultInput) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(e.SetResult(ctx, matchID, in))
}

// Validate runs the local consistency checks (warnings while scoring).
// Example: MatchService.Validate("<match>") → [{code: "WIDES_MISMATCH", …}]
func (s *MatchService) Validate(ctx context.Context, id string) ([]formulas.Finding, error) {
	sc, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return sc.Findings, nil
}

// Revisions lists the match's local change history, newest first.
// Example: MatchService.Revisions("<match>", {limit: 50}) → {items: [{entity_type, operation, before, after}]}
func (s *MatchService) Revisions(ctx context.Context, id string, q query.ListQuery) (query.Page[query.Revision], error) {
	qq, err := s.q()
	if err != nil {
		return query.Page[query.Revision]{}, err
	}
	p, err := qq.Revisions(ctx, id, q)
	return p, fail(err)
}

// Finalize finalizes a match on the server. Like lock acquire/release and
// server validation it is online-only (DA2) and arrives with the backend
// integration; a User's override reason is refused before any request.
// Example: MatchService.Finalize("<match>", "") → error NEEDS_CONNECTION
func (s *MatchService) Finalize(_ context.Context, id, overrideReason string) error {
	if overrideReason != "" {
		if err := s.superAdmin(); err != nil {
			return err
		}
	}
	_ = id
	return apperr.New(apperr.NeedsConnection)
}

// ── InningsService ──────────────────────────────────────────────────────

// InningsService covers innings and every scorecard section.
type InningsService struct{ base }

func (s *InningsService) run(f func(e *core.Env) error) error {
	e, err := s.env()
	if err != nil {
		return err
	}
	return fail(f(e))
}

// Create adds an innings. Overs as "O.B".
// Example: InningsService.Create("<match>", {innings_number: 1, batting_team_id: "…", started_at: "10:00"}) → "0193…"
func (s *InningsService) Create(ctx context.Context, matchID string, in core.InningsInput) (string, error) {
	e, err := s.env()
	if err != nil {
		return "", err
	}
	id, err := e.CreateInnings(ctx, matchID, in)
	return id, fail(err)
}

// Update edits the innings header.
// Example: InningsService.Update("<innings>", {innings_number: 1, batting_team_id: "…", overs: "19.4", wickets: 7}) → null
func (s *InningsService) Update(ctx context.Context, id string, in core.InningsInput) error {
	return s.run(func(e *core.Env) error { return e.UpdateInnings(ctx, id, in) })
}

// Delete deletes an innings.
// Example: InningsService.Delete("<innings>") → null
func (s *InningsService) Delete(ctx context.Context, id string) error {
	return s.run(func(e *core.Env) error { return e.DeleteInnings(ctx, id) })
}

// SetExtras sets byes, leg byes, wides, no-balls and penalty runs.
// Example: InningsService.SetExtras("<innings>", {byes: 2, leg_byes: 3, wides: 5, no_balls: 1, penalty_runs: 0}) → null
func (s *InningsService) SetExtras(ctx context.Context, id string, in core.ExtrasInput) error {
	return s.run(func(e *core.Env) error { return e.SetExtras(ctx, id, in) })
}

// ReplaceBatting replaces the batting card (≤20 rows, with milestones).
// Example: InningsService.ReplaceBatting("<innings>", [{batting_position: 1, player_id: "…", runs: 54, …}]) → null
func (s *InningsService) ReplaceBatting(ctx context.Context, id string, entries []core.BattingEntryInput) error {
	return s.run(func(e *core.Env) error { return e.ReplaceBatting(ctx, id, entries) })
}

// UpdateBattingEntry changes one batting row.
// Example: InningsService.UpdateBattingEntry("<entry>", {batting_position: 1, player_id: "…", runs: 60}) → null
func (s *InningsService) UpdateBattingEntry(ctx context.Context, id string, in core.BattingEntryInput) error {
	return s.run(func(e *core.Env) error { return e.UpdateBattingEntry(ctx, id, in) })
}

// DeleteBattingEntry removes one batting row.
// Example: InningsService.DeleteBattingEntry("<entry>") → null
func (s *InningsService) DeleteBattingEntry(ctx context.Context, id string) error {
	return s.run(func(e *core.Env) error { return e.DeleteBattingEntry(ctx, id) })
}

// ReplaceBowling replaces the bowling card. Overs as "O.B".
// Example: InningsService.ReplaceBowling("<innings>", [{bowling_order: 1, player_id: "…", overs: "4", runs_conceded: 30, wickets: 1}]) → null
func (s *InningsService) ReplaceBowling(ctx context.Context, id string, entries []core.BowlingEntryInput) error {
	return s.run(func(e *core.Env) error { return e.ReplaceBowling(ctx, id, entries) })
}

// ReplaceFallOfWickets replaces the FOW grid.
// Example: InningsService.ReplaceFallOfWickets("<innings>", [{wicket_number: 1, score: 30, over: "4.2", outgoing_batting_entry_id: "…"}]) → null
func (s *InningsService) ReplaceFallOfWickets(ctx context.Context, id string, entries []core.FOWInput) error {
	return s.run(func(e *core.Env) error { return e.ReplaceFallOfWickets(ctx, id, entries) })
}

// ReplaceTeamMilestones replaces the team milestones (multiples of 50).
// Example: InningsService.ReplaceTeamMilestones("<innings>", [{milestone_runs: 50, minutes: 30, balls: 33}]) → null
func (s *InningsService) ReplaceTeamMilestones(ctx context.Context, id string, entries []core.MilestoneInput) error {
	return s.run(func(e *core.Env) error { return e.ReplaceTeamMilestones(ctx, id, entries) })
}

// ReplaceOvers replaces the optional over-by-over table.
// Example: InningsService.ReplaceOvers("<innings>", [{over_number: 1, runs: 6, wickets: 0}]) → null
func (s *InningsService) ReplaceOvers(ctx context.Context, id string, entries []core.OverInput) error {
	return s.run(func(e *core.Env) error { return e.ReplaceOvers(ctx, id, entries) })
}

// Summary returns one innings view (with its computed summary) from the scorecard.
// Example: InningsService.Summary("<innings>") → {summary: {grand_total: {display: "155"}, run_rate: …}}
func (s *InningsService) Summary(ctx context.Context, inningsID string) (*query.InningsView, error) {
	u, err := s.user()
	if err != nil {
		return nil, err
	}
	var matchID string
	if err := u.DB.Reader().QueryRowContext(ctx, "SELECT match_id FROM innings WHERE id = ? AND deleted_at IS NULL", inningsID).Scan(&matchID); err != nil {
		return nil, apperr.New(apperr.NotFound)
	}
	sc, err := u.Q.Scorecard(ctx, matchID)
	if err != nil {
		return nil, fail(err)
	}
	for i := range sc.Innings {
		if sc.Innings[i].ID == inningsID {
			return &sc.Innings[i], nil
		}
	}
	return nil, apperr.New(apperr.NotFound)
}
