package bindings

import (
	"context"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/query"
)

// syncFirst sends local changes before an online operation that depends on
// the server holding them (finalize, lock release).
func (b base) syncFirst(ctx context.Context) error {
	if err := b.online(); err != nil {
		return err
	}
	return b.k.SyncNow(ctx)
}

// Finalize sends pending changes, then finalizes on the server (online).
// A User's override reason is refused before any request.
// Example: MatchService.Finalize("<match>", "") → null
func (s *MatchService) Finalize(ctx context.Context, id, overrideReason string) error {
	if overrideReason != "" {
		if err := s.superAdmin(); err != nil {
			return err
		}
	}
	if err := s.syncFirst(ctx); err != nil {
		return err
	}
	if _, err := s.k.API.Finalize(ctx, id, overrideReason); err != nil {
		return apiFail(err)
	}
	return s.k.SyncNow(ctx)
}

// AcquireLock takes this match's lock for this device (online).
// Example: MatchService.AcquireLock("<match>") → null
func (s *MatchService) AcquireLock(ctx context.Context, id string) error {
	if err := s.online(); err != nil {
		return err
	}
	if _, err := s.k.API.AcquireLock(ctx, id); err != nil {
		return apiFail(err)
	}
	return s.k.SyncNow(ctx)
}

// ReleaseLock sends pending changes first, then releases the lock (DA11).
// Example: MatchService.ReleaseLock("<match>") → null
func (s *MatchService) ReleaseLock(ctx context.Context, id string) error {
	if err := s.syncFirst(ctx); err != nil {
		return err
	}
	qq, err := s.q()
	if err != nil {
		return err
	}
	if p, err := qq.Outbox(ctx, []string{"pending", "in_flight", "deferred"}, id, defaultQuery()); err == nil && len(p.Items) > 0 {
		return apperr.WithMessage(apperr.ValidationFailed, "Some changes to this match are not sent yet. Sync first, then release the lock.")
	}
	if err := s.k.API.ReleaseLock(ctx, id); err != nil {
		return apiFail(err)
	}
	return s.k.SyncNow(ctx)
}

// ServerValidation is the server's consistency verdict.
type ServerValidation struct {
	Consistent bool             `json:"consistent"`
	Findings   []map[string]any `json:"findings"`
}

// ServerValidate runs the server's consistency checks (online).
// Example: MatchService.ServerValidate("<match>") → {consistent: false, findings: [{code: "RUNS_MISMATCH", …}]}
func (s *MatchService) ServerValidate(ctx context.Context, id string) (ServerValidation, error) {
	if err := s.syncFirst(ctx); err != nil {
		return ServerValidation{}, err
	}
	v, err := s.k.API.MatchValidation(ctx, id)
	if v.Findings == nil {
		v.Findings = []map[string]any{}
	}
	return ServerValidation{Consistent: v.Consistent, Findings: v.Findings}, apiFail(err)
}

// ServerRevisionPage is one page of server match revisions.
type ServerRevisionPage struct {
	Items      []apiclient.Revision `json:"items"`
	NextCursor string               `json:"next_cursor"`
	HasMore    bool                 `json:"has_more"`
}

// ServerRevisions reads the server's revision history (online).
// Example: MatchService.ServerRevisions("<match>", "") → {items: [{entity_type, operation, before, after, user_id}], has_more: false}
func (s *MatchService) ServerRevisions(ctx context.Context, id, cursor string) (ServerRevisionPage, error) {
	if err := s.online(); err != nil {
		return ServerRevisionPage{}, err
	}
	items, next, more, err := s.k.API.Revisions(ctx, id, cursor, 50)
	if items == nil {
		items = []apiclient.Revision{}
	}
	return ServerRevisionPage{Items: items, NextCursor: next, HasMore: more}, apiFail(err)
}

// HistoryPage is one page of a record's audit history.
type HistoryPage struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"next_cursor"`
	HasMore    bool             `json:"has_more"`
}

var historyResources = map[string]string{"tournament": "tournaments", "ground": "grounds", "umpire": "umpires", "referee": "referees",
	"scorer": "scorers", "player": "players", "team": "teams"}

// History reads a record's audit history from the server (owner or Super Admin).
// kind: tournament | ground | umpire | referee | scorer | player | team.
// Example: MasterService.History("player", "<id>", "") → {items: [{event, before, after, at}]}
func (s *MasterService) History(ctx context.Context, kind, id, cursor string) (HistoryPage, error) {
	res, ok := historyResources[kind]
	if !ok {
		return HistoryPage{}, apperr.WithMessage(apperr.ValidationFailed, "Unknown record kind.")
	}
	if err := s.online(); err != nil {
		return HistoryPage{}, err
	}
	items, next, more, err := s.k.API.History(ctx, res, id, cursor)
	if items == nil {
		items = []map[string]any{}
	}
	return HistoryPage{Items: items, NextCursor: next, HasMore: more}, apiFail(err)
}

func defaultQuery() query.ListQuery { return query.ListQuery{Limit: 1} }
