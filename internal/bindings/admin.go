package bindings

import (
	"context"
	"strings"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/apperr"
)

// AdminService is the Super Admin console (online). Every method checks
// the role locally first; the server enforces it again (desktop §10.1).
type AdminService struct{ base }

func (s *AdminService) guard() error {
	if err := s.superAdmin(); err != nil {
		return err
	}
	return s.online()
}

// AdminQuery pages an admin list.
type AdminQuery struct {
	Q       string            `json:"q"`
	Filters map[string]string `json:"filters"`
	Sort    string            `json:"sort"`
	Cursor  string            `json:"cursor"`
	Limit   int               `json:"limit"`
}

func (q AdminQuery) params() apiclient.ListParams {
	l := q.Limit
	if l <= 0 || l > 100 {
		l = 50
	}
	return apiclient.ListParams{Q: strings.TrimSpace(q.Q), Filters: q.Filters, Sort: q.Sort, Cursor: q.Cursor, Limit: l}
}

// ── users ───────────────────────────────────────────────────────────────

// Users lists accounts.
// Example: AdminService.Users({q: "ram", filters: {is_active: "1"}}) → {items: [{id, name, roles}], has_more: false}
func (s *AdminService) Users(ctx context.Context, q AdminQuery) (apiclient.Page[apiclient.AdminUser], error) {
	if err := s.guard(); err != nil {
		return apiclient.Page[apiclient.AdminUser]{}, err
	}
	p, err := s.k.API.AdminUsers(ctx, q.params())
	return p, apiFail(err)
}

// User returns one account with its devices.
// Example: AdminService.User("<id>") → {id, name, devices: […]}
func (s *AdminService) User(ctx context.Context, id string) (apiclient.AdminUserDetail, error) {
	if err := s.guard(); err != nil {
		return apiclient.AdminUserDetail{}, err
	}
	u, err := s.k.API.AdminUser(ctx, id)
	return u, apiFail(err)
}

// CreateUser creates an account (role super_admin or user).
// Example: AdminService.CreateUser({phone: "9876543210", username: "ram", name: "Ram", role: "user", password: "…"}) → {id}
func (s *AdminService) CreateUser(ctx context.Context, in apiclient.AdminUserInput) (apiclient.AdminUser, error) {
	if err := s.guard(); err != nil {
		return apiclient.AdminUser{}, err
	}
	u, err := s.k.API.AdminCreateUser(ctx, in)
	return u, apiFail(err)
}

// UpdateUser edits name, phone, username or role.
// Example: AdminService.UpdateUser("<id>", {name: "Ram K"}) → {id, name}
func (s *AdminService) UpdateUser(ctx context.Context, id string, in apiclient.AdminUserInput) (apiclient.AdminUser, error) {
	if err := s.guard(); err != nil {
		return apiclient.AdminUser{}, err
	}
	u, err := s.k.API.AdminUpdateUser(ctx, id, in)
	return u, apiFail(err)
}

// SetUserActive activates or deactivates an account.
// Example: AdminService.SetUserActive("<id>", false, "Left the association", false) → {id, is_active: false}
func (s *AdminService) SetUserActive(ctx context.Context, id string, active bool, reason string, wipeDevices bool) (apiclient.AdminUser, error) {
	if err := s.guard(); err != nil {
		return apiclient.AdminUser{}, err
	}
	if active {
		u, err := s.k.API.AdminActivateUser(ctx, id)
		return u, apiFail(err)
	}
	if strings.TrimSpace(reason) == "" {
		return apiclient.AdminUser{}, apperr.WithDetails(apperr.LocalValidation, map[string][]string{"reason": {"Enter a reason."}})
	}
	u, err := s.k.API.AdminDeactivateUser(ctx, id, reason, wipeDevices)
	return u, apiFail(err)
}

// TemporaryPassword is shown once to the Super Admin.
type TemporaryPassword struct {
	TemporaryPassword string `json:"temporary_password"`
}

// ResetPassword issues a temporary password (the user must change it).
// Example: AdminService.ResetPassword("<id>") → {temporary_password: "…"}
func (s *AdminService) ResetPassword(ctx context.Context, id string) (TemporaryPassword, error) {
	if err := s.guard(); err != nil {
		return TemporaryPassword{}, err
	}
	p, err := s.k.API.AdminResetPassword(ctx, id)
	return TemporaryPassword{TemporaryPassword: p}, apiFail(err)
}

// ResetTwoFactor turns off a user's 2FA (they set it up again).
// Example: AdminService.ResetTwoFactor("<id>", "Lost phone") → null
func (s *AdminService) ResetTwoFactor(ctx context.Context, id, reason string) error {
	if err := s.guard(); err != nil {
		return err
	}
	return apiFail(s.k.API.AdminResetTwoFactor(ctx, id, reason))
}

// Roles lists roles and their permissions.
// Example: AdminService.Roles() → [{name: "super_admin", permissions: […]}]
func (s *AdminService) Roles(ctx context.Context) ([]apiclient.Role, error) {
	if err := s.guard(); err != nil {
		return nil, err
	}
	r, err := s.k.API.AdminRoles(ctx)
	if r == nil {
		r = []apiclient.Role{}
	}
	return r, apiFail(err)
}

// Devices lists a user's devices.
// Example: AdminService.Devices("<user>") → [{id, name, last_seen_at, revoked_at}]
func (s *AdminService) Devices(ctx context.Context, userID string) ([]apiclient.Device, error) {
	if err := s.guard(); err != nil {
		return nil, err
	}
	d, err := s.k.API.AdminUserDevices(ctx, userID)
	if d == nil {
		d = []apiclient.Device{}
	}
	return d, apiFail(err)
}

// RevokeDevice signs a device out, optionally wiping its data.
// Example: AdminService.RevokeDevice("<device>", true, "Stolen laptop") → null
func (s *AdminService) RevokeDevice(ctx context.Context, id string, wipe bool, reason string) error {
	if err := s.guard(); err != nil {
		return err
	}
	return apiFail(s.k.API.AdminRevokeDevice(ctx, id, wipe, reason))
}

// RevokeAllSessions signs every device of a user out.
// Example: AdminService.RevokeAllSessions("<user>", false) → null
func (s *AdminService) RevokeAllSessions(ctx context.Context, userID string, wipe bool) error {
	if err := s.guard(); err != nil {
		return err
	}
	return apiFail(s.k.API.AdminRevokeAllSessions(ctx, userID, wipe))
}

// ── access ──────────────────────────────────────────────────────────────

// Grants lists access grants.
// Example: AdminService.Grants({filters: {user_id: "<id>"}}) → {items: [{scope_type, access_level}]}
func (s *AdminService) Grants(ctx context.Context, q AdminQuery) (apiclient.Page[apiclient.Grant], error) {
	if err := s.guard(); err != nil {
		return apiclient.Page[apiclient.Grant]{}, err
	}
	p, err := s.k.API.AdminGrants(ctx, q.params())
	return p, apiFail(err)
}

// CreateGrant gives a user view or edit access to a tournament, zone or record.
// Example: AdminService.CreateGrant({user_id, scope_type: "tournament", tournament_id, access_level: "edit"}) → {id}
func (s *AdminService) CreateGrant(ctx context.Context, in apiclient.GrantInput) (apiclient.Grant, error) {
	if err := s.guard(); err != nil {
		return apiclient.Grant{}, err
	}
	g, err := s.k.API.AdminCreateGrant(ctx, in)
	s.k.NudgeSync()
	return g, apiFail(err)
}

// RevokeGrant ends a grant.
// Example: AdminService.RevokeGrant("<grant>") → null
func (s *AdminService) RevokeGrant(ctx context.Context, id string) error {
	if err := s.guard(); err != nil {
		return err
	}
	err := s.k.API.AdminRevokeGrant(ctx, id)
	s.k.NudgeSync()
	return apiFail(err)
}

// Blocks lists hides.
// Example: AdminService.Blocks({}) → {items: [{user_id, resource_type, resource_id, is_active}]}
func (s *AdminService) Blocks(ctx context.Context, q AdminQuery) (apiclient.Page[apiclient.Block], error) {
	if err := s.guard(); err != nil {
		return apiclient.Page[apiclient.Block]{}, err
	}
	p, err := s.k.API.AdminBlocks(ctx, q.params())
	return p, apiFail(err)
}

// CreateBlock hides a record from a user (cascade for tournaments and zones).
// Example: AdminService.CreateBlock({user_id, resource_type: "matches", resource_id, cascade: false}) → null
func (s *AdminService) CreateBlock(ctx context.Context, in apiclient.BlockInput) error {
	if err := s.guard(); err != nil {
		return err
	}
	err := s.k.API.AdminCreateBlock(ctx, in)
	s.k.NudgeSync()
	return apiFail(err)
}

// LiftBlock removes a hide.
// Example: AdminService.LiftBlock("<block>") → null
func (s *AdminService) LiftBlock(ctx context.Context, id string) error {
	if err := s.guard(); err != nil {
		return err
	}
	err := s.k.API.AdminLiftBlock(ctx, id)
	s.k.NudgeSync()
	return apiFail(err)
}

// EffectiveAccess explains what a user can do with one record.
// Example: AdminService.EffectiveAccess("<user>", "matches", "<id>") → {can_view: true, can_edit: false, reason: "dependency"}
func (s *AdminService) EffectiveAccess(ctx context.Context, userID, resourceType, resourceID string) (map[string]any, error) {
	if err := s.guard(); err != nil {
		return nil, err
	}
	m, err := s.k.API.AdminEffectiveAccess(ctx, userID, resourceType, resourceID)
	return m, apiFail(err)
}

// RebuildVisibility recomputes visibility for one user or everyone.
// Example: AdminService.RebuildVisibility("") → null
func (s *AdminService) RebuildVisibility(ctx context.Context, userID string) error {
	if err := s.guard(); err != nil {
		return err
	}
	err := s.k.API.AdminRebuildVisibility(ctx, userID)
	s.k.NudgeSync()
	return apiFail(err)
}

// TransferOwnership moves a record to another owner.
// Example: AdminService.TransferOwnership("teams", "<id>", "<new owner>") → null
func (s *AdminService) TransferOwnership(ctx context.Context, resourceType, resourceID, newOwner string) error {
	if err := s.guard(); err != nil {
		return err
	}
	err := s.k.API.AdminTransferOwnership(ctx, resourceType, resourceID, newOwner)
	s.k.NudgeSync()
	return apiFail(err)
}

// ── reference data ──────────────────────────────────────────────────────

var referenceURLTypes = map[string]string{"zones": "zones", "districts": "districts", "competition_categories": "competition-categories",
	"player_types": "player-types", "batting_styles": "batting-styles", "bowling_types": "bowling-types",
	"dismissal_types": "dismissal-types", "result_types": "result-types"}

func refType(t string) (string, error) {
	u, ok := referenceURLTypes[t]
	if !ok {
		return "", apperr.WithMessage(apperr.ValidationFailed, "Unknown reference type.")
	}
	return u, nil
}

// savedReference brings a saved value to this computer. The save itself
// succeeded, so a failure is not an error: it is returned as "sync_error"
// for the screen to show.
func (s *AdminService) savedReference(ctx context.Context, m map[string]any) map[string]any {
	if m == nil {
		m = map[string]any{}
	}
	if err := s.k.SyncReference(ctx); err != nil {
		m["sync_error"] = apperr.From(err).Message
	}
	return m
}

// CreateReference adds a reference value and brings it to this computer;
// other devices get it on their next sync. "sync_error" is set when it was
// saved but could not be downloaded yet.
// Example: AdminService.CreateReference("zones", {zone_name: "West", code: "W"}) → {id}
func (s *AdminService) CreateReference(ctx context.Context, typ string, fields map[string]any) (map[string]any, error) {
	if err := s.guard(); err != nil {
		return nil, err
	}
	u, err := refType(typ)
	if err != nil {
		return nil, err
	}
	m, err := s.k.API.AdminCreateReference(ctx, u, fields)
	if err != nil {
		return nil, apiFail(err)
	}
	return s.savedReference(ctx, m), nil
}

// UpdateReference edits a reference value (code is immutable).
// Example: AdminService.UpdateReference("zones", "<id>", 3, {zone_name: "West Zone"}) → {id, version: 4}
func (s *AdminService) UpdateReference(ctx context.Context, typ, id string, version int64, fields map[string]any) (map[string]any, error) {
	if err := s.guard(); err != nil {
		return nil, err
	}
	u, err := refType(typ)
	if err != nil {
		return nil, err
	}
	m, err := s.k.API.AdminUpdateReference(ctx, u, id, version, fields)
	if err != nil {
		return nil, apiFail(err)
	}
	return s.savedReference(ctx, m), nil
}

// SetReferenceActive activates or deactivates a reference value (no delete).
// Example: AdminService.SetReferenceActive("zones", "<id>", false) → null
func (s *AdminService) SetReferenceActive(ctx context.Context, typ, id string, active bool) error {
	if err := s.guard(); err != nil {
		return err
	}
	u, err := refType(typ)
	if err != nil {
		return err
	}
	if err := s.k.API.AdminSetReferenceActive(ctx, u, id, active); err != nil {
		return apiFail(err)
	}
	return s.k.SyncReference(ctx)
}

// ── review queue ────────────────────────────────────────────────────────

// ConflictQueue lists changes waiting for review (oldest first).
// Example: AdminService.ConflictQueue({filters: {status: "pending"}}) → {items: [{kind, resource_type, match_id}]}
func (s *AdminService) ConflictQueue(ctx context.Context, q AdminQuery) (apiclient.Page[apiclient.ConflictSummary], error) {
	if err := s.guard(); err != nil {
		return apiclient.Page[apiclient.ConflictSummary]{}, err
	}
	p, err := s.k.API.AdminConflicts(ctx, q.params())
	return p, apiFail(err)
}

// Conflict returns one queued change with its field-by-field diff.
// Example: AdminService.Conflict("<id>") → {diff: [{field: "runs", incoming: 45, server: 40, same: false}]}
func (s *AdminService) Conflict(ctx context.Context, id string) (apiclient.ConflictDetail, error) {
	if err := s.guard(); err != nil {
		return apiclient.ConflictDetail{}, err
	}
	c, err := s.k.API.AdminConflict(ctx, id)
	return c, apiFail(err)
}

// ResolveConflict accepts, rejects (note required) or merges a queued change.
// Example: AdminService.ResolveConflict("<id>", "merge", "Kept the umpire's figure", {runs: 44}) → {status: "merged"}
func (s *AdminService) ResolveConflict(ctx context.Context, id, action, note string, fields map[string]any) (apiclient.ConflictDetail, error) {
	if err := s.guard(); err != nil {
		return apiclient.ConflictDetail{}, err
	}
	switch action {
	case "accept", "merge":
	case "reject":
		if strings.TrimSpace(note) == "" {
			return apiclient.ConflictDetail{}, apperr.WithDetails(apperr.LocalValidation, map[string][]string{"note": {"Say why the change is rejected."}})
		}
	default:
		return apiclient.ConflictDetail{}, apperr.WithMessage(apperr.ValidationFailed, "Choose accept, reject or merge.")
	}
	if action == "merge" && len(fields) == 0 {
		return apiclient.ConflictDetail{}, apperr.WithMessage(apperr.LocalValidation, "Choose at least one field to merge.")
	}
	c, err := s.k.API.AdminResolveConflict(ctx, id, action, note, fields)
	if err == nil {
		s.k.NudgeSync()
	}
	return c, apiFail(err)
}

// ── matches ─────────────────────────────────────────────────────────────

// ReopenMatch reopens a finalized match (reason required).
// Example: AdminService.ReopenMatch("<match>", "Wrong result entered") → null
func (s *AdminService) ReopenMatch(ctx context.Context, id, reason string) error {
	if err := s.guard(); err != nil {
		return err
	}
	if strings.TrimSpace(reason) == "" {
		return apperr.WithDetails(apperr.LocalValidation, map[string][]string{"reason": {"Enter a reason."}})
	}
	if _, err := s.k.API.AdminReopenMatch(ctx, id, reason); err != nil {
		return apiFail(err)
	}
	return s.k.SyncNow(ctx)
}

// TransferLock moves a match lock to another device, or releases it ("").
// Example: AdminService.TransferLock("<match>", "") → null
func (s *AdminService) TransferLock(ctx context.Context, id, deviceID string) error {
	if err := s.guard(); err != nil {
		return err
	}
	if _, err := s.k.API.AdminTransferLock(ctx, id, deviceID); err != nil {
		return apiFail(err)
	}
	return s.k.SyncNow(ctx)
}
