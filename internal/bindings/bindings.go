// Package bindings holds the Wails services the UI calls (Section 10). Each
// method takes context.Context first, decodes its DTO, calls one command or
// query, and returns a DTO or an *apperr.Error. No method returns a secret
// or SQL; no business rule lives here.
package bindings

import (
	"context"
	"encoding/json"
	"strings"
	"time"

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
		application.NewService(&RecoveryService{b}), application.NewService(&ReportService{b}),
		application.NewService(&ExportService{b}), application.NewService(&TwoFactorService{b}),
		application.NewService(&DeviceService{b}), application.NewService(&AdminService{b}),
	}
}

// All returns the service instances (tests walk their DTOs).
func All(k *app.Kernel) []any {
	b := base{k: k}
	return []any{&AppService{b}, &AuthService{b}, &ReferenceService{b}, &MasterService{b}, &PlayerService{b}, &TeamService{b},
		&MatchService{b}, &InningsService{b}, &SyncService{b}, &SettingsService{b}, &RecoveryService{b},
		&ReportService{b}, &ExportService{b}, &TwoFactorService{b}, &DeviceService{b}, &AdminService{b}}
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
	FormulaSet string `json:"formula_set"`
	ServerURL  string `json:"server_url"`
}

// VersionInfo returns the build version and mode.
// Example: AppService.VersionInfo() → {version: "0.1.0", formula_set: "be_v1", server_url: "http://apsir.cricweb.in/api/v1"}
func (s *AppService) VersionInfo(_ context.Context) (VersionInfo, error) {
	return VersionInfo{Version: app.Version, FormulaSet: formulaSetID(), ServerURL: s.k.BaseURL()}, nil
}

// ServerInfo is the server's renewal notice.
type ServerInfo struct {
	ShowPopup bool `json:"show_popup"`
	// HTML is the notice as the server wrote it. It is not trusted: the UI
	// shows it in a frame that cannot run scripts.
	HTML string `json:"html"`
}

// maxNoticeHTML bounds what the server may put on screen.
const maxNoticeHTML = 256 << 10

// ServerInfo returns the notice the server wants shown (GET /server/info).
// Only a signed-in Super Admin gets it; for anyone else the server is not even
// asked. It is a reminder only: offline, on an older server or on any error there is
// nothing to show and the app carries on.
// Example: AppService.ServerInfo() → {show_popup: true, html: "<div>…</div>"}
func (s *AppService) ServerInfo(ctx context.Context) (ServerInfo, error) {
	if s.superAdmin() != nil {
		return ServerInfo{}, nil
	}
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	in, err := s.k.API.ServerInfo(c)
	if err != nil || !in.ShowPopup || in.HTML == nil || strings.TrimSpace(*in.HTML) == "" || len(*in.HTML) > maxNoticeHTML {
		return ServerInfo{}, nil
	}
	return ServerInfo{ShowPopup: true, HTML: *in.HTML}, nil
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
