// Package bindings holds the Wails services the UI calls (Section 10). Each
// method takes context.Context first, decodes its DTO, calls one command or
// query, and returns a DTO or an *apperr.Error. No method returns a secret
// or SQL; no business rule lives here.
package bindings

import (
	"context"
	"encoding/json"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/upca/cricketsummary/internal/app"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/query"
)

// fail converts any error to *apperr.Error so the Wails message is plain
// English (Wails uses err.Error() as the JS message verbatim).
func fail(err error) error {
	if err == nil {
		return nil
	}
	return apperr.From(err)
}

// MarshalError is set as application.Options.MarshalError: the JS error's
// cause is the AppError JSON.
func MarshalError(err error) []byte {
	b, merr := json.Marshal(apperr.From(err))
	if merr != nil {
		return nil
	}
	return b
}

type base struct{ k *app.Kernel }

func (b base) user() (*app.UserSession, error) {
	u, err := b.k.User()
	return u, fail(err)
}

func (b base) env() (*core.Env, error) {
	u, err := b.user()
	if err != nil {
		return nil, err
	}
	return u.Env, nil
}

func (b base) q() (query.Queries, error) {
	u, err := b.user()
	if err != nil {
		return query.Queries{}, err
	}
	return u.Q, nil
}

// superAdmin refuses non-admins before any request is sent (Section 10.1).
func (b base) superAdmin() error {
	u, err := b.user()
	if err != nil {
		return err
	}
	if !u.Session.SuperAdmin() {
		return apperr.WithMessage(apperr.Forbidden, "Only the Super Admin can do this.")
	}
	return nil
}

// Services returns every Wails service for registration.
func Services(k *app.Kernel) []application.Service {
	b := base{k: k}
	return []application.Service{
		application.NewService(&AppService{b}), application.NewService(&AuthService{b}),
		application.NewService(&ReferenceService{b}), application.NewService(&MasterService{b}),
		application.NewService(&PlayerService{b}), application.NewService(&TeamService{b}),
		application.NewService(&MatchService{b}), application.NewService(&InningsService{b}),
		application.NewService(&SyncService{b}), application.NewService(&SettingsService{b}),
		application.NewService(&RecoveryService{b}), application.NewService(&DevService{b}),
		application.NewService(&ReportService{b}), application.NewService(&ExportService{b}),
	}
}

// All returns the service instances (tests walk their DTOs).
func All(k *app.Kernel) []any {
	b := base{k: k}
	return []any{&AppService{b}, &AuthService{b}, &ReferenceService{b}, &MasterService{b}, &PlayerService{b}, &TeamService{b},
		&MatchService{b}, &InningsService{b}, &SyncService{b}, &SettingsService{b}, &RecoveryService{b}, &DevService{b},
		&ReportService{b}, &ExportService{b}}
}

// ── AppService ──────────────────────────────────────────────────────────

// AppService exposes startup state, version and health.
type AppService struct{ base }

// StartupState is everything a late-attaching UI needs to render startup.
type StartupState struct {
	Auth     app.AuthStateEvent `json:"auth"`
	DBHealth app.DBHealthEvent  `json:"db_health"`
	Steps    []app.StartupEvent `json:"steps"`
}

// StartupState returns the current startup, auth and database state.
// Example: AppService.StartupState() → {auth: {state: "READY_OFFLINE"}, …}
func (s *AppService) StartupState(_ context.Context) (StartupState, error) {
	return StartupState{Auth: s.k.AuthState(), DBHealth: s.k.DBHealth(), Steps: s.k.StartupSteps()}, nil
}

// VersionInfo describes this build.
type VersionInfo struct {
	Version    string `json:"version"`
	DevMode    bool   `json:"dev_mode"`
	FormulaSet string `json:"formula_set"`
}

// VersionInfo returns the build version and mode.
// Example: AppService.VersionInfo() → {version: "0.1.0-dev", dev_mode: true}
func (s *AppService) VersionInfo(_ context.Context) (VersionInfo, error) {
	return VersionInfo{Version: app.Version, DevMode: app.IsDev(), FormulaSet: formulaSetID()}, nil
}

// DatabaseHealth returns the db:health state.
// Example: AppService.DatabaseHealth() → {state: "ok"}
func (s *AppService) DatabaseHealth(_ context.Context) (app.DBHealthEvent, error) {
	return s.k.DBHealth(), nil
}

// OpenLogsFolder opens the log folder in Explorer.
// Example: AppService.OpenLogsFolder() → null
func (s *AppService) OpenLogsFolder(_ context.Context) error {
	return fail(openPath(s.k.LogsDir()))
}

// ── AuthService ─────────────────────────────────────────────────────────

// AuthService covers sign-in. Online login, 2FA and offline unlock arrive
// with the Laravel integration (D6); today it reports the session.
type AuthService struct{ base }

// SessionInfo is the signed-in user without any secret.
type SessionInfo struct {
	UserID     string   `json:"user_id"`
	Roles      []string `json:"roles"`
	SuperAdmin bool     `json:"super_admin"`
	Developer  bool     `json:"developer_profile"`
	State      string   `json:"state"`
}

// Session returns the signed-in user.
// Example: AuthService.Session() → {user_id: "0193…", roles: ["user"]}
func (s *AuthService) Session(_ context.Context) (SessionInfo, error) {
	u, err := s.user()
	if err != nil {
		return SessionInfo{State: s.k.AuthState().State}, nil
	}
	return SessionInfo{UserID: u.UserID, Roles: u.Session.Roles, SuperAdmin: u.Session.SuperAdmin(), Developer: u.Dev, State: s.k.AuthState().State}, nil
}

// Login signs in against the server. Not available until the backend
// integration is enabled.
// Example: AuthService.Login("9876543210", "secret") → error NEEDS_CONNECTION
func (s *AuthService) Login(_ context.Context, identifier, password string) error {
	_, _ = identifier, password
	return apperr.WithMessage(apperr.NeedsConnection, "Online sign-in is not enabled in this build yet. Use the developer profile.")
}

// Logout closes the local session. Local data stays on this device.
// Example: AuthService.Logout() → null
func (s *AuthService) Logout(_ context.Context) error {
	s.k.CloseUser()
	return nil
}

// ── ReferenceService ────────────────────────────────────────────────────

// ReferenceService returns option lists for forms (never hard-coded in React).
type ReferenceService struct{ base }

// All returns every reference list in one call.
// Example: ReferenceService.All(false) → {zones: […], dismissal_types: […]}
func (s *ReferenceService) All(ctx context.Context, includeInactive bool) (query.ReferenceData, error) {
	q, err := s.q()
	if err != nil {
		return query.ReferenceData{}, err
	}
	d, err := q.AllReference(ctx, includeInactive)
	return d, fail(err)
}

// List returns one reference list: zones, districts, competition_categories,
// player_types, batting_styles, bowling_types, dismissal_types, result_types.
// Example: ReferenceService.List("districts", false, "<zone id>") → [{id, name, …}]
func (s *ReferenceService) List(ctx context.Context, table string, includeInactive bool, zoneID string) ([]query.RefItem, error) {
	q, err := s.q()
	if err != nil {
		return nil, err
	}
	items, err := q.Reference(ctx, table, includeInactive, zoneID)
	return items, fail(err)
}
