package apiclient

import (
	"context"
	"net/http"
	"net/url"
)

// DeviceInfo is the login device block (BE §5.5, desktop §3.2).
type DeviceInfo struct {
	DeviceUUID string `json:"device_uuid"`
	Name       string `json:"name"`
	Platform   string `json:"platform"`
	OSVersion  string `json:"os_version,omitempty"`
	AppVersion string `json:"app_version,omitempty"`
	PublicKey  string `json:"public_key"`
}

// User is BE's user payload.
type User struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Username           *string  `json:"username"`
	Phone              *string  `json:"phone"`
	Roles              []string `json:"roles"`
	Permissions        []string `json:"permissions,omitempty"`
	TwoFactorEnabled   bool     `json:"two_factor_enabled"`
	MustChangePassword bool     `json:"must_change_password"`
}

// Device is BE's device payload.
type Device struct {
	ID              string  `json:"id"`
	DeviceUUID      string  `json:"device_uuid"`
	Name            *string `json:"name"`
	Platform        *string `json:"platform"`
	AppVersion      *string `json:"app_version,omitempty"`
	OSVersion       *string `json:"os_version,omitempty"`
	LastSeenAt      *string `json:"last_seen_at,omitempty"`
	RevokedAt       *string `json:"revoked_at,omitempty"`
	WipeRequestedAt *string `json:"wipe_requested_at,omitempty"`
	WipeConfirmedAt *string `json:"wipe_confirmed_at,omitempty"`
	IsCurrent       bool    `json:"is_current,omitempty"`
}

// Tokens is a session's credentials. Never leaves internal/auth.
type Tokens struct {
	TwoFactorRequired bool    `json:"two_factor_required"`
	ChallengeToken    string  `json:"challenge_token,omitempty"`
	AccessToken       string  `json:"access_token"`
	AccessExpiresAt   string  `json:"access_expires_at"`
	RefreshToken      string  `json:"refresh_token"`
	RefreshExpiresAt  string  `json:"refresh_expires_at"`
	OfflineGrant      string  `json:"offline_grant"`
	User              *User   `json:"user"`
	Device            *Device `json:"device"`
}

// Login is POST /auth/login.
func (c *Client) Login(ctx context.Context, identifier, password string, dev DeviceInfo) (Tokens, Meta, error) {
	var out Tokens
	m, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/login",
		Body: map[string]any{"identifier": identifier, "password": password, "device": dev}}, &out)
	return out, m, err
}

// Challenge is POST /auth/2fa/challenge with a code or a recovery code.
func (c *Client) Challenge(ctx context.Context, challengeToken, code, recoveryCode string) (Tokens, Meta, error) {
	body := map[string]any{"challenge_token": challengeToken}
	if recoveryCode != "" {
		body["recovery_code"] = recoveryCode
	} else {
		body["code"] = code
	}
	var out Tokens
	m, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/2fa/challenge", Body: body}, &out)
	return out, m, err
}

// Refresh is POST /auth/refresh. Retried only with the same request id.
func (c *Client) Refresh(ctx context.Context, refreshToken, requestID, deviceUUID string) (Tokens, Meta, error) {
	var out Tokens
	m, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/refresh", Idempotent: true,
		Body: map[string]any{"refresh_token": refreshToken, "request_id": requestID, "device_uuid": deviceUUID}}, &out)
	return out, m, err
}

// Me is GET /auth/me.
func (c *Client) Me(ctx context.Context) (User, error) {
	var out struct {
		User User `json:"user"`
	}
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/auth/me", Auth: true, Idempotent: true}, &out)
	return out.User, err
}

// Logout is POST /auth/logout.
func (c *Client) Logout(ctx context.Context) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/logout", Auth: true}, nil)
	return err
}

// LogoutAll is POST /auth/logout-all.
func (c *Client) LogoutAll(ctx context.Context, password string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/logout-all", Auth: true, Body: map[string]any{"password": password}}, nil)
	return err
}

// ChangePassword is POST /auth/password/change; it returns fresh tokens.
func (c *Client) ChangePassword(ctx context.Context, current, next, confirmation string) (Tokens, error) {
	var out Tokens
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/password/change", Auth: true, Body: map[string]any{
		"current_password": current, "new_password": next, "new_password_confirmation": confirmation}}, &out)
	return out, err
}

// ForgotPassword is POST /auth/password/forgot (503 FEATURE_DISABLED today).
func (c *Client) ForgotPassword(ctx context.Context, phone string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/password/forgot", Body: map[string]any{"phone": phone}}, nil)
	return err
}

// ResetPassword is POST /auth/password/reset (503 FEATURE_DISABLED today).
func (c *Client) ResetPassword(ctx context.Context, phone, otp, next string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/password/reset", Body: map[string]any{
		"phone": phone, "otp": otp, "new_password": next, "new_password_confirmation": next}}, nil)
	return err
}

// GrantKey is a published offline-grant public key.
type GrantKey struct {
	Kid       string  `json:"kid"`
	PublicKey string  `json:"public_key"`
	IsActive  bool    `json:"is_active"`
	RetiredAt *string `json:"retired_at"`
}

// Keys is GET /auth/keys.
func (c *Client) Keys(ctx context.Context) ([]GrantKey, error) {
	var out struct {
		Keys []GrantKey `json:"keys"`
	}
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/auth/keys", Idempotent: true}, &out)
	return out.Keys, err
}

// Health is GET /health.
type Health struct {
	Status     string `json:"status"`
	Database   string `json:"database"`
	AppVersion string `json:"app_version"`
	Time       string `json:"time"`
}

// Health is GET /health (no retries: it is the connectivity probe).
func (c *Client) Health(ctx context.Context) (Health, Meta, error) {
	var out Health
	m, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/health"}, &out)
	return out, m, err
}

// ServerInfo is GET /server/info: whether this month's server charge is paid,
// and the notice to show while it is not.
type ServerInfo struct {
	RenewalMonth string  `json:"renewal_month"`
	Paid         bool    `json:"paid"`
	ShowPopup    bool    `json:"show_popup"`
	HTML         *string `json:"html"`
}

// ServerInfo is GET /server/info (public, no retries: it is asked again later).
func (c *Client) ServerInfo(ctx context.Context) (ServerInfo, error) {
	var out ServerInfo
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/server/info"}, &out)
	return out, err
}

// ── Two-factor ──────────────────────────────────────────────────────────

// TwoFactorStatus is GET /auth/2fa.
type TwoFactorStatus struct {
	Enabled             bool    `json:"enabled"`
	ConfirmedAt         *string `json:"confirmed_at"`
	SecretVersion       int     `json:"secret_version"`
	UnusedRecoveryCodes int     `json:"unused_recovery_codes"`
}

// TwoFactorStatus is GET /auth/2fa.
func (c *Client) TwoFactorStatus(ctx context.Context) (TwoFactorStatus, error) {
	var out TwoFactorStatus
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/auth/2fa", Auth: true, Idempotent: true}, &out)
	return out, err
}

// TwoFactorSetup is the pending secret and its QR code.
type TwoFactorSetup struct {
	Secret     string `json:"secret"`
	OtpauthURI string `json:"otpauth_uri"`
	QRSvg      string `json:"qr_svg"`
}

// TwoFactorSetup is POST /auth/2fa/setup.
func (c *Client) TwoFactorSetup(ctx context.Context, password string) (TwoFactorSetup, error) {
	var out TwoFactorSetup
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/2fa/setup", Auth: true, Body: map[string]any{"password": password}}, &out)
	return out, err
}

// TwoFactorConfirm is POST /auth/2fa/confirm; it returns the recovery codes.
func (c *Client) TwoFactorConfirm(ctx context.Context, code string) ([]string, error) {
	var out struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/2fa/confirm", Auth: true, Body: map[string]any{"code": code}}, &out)
	return out.RecoveryCodes, err
}

// TwoFactorDisable is POST /auth/2fa/disable.
func (c *Client) TwoFactorDisable(ctx context.Context, password, code string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/2fa/disable", Auth: true, Body: map[string]any{"password": password, "code": code}}, nil)
	return err
}

// TwoFactorRecoveryCodes is POST /auth/2fa/recovery-codes.
func (c *Client) TwoFactorRecoveryCodes(ctx context.Context, password, code string) ([]string, error) {
	var out struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/2fa/recovery-codes", Auth: true, Body: map[string]any{"password": password, "code": code}}, &out)
	return out.RecoveryCodes, err
}

// OfflineSecret is the TOTP secret sealed to this device's X25519 key.
type OfflineSecret struct {
	SealedSecret  string `json:"sealed_secret"`
	SecretVersion int    `json:"secret_version"`
	Algorithm     string `json:"algorithm"`
	Digits        int    `json:"digits"`
	Period        int    `json:"period"`
}

// OfflineSecret is POST /auth/2fa/offline-secret.
func (c *Client) OfflineSecret(ctx context.Context, code string) (OfflineSecret, error) {
	var out OfflineSecret
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/auth/2fa/offline-secret", Auth: true, Body: map[string]any{"code": code}}, &out)
	return out, err
}

// ── Own devices ─────────────────────────────────────────────────────────

// Devices is GET /devices.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	var out []Device
	_, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/devices", Auth: true, Idempotent: true}, &out)
	return out, err
}

// RenameDevice is PATCH /devices/{id}.
func (c *Client) RenameDevice(ctx context.Context, id, name string) (Device, error) {
	var out Device
	_, err := c.Do(ctx, Request{Method: http.MethodPatch, Path: "/devices/" + url.PathEscape(id), Auth: true, Body: map[string]any{"name": name}}, &out)
	return out, err
}

// UpdateCurrentDevice is PUT /devices/current.
func (c *Client) UpdateCurrentDevice(ctx context.Context, appVersion, osVersion string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPut, Path: "/devices/current", Auth: true, Body: map[string]any{"app_version": appVersion, "os_version": osVersion}}, nil)
	return err
}

// RevokeDevice is DELETE /devices/{id}.
func (c *Client) RevokeDevice(ctx context.Context, id string, wipe bool) error {
	_, err := c.Do(ctx, Request{Method: http.MethodDelete, Path: "/devices/" + url.PathEscape(id), Auth: true, Body: map[string]any{"wipe": wipe}}, nil)
	return err
}

// WipeConfirm is POST /devices/wipe-confirm (no bearer: the refresh token proves it).
func (c *Client) WipeConfirm(ctx context.Context, refreshToken, deviceUUID string) error {
	_, err := c.Do(ctx, Request{Method: http.MethodPost, Path: "/devices/wipe-confirm", Idempotent: true,
		Body: map[string]any{"refresh_token": refreshToken, "device_uuid": deviceUUID}}, nil)
	return err
}
