package apiclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

// Page is one cursor page of an admin list.
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor"`
	HasMore    bool   `json:"has_more"`
}

// ListParams are the common list parameters (BE ListQuery).
type ListParams struct {
	Q       string
	Filters map[string]string
	Sort    string
	Cursor  string
	Limit   int
}

func (p ListParams) values() url.Values {
	q := url.Values{}
	if p.Q != "" {
		q.Set("q", p.Q)
	}
	for k, v := range p.Filters {
		if v != "" {
			q.Set("filter["+k+"]", v)
		}
	}
	if p.Sort != "" {
		q.Set("sort", p.Sort)
	}
	if p.Cursor != "" {
		q.Set("cursor", p.Cursor)
	}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	return q
}

func list[T any](ctx context.Context, c *Client, path string, p ListParams) (Page[T], error) {
	var items []T
	m, err := c.Do(ctx, Request{Method: http.MethodGet, Path: path, Query: p.values(), Auth: true, Idempotent: true}, &items)
	if items == nil {
		items = []T{}
	}
	return Page[T]{Items: items, NextCursor: m.Cursor(), HasMore: m.HasMore != nil && *m.HasMore}, err
}

// AdminUser is BE's admin user payload.
type AdminUser struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Username           *string  `json:"username"`
	Phone              *string  `json:"phone"`
	IsActive           bool     `json:"is_active"`
	MustChangePassword bool     `json:"must_change_password"`
	Roles              []string `json:"roles"`
	LastLoginAt        *string  `json:"last_login_at"`
	DeactivatedAt      *string  `json:"deactivated_at"`
}

// AdminUsers is GET /admin/users.
func (c *Client) AdminUsers(ctx context.Context, p ListParams) (Page[AdminUser], error) {
	return list[AdminUser](ctx, c, "/admin/users", p)
}

// AdminUserInput creates or updates a user.
type AdminUserInput struct {
	Phone    string `json:"phone,omitempty"`
	Username string `json:"username,omitempty"`
	Name     string `json:"name,omitempty"`
	Role     string `json:"role,omitempty"`
	Password string `json:"password,omitempty"`
}

// AdminCreateUser is POST /admin/users.
func (c *Client) AdminCreateUser(ctx context.Context, in AdminUserInput) (AdminUser, error) {
	var out AdminUser
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/users", Auth: true, Body: in}, &out)
	return out, err
}

// AdminUserDetail is GET /admin/users/{id}.
type AdminUserDetail struct {
	AdminUser
	Devices []Device `json:"devices"`
}

// AdminUser is GET /admin/users/{id}.
func (c *Client) AdminUser(ctx context.Context, id string) (AdminUserDetail, error) {
	var out AdminUserDetail
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/admin/users/" + url.PathEscape(id), Auth: true, Idempotent: true}, &out)
	return out, err
}

// AdminUpdateUser is PATCH /admin/users/{id}.
func (c *Client) AdminUpdateUser(ctx context.Context, id string, in AdminUserInput) (AdminUser, error) {
	in.Password = ""
	var out AdminUser
	_, err := c.Do(ctx, Request{Method: http.MethodPatch, Path: "/admin/users/" + url.PathEscape(id), Auth: true, Body: in}, &out)
	return out, err
}

// AdminActivateUser is POST /admin/users/{id}/activate.
func (c *Client) AdminActivateUser(ctx context.Context, id string) (AdminUser, error) {
	var out AdminUser
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/users/" + url.PathEscape(id) + "/activate", Auth: true}, &out)
	return out, err
}

// AdminDeactivateUser is POST /admin/users/{id}/deactivate.
func (c *Client) AdminDeactivateUser(ctx context.Context, id, reason string, wipe bool) (AdminUser, error) {
	var out AdminUser
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/users/" + url.PathEscape(id) + "/deactivate", Auth: true,
		Body: map[string]any{"reason": reason, "wipe_devices": wipe}}, &out)
	return out, err
}

// AdminResetPassword is POST /admin/users/{id}/password/reset; it returns
// the temporary password, shown once.
func (c *Client) AdminResetPassword(ctx context.Context, id string) (string, error) {
	var out struct {
		TemporaryPassword string `json:"temporary_password"`
	}
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/users/" + url.PathEscape(id) + "/password/reset", Auth: true}, &out)
	return out.TemporaryPassword, err
}

// AdminResetTwoFactor is POST /admin/users/{id}/2fa/reset.
func (c *Client) AdminResetTwoFactor(ctx context.Context, id, reason string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/users/" + url.PathEscape(id) + "/2fa/reset", Auth: true, Body: map[string]any{"reason": reason}}, nil)
	return err
}

// Role is GET /admin/roles.
type Role struct {
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

// AdminRoles is GET /admin/roles.
func (c *Client) AdminRoles(ctx context.Context) ([]Role, error) {
	var out []Role
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/admin/roles", Auth: true, Idempotent: true}, &out)
	return out, err
}

// AdminUserDevices is GET /admin/users/{id}/devices.
func (c *Client) AdminUserDevices(ctx context.Context, id string) ([]Device, error) {
	var out []Device
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/admin/users/" + url.PathEscape(id) + "/devices", Auth: true, Idempotent: true}, &out)
	return out, err
}

// AdminRevokeDevice is DELETE /admin/devices/{id}.
func (c *Client) AdminRevokeDevice(ctx context.Context, id string, wipe bool, reason string) error {
	body := map[string]any{"wipe": wipe}
	if reason != "" {
		body["reason"] = reason
	}
	_, err := c.Do(ctx, Request{Method: http.MethodDelete, Path: "/admin/devices/" + url.PathEscape(id), Auth: true, Body: body}, nil)
	return err
}

// AdminRevokeAllSessions is POST /admin/users/{id}/sessions/revoke-all.
func (c *Client) AdminRevokeAllSessions(ctx context.Context, id string, wipe bool) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/users/" + url.PathEscape(id) + "/sessions/revoke-all", Auth: true, Body: map[string]any{"wipe": wipe}}, nil)
	return err
}

// Grant is an access grant.
type Grant struct {
	ID           string  `json:"id"`
	UserID       string  `json:"user_id"`
	ScopeType    string  `json:"scope_type"`
	TournamentID *string `json:"tournament_id"`
	ZoneID       *string `json:"zone_id"`
	ResourceType *string `json:"resource_type"`
	ResourceID   *string `json:"resource_id"`
	AccessLevel  string  `json:"access_level"`
	GrantedBy    *string `json:"granted_by"`
	GrantedAt    *string `json:"granted_at"`
	ExpiresAt    *string `json:"expires_at"`
	RevokedAt    *string `json:"revoked_at"`
	Note         *string `json:"note"`
}

// GrantInput creates a grant.
type GrantInput struct {
	UserID       string  `json:"user_id"`
	ScopeType    string  `json:"scope_type"`
	TournamentID *string `json:"tournament_id,omitempty"`
	ZoneID       *string `json:"zone_id,omitempty"`
	ResourceType *string `json:"resource_type,omitempty"`
	ResourceID   *string `json:"resource_id,omitempty"`
	AccessLevel  string  `json:"access_level,omitempty"`
	ExpiresAt    *string `json:"expires_at,omitempty"`
	Note         *string `json:"note,omitempty"`
}

// AdminGrants is GET /admin/access-grants.
func (c *Client) AdminGrants(ctx context.Context, p ListParams) (Page[Grant], error) {
	return list[Grant](ctx, c, "/admin/access-grants", p)
}

// AdminCreateGrant is POST /admin/access-grants.
func (c *Client) AdminCreateGrant(ctx context.Context, in GrantInput) (Grant, error) {
	var out Grant
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/access-grants", Auth: true, Body: in}, &out)
	return out, err
}

// AdminRevokeGrant is DELETE /admin/access-grants/{id}.
func (c *Client) AdminRevokeGrant(ctx context.Context, id string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodDelete, Path: "/admin/access-grants/" + url.PathEscape(id), Auth: true}, nil)
	return err
}

// Block is a visibility block (hide).
type Block struct {
	ID           string  `json:"id"`
	UserID       string  `json:"user_id"`
	ResourceType string  `json:"resource_type"`
	ResourceID   string  `json:"resource_id"`
	Reason       *string `json:"reason"`
	HiddenBy     *string `json:"hidden_by"`
	HiddenAt     *string `json:"hidden_at"`
	LiftedAt     *string `json:"lifted_at"`
	IsActive     bool    `json:"is_active"`
}

// BlockInput hides a record from a user.
type BlockInput struct {
	UserID       string  `json:"user_id"`
	ResourceType string  `json:"resource_type"`
	ResourceID   string  `json:"resource_id"`
	Reason       *string `json:"reason,omitempty"`
	Cascade      bool    `json:"cascade"`
}

// AdminBlocks is GET /admin/visibility-blocks.
func (c *Client) AdminBlocks(ctx context.Context, p ListParams) (Page[Block], error) {
	return list[Block](ctx, c, "/admin/visibility-blocks", p)
}

// AdminCreateBlock is POST /admin/visibility-blocks.
func (c *Client) AdminCreateBlock(ctx context.Context, in BlockInput) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/visibility-blocks", Auth: true, Body: in}, nil)
	return err
}

// AdminLiftBlock is DELETE /admin/visibility-blocks/{id}.
func (c *Client) AdminLiftBlock(ctx context.Context, id string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodDelete, Path: "/admin/visibility-blocks/" + url.PathEscape(id), Auth: true}, nil)
	return err
}

// AdminEffectiveAccess is GET /admin/users/{id}/effective-access.
func (c *Client) AdminEffectiveAccess(ctx context.Context, userID, resourceType, resourceID string) (map[string]any, error) {
	var out map[string]any
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/admin/users/" + url.PathEscape(userID) + "/effective-access", Auth: true, Idempotent: true,
		Query: url.Values{"resource_type": {resourceType}, "resource_id": {resourceID}}}, &out)
	return out, err
}

// AdminRebuildVisibility is POST /admin/visibility/rebuild.
func (c *Client) AdminRebuildVisibility(ctx context.Context, userID string) error {
	body := map[string]any{}
	if userID != "" {
		body["user_id"] = userID
	}
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/visibility/rebuild", Auth: true, Body: body}, nil)
	return err
}

// AdminTransferOwnership is POST /admin/ownership/transfer.
func (c *Client) AdminTransferOwnership(ctx context.Context, resourceType, resourceID, newOwner string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/ownership/transfer", Auth: true,
		Body: map[string]any{"resource_type": resourceType, "resource_id": resourceID, "new_owner_user_id": newOwner}}, nil)
	return err
}

// ── Reference data ──────────────────────────────────────────────────────

// Reference is GET /reference: every reference list, active and inactive, by
// table name. Anything in the answer that is not a list of rows is left out.
func (c *Client) Reference(ctx context.Context) (map[string][]map[string]any, error) {
	var raw map[string]json.RawMessage
	if _, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/reference", Auth: true, Idempotent: true}, &raw); err != nil {
		return nil, err
	}
	out := map[string][]map[string]any{}
	for k, v := range raw {
		var rows []map[string]any
		if json.Unmarshal(v, &rows) == nil {
			out[k] = rows
		}
	}
	return out, nil
}

// AdminCreateReference is POST /admin/reference/{type} (type in URL form, e.g. "player-types").
func (c *Client) AdminCreateReference(ctx context.Context, typ string, fields map[string]any) (map[string]any, error) {
	var out map[string]any
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/reference/" + url.PathEscape(typ), Auth: true, Body: fields}, &out)
	return out, err
}

// AdminUpdateReference is PATCH /admin/reference/{type}/{id}.
func (c *Client) AdminUpdateReference(ctx context.Context, typ, id string, version int64, fields map[string]any) (map[string]any, error) {
	h := map[string]string{}
	if version > 0 {
		h["If-Match"] = strconv.FormatInt(version, 10)
	}
	var out map[string]any
	_, err := c.Do(ctx, Request{Method: http.MethodPatch, Path: "/admin/reference/" + url.PathEscape(typ) + "/" + url.PathEscape(id), Auth: true, Body: fields, Headers: h}, &out)
	return out, err
}

// AdminSetReferenceActive is POST /admin/reference/{type}/{id}/activate|deactivate.
func (c *Client) AdminSetReferenceActive(ctx context.Context, typ, id string, active bool) error {
	action := "deactivate"
	if active {
		action = "activate"
	}
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/reference/" + url.PathEscape(typ) + "/" + url.PathEscape(id) + "/" + action, Auth: true}, nil)
	return err
}

// ── Review queue ────────────────────────────────────────────────────────

// ConflictSummary is one queue row.
type ConflictSummary struct {
	ID               string  `json:"id"`
	MatchID          *string `json:"match_id"`
	ResourceType     string  `json:"resource_type"`
	ResourceID       string  `json:"resource_id"`
	Kind             string  `json:"kind"`
	Status           string  `json:"status"`
	UserID           *string `json:"user_id"`
	BaseVersion      *int64  `json:"base_version"`
	ServerVersion    *int64  `json:"server_version"`
	ResolvedAt       *string `json:"resolved_at"`
	CreatedAt        *string `json:"created_at,omitempty"`
	ResolutionNote   *string `json:"resolution_note,omitempty"`
	ResolvedBy       *string `json:"resolved_by,omitempty"`
	ResultingVersion *int64  `json:"resulting_version,omitempty"`
	MutationID       *string `json:"mutation_id,omitempty"`
}

// ConflictDiffRow is one field of the field-by-field diff.
type ConflictDiffRow struct {
	Field    string `json:"field"`
	Incoming any    `json:"incoming"`
	Server   any    `json:"server"`
	Same     bool   `json:"same"`
}

// ConflictDetail is GET /admin/sync/conflicts/{id}.
type ConflictDetail struct {
	ConflictSummary
	Incoming       map[string]any    `json:"incoming"`
	ServerSnapshot map[string]any    `json:"server_snapshot"`
	Diff           []ConflictDiffRow `json:"diff"`
}

// AdminConflicts is GET /admin/sync/conflicts.
func (c *Client) AdminConflicts(ctx context.Context, p ListParams) (Page[ConflictSummary], error) {
	return list[ConflictSummary](ctx, c, "/admin/sync/conflicts", p)
}

// AdminConflict is GET /admin/sync/conflicts/{id}.
func (c *Client) AdminConflict(ctx context.Context, id string) (ConflictDetail, error) {
	var out ConflictDetail
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/admin/sync/conflicts/" + url.PathEscape(id), Auth: true, Idempotent: true}, &out)
	return out, err
}

// AdminResolveConflict is POST /admin/sync/conflicts/{id}/{accept|reject|merge}.
func (c *Client) AdminResolveConflict(ctx context.Context, id, action, note string, fields map[string]any) (ConflictDetail, error) {
	body := map[string]any{}
	if note != "" {
		body["note"] = note
	}
	if action == "merge" {
		body["fields"] = fields
	}
	var out ConflictDetail
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/sync/conflicts/" + url.PathEscape(id) + "/" + action, Auth: true, Body: body}, &out)
	return out, err
}

// ── Admin matches ───────────────────────────────────────────────────────

// AdminReopenMatch is POST /admin/matches/{id}/reopen.
func (c *Client) AdminReopenMatch(ctx context.Context, id, reason string) (map[string]any, error) {
	var out map[string]any
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/matches/" + url.PathEscape(id) + "/reopen", Auth: true, Body: map[string]any{"reason": reason}}, &out)
	return out, err
}

// AdminTransferLock is POST /admin/matches/{id}/lock/transfer (device id "" releases).
func (c *Client) AdminTransferLock(ctx context.Context, id, deviceID string) (map[string]any, error) {
	body := map[string]any{"device_id": nil}
	if deviceID != "" {
		body["device_id"] = deviceID
	}
	var out map[string]any
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/admin/matches/" + url.PathEscape(id) + "/lock/transfer", Auth: true, Body: body}, &out)
	return out, err
}
