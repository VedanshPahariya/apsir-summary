package bindings

import (
	"context"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/app"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/platform"
)

// online refuses before any request when no server session exists.
func (b base) online() error {
	if !b.k.Auth.HasSession() {
		return apperr.WithMessage(apperr.Unauthenticated, "Sign in to continue.")
	}
	return nil
}

func apiFail(err error) error {
	if err == nil {
		return nil
	}
	return app.APIError(err)
}

// ── AuthService ─────────────────────────────────────────────────────────

// AuthService covers sign-in, offline unlock and the account (desktop §3).
// No method returns a token, the grant or a TOTP secret.
type AuthService struct{ base }

// SessionInfo is the signed-in user without any secret.
type SessionInfo struct {
	UserID             string   `json:"user_id"`
	Name               string   `json:"name"`
	Username           string   `json:"username"`
	Phone              string   `json:"phone"`
	Roles              []string `json:"roles"`
	SuperAdmin         bool     `json:"super_admin"`
	State              string   `json:"state"`
	Online             bool     `json:"online"`
	OfflineUntil       string   `json:"offline_until"`
	TwoFactorEnabled   bool     `json:"two_factor_enabled"`
	AuthenticatorReady bool     `json:"authenticator_ready"`
	MustChangePassword bool     `json:"must_change_password"`
	ClockWarning       bool     `json:"clock_warning"`
	UpgradeMessage     string   `json:"upgrade_message"`
}

// Session returns the signed-in user (also before the database opens).
// Example: AuthService.Session() → {user_id: "0193…", roles: ["user"], online: true, offline_until: "2027-01-10T09:00:00Z"}
func (s *AuthService) Session(_ context.Context) (SessionInfo, error) {
	k := s.k
	info := SessionInfo{State: k.AuthState().State, UserID: k.Auth.UserID(), Roles: k.Auth.Roles(), Online: k.Auth.Online(),
		ClockWarning: k.Auth.ClockWarning(), UpgradeMessage: k.Auth.UpgradeRequired()}
	gi := k.Auth.GrantInfo()
	info.OfflineUntil, info.TwoFactorEnabled, info.AuthenticatorReady = gi.OfflineUntil, gi.TwoFactorEnabled, gi.TOTPReady
	if p := k.Auth.Profile(); p != nil {
		info.Name, info.MustChangePassword = p.Name, p.MustChangePassword
		if p.Username != nil {
			info.Username = *p.Username
		}
		if p.Phone != nil {
			info.Phone = *p.Phone
		}
		info.TwoFactorEnabled = info.TwoFactorEnabled || p.TwoFactorEnabled
	} else if u, err := s.user(); err == nil {
		qq := u.Q
		if lu, err := qq.LocalUser(context.Background(), u.UserID); err == nil {
			info.Name, info.Username, info.Phone = lu.Name, lu.Username, lu.Phone
		}
	}
	for _, r := range info.Roles {
		if r == "super_admin" {
			info.SuperAdmin = true
		}
	}
	return info, nil
}

// ServerStatus describes the server connection for the sign-in screen.
type ServerStatus struct {
	State     string `json:"state"` // online | unreachable
	Message   string `json:"message"`
	ServerURL string `json:"server_url"`
}

// ServerStatus probes GET /health (3 s).
// Example: AuthService.ServerStatus() → {state: "online", server_url: "http://apsir.cricweb.in/api/v1"}
func (s *AuthService) ServerStatus(ctx context.Context) (ServerStatus, error) {
	st := ServerStatus{ServerURL: s.k.BaseURL()}
	hctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, _, err := s.k.API.Health(hctx); err != nil {
		st.State, st.Message = "unreachable", "The UPCA server cannot be reached. Check the connection or the server address."
		return st, nil
	}
	st.State = "online"
	return st, nil
}

// thisComputer reports a loopback host, where plain HTTP is safe.
func thisComputer(host string) bool {
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
}

// plainHTTPAllowed reports whether a host may be used without HTTPS: this
// computer, or the default server while its own address is plain HTTP.
func plainHTTPAllowed(host string) bool {
	d, err := url.Parse(app.APIBaseURL)
	return thisComputer(host) || (err == nil && d.Scheme == "http" && strings.EqualFold(host, d.Hostname()))
}

// SetServerURL changes the server address (only while signed out); an empty
// address goes back to the default.
// Example: AuthService.SetServerURL("https://upca.example.org/api/v1") → null
func (s *AuthService) SetServerURL(_ context.Context, raw string) error {
	if s.k.Auth.HasSession() {
		return apperr.WithMessage(apperr.Forbidden, "Sign out before changing the server address.")
	}
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return apperr.WithDetails(apperr.ValidationFailed, map[string][]string{"server_url": {"Enter a full address like https://server/api/v1."}})
		}
		if app.HTTPSOnly() && u.Scheme != "https" && !plainHTTPAllowed(u.Hostname()) {
			return apperr.WithDetails(apperr.ValidationFailed, map[string][]string{"server_url": {"The server address must start with https://."}})
		}
	}
	return fail(s.k.Settings.Update(func(g *platform.GlobalSettings) { g.APIBaseURL = raw }))
}

// LoginResult tells the sign-in screen what comes next.
type LoginResult struct {
	Result  string             `json:"result"` // ok | two_factor_required | device_limit
	State   string             `json:"state"`
	Devices []apiclient.Device `json:"devices,omitempty"`
}

// Login signs in with a phone number or username and the password.
// Example: AuthService.Login("9876543210", "…") → {result: "ok", state: "READY"}
func (s *AuthService) Login(ctx context.Context, identifier, password string) (LoginResult, error) {
	if strings.TrimSpace(identifier) == "" || password == "" {
		return LoginResult{}, apperr.WithMessage(apperr.LocalValidation, "Enter your phone number or username and your password.")
	}
	res, err := s.k.Login(ctx, identifier, password)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Result: res.Result, Devices: res.Devices, State: s.k.AuthState().State}, nil
}

// SubmitTwoFactor finishes sign-in with an authenticator or recovery code.
// Example: AuthService.SubmitTwoFactor("123456", "") → "TOTP_SETUP_REQUIRED"
func (s *AuthService) SubmitTwoFactor(ctx context.Context, code, recoveryCode string) (string, error) {
	return s.k.SubmitTwoFactor(ctx, code, recoveryCode)
}

// ProvisionOfflineTOTP sets up offline unlock with a fresh code (a later
// 30-second step than the sign-in code).
// Example: AuthService.ProvisionOfflineTOTP("654321") → null
func (s *AuthService) ProvisionOfflineTOTP(ctx context.Context, code string) error {
	return s.k.ProvisionTOTP(ctx, code)
}

// UnlockOffline checks the authenticator code on this device (every launch
// when two-step verification is on).
// Example: AuthService.UnlockOffline("123456") → null
func (s *AuthService) UnlockOffline(ctx context.Context, code string) error {
	return s.k.UnlockTOTP(ctx, code)
}

// UnlockStatus reports a lockout after wrong codes.
type UnlockStatus struct {
	LockedUntil string `json:"locked_until"`
	Failed      int    `json:"failed"`
}

// UnlockStatus returns the persisted wrong-code lockout.
// Example: AuthService.UnlockStatus() → {locked_until: "", failed: 2}
func (s *AuthService) UnlockStatus(_ context.Context) (UnlockStatus, error) {
	st := s.k.Auth.TOTPStatus()
	return UnlockStatus{LockedUntil: st.LockedUntil, Failed: st.Failed}, nil
}

// Logout signs out on this device; local data stays.
// Example: AuthService.Logout() → null
func (s *AuthService) Logout(ctx context.Context) error {
	s.k.Logout(ctx)
	return nil
}

// LogoutAll signs out every device of this account (online).
// Example: AuthService.LogoutAll("…") → null
func (s *AuthService) LogoutAll(ctx context.Context, password string) error {
	if err := s.online(); err != nil {
		return err
	}
	return s.k.LogoutAll(ctx, password)
}

// ChangePassword changes the password (online).
// Example: AuthService.ChangePassword("old", "new12345", "new12345") → null
func (s *AuthService) ChangePassword(ctx context.Context, current, next, confirmation string) error {
	if err := s.online(); err != nil {
		return err
	}
	if next != confirmation {
		return apperr.WithDetails(apperr.LocalValidation, map[string][]string{"new_password_confirmation": {"The passwords do not match."}})
	}
	return s.k.ChangePassword(ctx, current, next, confirmation)
}

// ForgotPassword asks for a reset code (shows "Ask your administrator" until SMS exists).
// Example: AuthService.ForgotPassword("9876543210") → error FEATURE_DISABLED
func (s *AuthService) ForgotPassword(ctx context.Context, phone string) error {
	return apiFail(s.k.API.ForgotPassword(ctx, phone))
}

// ResetPassword completes a self-service reset (disabled on the server today).
// Example: AuthService.ResetPassword("9876543210", "123456", "new12345") → error FEATURE_DISABLED
func (s *AuthService) ResetPassword(ctx context.Context, phone, otp, next string) error {
	return apiFail(s.k.API.ResetPassword(ctx, phone, otp, next))
}

// ── TwoFactorService ────────────────────────────────────────────────────

// TwoFactorService manages the user's own two-step verification (online).
type TwoFactorService struct{ base }

// TwoFactorStatus is GET /auth/2fa.
type TwoFactorStatus struct {
	Enabled            bool    `json:"enabled"`
	ConfirmedAt        *string `json:"confirmed_at"`
	BackupCodesLeft    int     `json:"backup_codes_left"`
	AuthenticatorReady bool    `json:"authenticator_ready"`
}

// Status returns the 2FA state.
// Example: TwoFactorService.Status() → {enabled: true, backup_codes_left: 8}
func (s *TwoFactorService) Status(ctx context.Context) (TwoFactorStatus, error) {
	if err := s.online(); err != nil {
		return TwoFactorStatus{}, err
	}
	st, err := s.k.API.TwoFactorStatus(ctx)
	if err != nil {
		return TwoFactorStatus{}, apiFail(err)
	}
	return TwoFactorStatus{Enabled: st.Enabled, ConfirmedAt: st.ConfirmedAt, BackupCodesLeft: st.UnusedRecoveryCodes,
		AuthenticatorReady: s.k.Auth.GrantInfo().TOTPReady}, nil
}

// SetupInfo is shown once while adding the authenticator.
type SetupInfo struct {
	OtpauthURI string `json:"otpauth_uri"`
	QRSvg      string `json:"qr_svg"`
	ManualKey  string `json:"manual_key"`
}

// BeginSetup starts 2FA setup (password required).
// Example: TwoFactorService.BeginSetup("…") → {otpauth_uri: "otpauth://totp/…", qr_svg: "<svg…", manual_key: "JBSW…"}
func (s *TwoFactorService) BeginSetup(ctx context.Context, password string) (SetupInfo, error) {
	if err := s.online(); err != nil {
		return SetupInfo{}, err
	}
	r, err := s.k.API.TwoFactorSetup(ctx, password)
	return SetupInfo{OtpauthURI: r.OtpauthURI, QRSvg: r.QRSvg, ManualKey: r.Secret}, apiFail(err)
}

// RecoveryCodes are shown once and never stored.
type RecoveryCodes struct {
	Codes []string `json:"codes"`
}

// Confirm enables 2FA with a code; then ProvisionOfflineTOTP with the next code.
// Example: TwoFactorService.Confirm("123456") → {codes: ["ABCD-EFGH", …]}
func (s *TwoFactorService) Confirm(ctx context.Context, code string) (RecoveryCodes, error) {
	if err := s.online(); err != nil {
		return RecoveryCodes{}, err
	}
	c, err := s.k.API.TwoFactorConfirm(ctx, code)
	return RecoveryCodes{Codes: c}, apiFail(err)
}

// Disable turns 2FA off (password and a current code).
// Example: TwoFactorService.Disable("…", "123456") → null
func (s *TwoFactorService) Disable(ctx context.Context, password, code string) error {
	if err := s.online(); err != nil {
		return err
	}
	if err := s.k.API.TwoFactorDisable(ctx, password, code); err != nil {
		return apiFail(err)
	}
	s.k.NudgeSync() // the next status call brings a grant without 2FA
	return nil
}

// RegenerateRecoveryCodes replaces the recovery codes.
// Example: TwoFactorService.RegenerateRecoveryCodes("…", "123456") → {codes: […]}
func (s *TwoFactorService) RegenerateRecoveryCodes(ctx context.Context, password, code string) (RecoveryCodes, error) {
	if err := s.online(); err != nil {
		return RecoveryCodes{}, err
	}
	c, err := s.k.API.TwoFactorRecoveryCodes(ctx, password, code)
	return RecoveryCodes{Codes: c}, apiFail(err)
}

// ── DeviceService ───────────────────────────────────────────────────────

// DeviceService manages the user's own devices (online).
type DeviceService struct{ base }

// ListMine lists this account's devices.
// Example: DeviceService.ListMine() → [{id, name, platform, last_seen_at, is_current}]
func (s *DeviceService) ListMine(ctx context.Context) ([]apiclient.Device, error) {
	if err := s.online(); err != nil {
		return nil, err
	}
	d, err := s.k.API.Devices(ctx)
	if d == nil {
		d = []apiclient.Device{}
	}
	return d, apiFail(err)
}

// Rename renames a device.
// Example: DeviceService.Rename("0193…", "Scorer laptop") → {id, name}
func (s *DeviceService) Rename(ctx context.Context, id, name string) (apiclient.Device, error) {
	if err := s.online(); err != nil {
		return apiclient.Device{}, err
	}
	if strings.TrimSpace(name) == "" {
		return apiclient.Device{}, apperr.WithDetails(apperr.LocalValidation, map[string][]string{"name": {"Enter a name."}})
	}
	d, err := s.k.API.RenameDevice(ctx, id, strings.TrimSpace(name))
	return d, apiFail(err)
}

// Revoke signs a device out (optionally ordering a wipe).
// Example: DeviceService.Revoke("0193…", false) → null
func (s *DeviceService) Revoke(ctx context.Context, id string, wipe bool) error {
	if err := s.online(); err != nil {
		return err
	}
	return apiFail(s.k.API.RevokeDevice(ctx, id, wipe))
}

// RetryStartup runs the sign-in check again (Connect to continue → Try again).
// Example: AuthService.RetryStartup() → null
func (s *AuthService) RetryStartup(ctx context.Context) error {
	switch s.k.AuthState().State {
	case app.StateConnectToContinue, app.StateLoginRequired:
		s.k.Start(ctx)
	}
	return nil
}
