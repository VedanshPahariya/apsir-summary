package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/nacl/box"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/clock"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
)

// Unlock states (desktop §3.5 plus owner decisions in DECISIONS.md).
const (
	StateLoginRequired          = "LOGIN_REQUIRED"
	StateConnectToContinue      = "CONNECT_TO_CONTINUE"
	StateTOTPRequired           = "TOTP_REQUIRED"
	StateTOTPSetupRequired      = "TOTP_SETUP_REQUIRED"
	StatePasswordChangeRequired = "PASSWORD_CHANGE_REQUIRED"
	StateReady                  = "READY"
	StateReadyOffline           = "READY_OFFLINE"
)

// Outcome is where sign-in or startup leaves the app.
type Outcome struct {
	State  string
	UserID string
	Online bool
	Reason string
	// User is the latest server profile (online) or nil (offline).
	User *apiclient.User
}

// LoginResult is what the login screen needs (no secrets).
type LoginResult struct {
	Result  string             `json:"result"` // ok | two_factor_required | device_limit
	Devices []apiclient.Device `json:"devices,omitempty"`
	Outcome Outcome            `json:"-"`
}

// Errors the UI maps to messages.
var (
	ErrLoginRequired   = errors.New("LOGIN_REQUIRED")
	ErrTOTPLocked      = errors.New("TOTP_LOCKED")
	ErrTOTPWrong       = errors.New("INVALID_2FA_CODE")
	ErrNoTOTPSecret    = errors.New("TOTP_NOT_PROVISIONED")
	ErrNoChallenge     = errors.New("CHALLENGE_EXPIRED")
	ErrRefreshUnknown  = errors.New("REFRESH_OUTCOME_UNKNOWN")
	ErrClockRollback   = clock.ErrClockRollback
	errNoSession       = errors.New("no session")
	refreshReplayLimit = 100 * time.Second
	// refreshTimeout bounds one refresh call. It runs on its own context, so
	// a caller that gives up (a short health probe, a closed screen) never
	// abandons a refresh half-way.
	refreshTimeout = 30 * time.Second
)

// replayDelays are the waits before each background replay of a refresh
// whose answer was lost; they all fall inside the server's replay window.
var replayDelays = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second, 30 * time.Second}

// SessionEnd is reported when the server ends the session (desktop §3.4).
type SessionEnd struct {
	UserID string
	Code   string // SESSION_REVOKED | REFRESH_REUSED | ACCOUNT_DISABLED | REFRESH_OUTCOME_UNKNOWN | OFFLINE_EXPIRED
	Wipe   bool
}

// Config builds a Manager.
type Config struct {
	API           *apiclient.Client
	Secrets       secretstore.Store
	Settings      *platform.SettingsStore
	Clock         clock.Clock
	Log           *slog.Logger
	AppVersion    string
	RefreshBefore time.Duration
	// OnSessionEnd runs (on its own goroutine) when the server ends the
	// session or the offline window closes; the kernel closes the database
	// and, for a wipe, calls Wipe.
	OnSessionEnd func(SessionEnd)
	// HealthTimeout bounds the startup connectivity probe (3 s).
	HealthTimeout time.Duration
	// Sleep waits between background refresh replays; nil uses real time.
	// Tests pass their own. Returning an error stops the replays.
	Sleep func(context.Context, time.Duration) error
}

// Manager owns the signed-in session. It implements apiclient.Credentials.
type Manager struct {
	cfg Config
	sec secrets

	mu         sync.Mutex
	dev        DeviceIdentity
	userID     string
	sess       *SessionEntry
	rawGrant   string
	grant      *Grant
	user       *apiclient.User
	access     string
	renewAfter time.Time // when to renew access, on this computer's clock
	online     bool
	guard      *clock.Guard
	tg         TimeGuardEntry
	challenge  string
	chUser     *apiclient.User
	upgradeMsg string

	refreshMu sync.Mutex  // single flight
	replaying atomic.Bool // a background replay of a lost refresh is running
	tgl       sync.Mutex  // guards tg
}

// New builds a Manager and installs it as the client's credentials.
func New(cfg Config) *Manager {
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.RefreshBefore <= 0 {
		cfg.RefreshBefore = 5 * time.Minute
	}
	if cfg.HealthTimeout <= 0 {
		cfg.HealthTimeout = 3 * time.Second
	}
	m := &Manager{cfg: cfg, sec: secrets{cfg.Secrets}}
	cfg.API.SetCredentials(m)
	return m
}

// ── apiclient.Credentials ───────────────────────────────────────────────

// AccessToken returns a fresh access token, refreshing 5 minutes early.
func (m *Manager) AccessToken(ctx context.Context) (string, error) {
	m.mu.Lock()
	tok, renew, has := m.access, m.renewAfter, m.sess != nil
	m.mu.Unlock()
	if tok != "" && m.cfg.Clock.Now().Before(renew) {
		return tok, nil
	}
	if !has {
		return "", ErrLoginRequired
	}
	if err := m.refresh(ctx, tok); err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.access, nil
}

// ServerDeviceID is this device's server id.
func (m *Manager) ServerDeviceID() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sess == nil {
		return ""
	}
	return m.sess.ServerDeviceID
}

// RefreshAfter401 refreshes after a 401 unless another caller already did.
func (m *Manager) RefreshAfter401(ctx context.Context, rejected string) error {
	return m.refresh(ctx, rejected)
}

// ── accessors ───────────────────────────────────────────────────────────

// UserID is the signed-in user ("" when none).
func (m *Manager) UserID() string { m.mu.Lock(); defer m.mu.Unlock(); return m.userID }

// Online reports whether the last server call succeeded.
func (m *Manager) Online() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.online }

// SetOnline records connectivity seen by other callers (sync, probes).
func (m *Manager) SetOnline(v bool) { m.mu.Lock(); m.online = v; m.mu.Unlock() }

// HasSession reports a stored refresh session.
func (m *Manager) HasSession() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.sess != nil }

// Roles are the server roles online, the grant's roles offline (§3.6 rule 4).
func (m *Manager) Roles() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.online && m.user != nil {
		return append([]string(nil), m.user.Roles...)
	}
	if m.grant != nil {
		return append([]string(nil), m.grant.Roles...)
	}
	if m.user != nil {
		return append([]string(nil), m.user.Roles...)
	}
	return nil
}

// Profile is the latest server user payload, if any.
func (m *Manager) Profile() *apiclient.User {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.user == nil {
		return nil
	}
	u := *m.user
	return &u
}

// GrantInfo is the non-secret part of the grant for the UI.
type GrantInfo struct {
	OfflineUntil     string `json:"offline_until"`
	TwoFactorEnabled bool   `json:"two_factor_enabled"`
	TOTPReady        bool   `json:"totp_ready"`
}

// GrantInfo describes the current grant.
func (m *Manager) GrantInfo() GrantInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.grant == nil {
		return GrantInfo{}
	}
	gi := GrantInfo{OfflineUntil: m.grant.OfflineUntil.UTC().Format(time.RFC3339), TwoFactorEnabled: m.grant.TwoFactorEnabled}
	if m.userID != "" {
		var s TOTPSecret
		if ok, _ := m.sec.getJSON(userKey(m.userID, "totp"), &s); ok && s.Version == m.grant.TOTPSecretVersion {
			gi.TOTPReady = true
		}
	}
	return gi
}

// ClockWarning reports a Windows clock more than 2 minutes off the server.
func (m *Manager) ClockWarning() bool {
	m.mu.Lock()
	g := m.guard
	m.mu.Unlock()
	return g != nil && g.SkewTooLarge()
}

// UpgradeRequired is the server's 426 message, if one was seen.
func (m *Manager) UpgradeRequired() string { m.mu.Lock(); defer m.mu.Unlock(); return m.upgradeMsg }

// SetUpgradeRequired records a 426.
func (m *Manager) SetUpgradeRequired(msg string) { m.mu.Lock(); m.upgradeMsg = msg; m.mu.Unlock() }

// ── response observation (server time, grants) ─────────────────────────

// Observe is wired as apiclient.Config.OnResponse.
func (m *Manager) Observe(meta apiclient.Meta) {
	m.mu.Lock()
	g := m.guard
	m.mu.Unlock()
	if t, ok := meta.ServerTimeOrDate(); ok && g != nil {
		if err := g.ObserveServer(t); err != nil {
			m.cfg.Log.Warn("time guard not saved", "err", err)
		}
	}
	m.SetOnline(true)
	if meta.OfflineGrant != "" {
		m.acceptGrant(meta.OfflineGrant)
	}
}

// AcceptGrant verifies and stores a grant from any response (§3.4).
func (m *Manager) AcceptGrant(raw string) { m.acceptGrant(raw) }

func (m *Manager) acceptGrant(raw string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.userID == "" || m.sess == nil || raw == m.rawGrant {
		return
	}
	g, err := ParseGrant(raw, m.sec.grantKeys())
	if err == nil {
		err = CheckGrant(g, m.userID, m.sess.ServerDeviceID, "", m.cfg.Clock.Now())
	}
	if err != nil {
		m.cfg.Log.Warn("offline grant refused", "err", err.Error())
		return
	}
	if err := m.sec.s.Put(userKey(m.userID, "grant"), []byte(raw)); err != nil {
		m.cfg.Log.Error("grant not stored", "err", err)
		return
	}
	m.rawGrant, m.grant = raw, g
	if m.sess.SessionID == "" || m.sess.SessionID != g.SessionID {
		m.sess.SessionID = g.SessionID
		_ = m.sec.putJSON(userKey(m.userID, "session"), m.sess)
	}
	m.checkTOTPVersionLocked()
}

// checkTOTPVersionLocked deletes a stored TOTP secret the grant no longer
// matches (§3.8): 2FA off, or a new secret version.
func (m *Manager) checkTOTPVersionLocked() {
	if m.grant == nil {
		return
	}
	var s TOTPSecret
	ok, _ := m.sec.getJSON(userKey(m.userID, "totp"), &s)
	if ok && (!m.grant.TwoFactorEnabled || s.Version != m.grant.TOTPSecretVersion) {
		_ = m.sec.del(userKey(m.userID, "totp"))
	}
}

// ── startup (§3.5) ──────────────────────────────────────────────────────

// Startup runs the unlock state machine up to the point where the database
// may be opened (READY / READY_OFFLINE) or the user must act.
func (m *Manager) Startup(ctx context.Context) (Outcome, error) {
	dev, err := m.sec.deviceIdentity()
	if err != nil {
		return Outcome{State: StateLoginRequired, Reason: "secure_storage"}, err
	}
	m.mu.Lock()
	m.dev = dev
	m.mu.Unlock()

	userID := m.cfg.Settings.Get().LastUserID
	if userID == "" {
		return Outcome{State: StateLoginRequired}, nil
	}
	var sess SessionEntry
	ok, err := m.sec.getJSON(userKey(userID, "session"), &sess)
	if err != nil {
		return Outcome{State: StateLoginRequired, Reason: "secure_storage"}, err
	}
	if !ok || sess.RefreshToken == "" {
		return Outcome{State: StateLoginRequired}, nil
	}
	m.loadUser(userID, &sess)

	// Online: GET /health answers within 3 s → refresh.
	hctx, cancel := context.WithTimeout(ctx, m.cfg.HealthTimeout)
	_, _, herr := m.cfg.API.Health(hctx)
	cancel()
	if herr == nil {
		rerr := m.refresh(ctx, "")
		switch {
		case rerr == nil:
			return m.afterOnlineAuth(ctx), nil
		case apiclient.IsNetwork(rerr):
			// fall through to offline
		default:
			return m.outcomeForAuthError(rerr), nil
		}
	}
	m.SetOnline(false)
	return m.offlineOutcome(), nil
}

func (m *Manager) loadUser(userID string, sess *SessionEntry) {
	var tg TimeGuardEntry
	_, _ = m.sec.getJSON(userKey(userID, "timeguard"), &tg)
	raw, _ := m.sec.s.Get(userKey(userID, "grant"))
	m.mu.Lock()
	defer m.mu.Unlock()
	m.userID, m.sess, m.tg = userID, sess, tg
	m.access, m.renewAfter = "", time.Time{}
	m.rawGrant, m.grant = "", nil
	if len(raw) > 0 {
		if g, err := ParseGrant(string(raw), m.sec.grantKeys()); err == nil {
			m.rawGrant, m.grant = string(raw), g
		}
	}
	uid := userID
	m.guard = clock.NewGuard(m.cfg.Clock, tg.Clock, func(st clock.State) error {
		m.tgMu(func() { m.tg.Clock = st })
		return m.saveTimeGuard(uid)
	})
}

// tgMu runs f under the time-guard lock: the guard's persist hook may run
// while m.mu is held, so the time-guard copy uses its own short lock.
func (m *Manager) tgMu(f func()) { m.tgl.Lock(); f(); m.tgl.Unlock() }

func (m *Manager) saveTimeGuard(userID string) error {
	m.tgl.Lock()
	tg := m.tg
	m.tgl.Unlock()
	return m.sec.putJSON(userKey(userID, "timeguard"), tg)
}

// TickClock raises the wall-clock high-water mark (every minute, at shutdown).
func (m *Manager) TickClock() {
	m.mu.Lock()
	g := m.guard
	m.mu.Unlock()
	if g != nil {
		_ = g.Tick()
	}
}

// afterOnlineAuth decides the next state once the session is live.
func (m *Manager) afterOnlineAuth(ctx context.Context) Outcome {
	m.mu.Lock()
	uid := m.userID
	user := m.user
	m.online = true
	m.mu.Unlock()
	if user == nil {
		if u, err := m.cfg.API.Me(ctx); err == nil {
			m.mu.Lock()
			m.user = &u
			user = &u
			m.mu.Unlock()
		}
	}
	out := Outcome{UserID: uid, Online: true, User: user}
	if user != nil && user.MustChangePassword {
		out.State = StatePasswordChangeRequired
		return out
	}
	m.mu.Lock()
	twoFA := (m.grant != nil && m.grant.TwoFactorEnabled) || (user != nil && user.TwoFactorEnabled)
	m.mu.Unlock()
	if twoFA {
		if m.totpReady() {
			out.State = StateTOTPRequired
		} else {
			out.State = StateTOTPSetupRequired
		}
		return out
	}
	_ = m.sec.del(userKey(uid, "totp"))
	out.State = StateReady
	return out
}

func (m *Manager) totpReady() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.grant == nil {
		return false
	}
	var s TOTPSecret
	ok, _ := m.sec.getJSON(userKey(m.userID, "totp"), &s)
	return ok && s.Version == m.grant.TOTPSecretVersion
}

// offlineOutcome applies §3.5 steps 3–4 and the owner's 30-day rule.
func (m *Manager) offlineOutcome() Outcome {
	m.mu.Lock()
	uid, g, sess, guard := m.userID, m.grant, m.sess, m.guard
	m.mu.Unlock()
	out := Outcome{UserID: uid}
	if g == nil {
		m.cfg.Log.Warn("GRANT_INVALID", "reason", "missing or unverifiable")
		out.State, out.Reason = StateLoginRequired, "grant_invalid"
		return out
	}
	now, err := guard.OfflineNow()
	if err != nil {
		out.State, out.Reason = StateConnectToContinue, "clock_rollback"
		return out
	}
	if err := CheckGrant(g, uid, sess.ServerDeviceID, sess.SessionID, now); err != nil {
		if errors.Is(err, ErrGrantExpired) {
			// Owner rule: no refresh for 30 days → signed out, data kept.
			m.endLocal(uid, false)
			out.State, out.Reason = StateLoginRequired, "offline_expired"
			return out
		}
		m.cfg.Log.Warn("GRANT_INVALID", "reason", "identity or time")
		out.State, out.Reason = StateLoginRequired, "grant_invalid"
		return out
	}
	m.mu.Lock()
	m.checkTOTPVersionLocked()
	m.mu.Unlock()
	if g.TwoFactorEnabled {
		if !m.totpReady() {
			out.State, out.Reason = StateConnectToContinue, "totp_setup_needed"
			return out
		}
		out.State = StateTOTPRequired
		return out
	}
	out.State = StateReadyOffline
	return out
}

// OfflineWindowOpen re-checks the grant while running offline; false means
// the window closed (the caller signs the user out).
func (m *Manager) OfflineWindowOpen() bool {
	m.mu.Lock()
	g, guard, online, uid := m.grant, m.guard, m.online, m.userID
	m.mu.Unlock()
	if online || uid == "" || g == nil || guard == nil {
		return true
	}
	now, err := guard.OfflineNow()
	if err != nil {
		return false
	}
	return now.Before(g.OfflineUntil)
}

// ── login (§3.3) ───────────────────────────────────────────────────────

// Login signs in with identifier and password.
func (m *Manager) Login(ctx context.Context, identifier, password string) (LoginResult, error) {
	dev, err := m.sec.deviceIdentity()
	if err != nil {
		return LoginResult{}, err
	}
	m.mu.Lock()
	m.dev = dev
	m.mu.Unlock()
	t, meta, err := m.cfg.API.Login(ctx, strings.TrimSpace(identifier), password, m.deviceInfo(dev))
	if err != nil {
		if ae := apiclient.AsAPI(err); ae != nil && ae.Code == "DEVICE_LIMIT_REACHED" {
			return LoginResult{Result: "device_limit", Devices: devicesFrom(ae.Extra["devices"])}, nil
		}
		return LoginResult{}, err
	}
	if t.TwoFactorRequired {
		m.mu.Lock()
		m.challenge, m.chUser = t.ChallengeToken, t.User
		m.mu.Unlock()
		return LoginResult{Result: "two_factor_required"}, nil
	}
	out, err := m.acceptTokens(ctx, t, meta)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Result: "ok", Outcome: out}, nil
}

// SubmitTwoFactor finishes a 2FA login with a code or a recovery code.
func (m *Manager) SubmitTwoFactor(ctx context.Context, code, recoveryCode string) (Outcome, error) {
	m.mu.Lock()
	ch := m.challenge
	m.mu.Unlock()
	if ch == "" {
		return Outcome{}, ErrNoChallenge
	}
	t, meta, err := m.cfg.API.Challenge(ctx, ch, strings.TrimSpace(code), strings.TrimSpace(recoveryCode))
	if err != nil {
		if apiclient.HasCode(err, "CHALLENGE_EXPIRED") {
			m.mu.Lock()
			m.challenge, m.chUser = "", nil
			m.mu.Unlock()
		}
		return Outcome{}, err
	}
	m.mu.Lock()
	m.challenge, m.chUser = "", nil
	m.mu.Unlock()
	out, err := m.acceptTokens(ctx, t, meta)
	if err != nil {
		return Outcome{}, err
	}
	// The challenge code was verified by the server this launch; offline
	// provisioning still needs a code from a later step if no secret exists.
	if out.State == StateTOTPRequired {
		out.State = StateReady
	}
	return out, nil
}

func devicesFrom(v any) []apiclient.Device {
	list, _ := v.([]any)
	out := make([]apiclient.Device, 0, len(list))
	for _, x := range list {
		mm, _ := x.(map[string]any)
		d := apiclient.Device{ID: str(mm["id"]), DeviceUUID: str(mm["device_uuid"])}
		if s := str(mm["name"]); s != "" {
			d.Name = &s
		}
		if s := str(mm["platform"]); s != "" {
			d.Platform = &s
		}
		if s := str(mm["last_seen_at"]); s != "" {
			d.LastSeenAt = &s
		}
		out = append(out, d)
	}
	return out
}

func str(v any) string { s, _ := v.(string); return s }

func (m *Manager) deviceInfo(dev DeviceIdentity) apiclient.DeviceInfo {
	return apiclient.DeviceInfo{DeviceUUID: dev.DeviceUUID, Name: platform.ComputerName(), Platform: "windows",
		OSVersion: platform.OSVersion(), AppVersion: m.cfg.AppVersion, PublicKey: dev.PublicKey}
}

// acceptTokens stores a fresh login: session, grant, memory token, keys.
func (m *Manager) acceptTokens(ctx context.Context, t apiclient.Tokens, meta apiclient.Meta) (Outcome, error) {
	if t.User == nil || t.AccessToken == "" || t.RefreshToken == "" {
		return Outcome{}, fmt.Errorf("auth: incomplete login response")
	}
	m.refreshKeys(ctx)
	g, err := ParseGrant(t.OfflineGrant, m.sec.grantKeys())
	if err != nil {
		return Outcome{}, err
	}
	devID := g.DeviceID
	if t.Device != nil && t.Device.ID != "" {
		devID = t.Device.ID
	}
	if err := CheckGrant(g, t.User.ID, devID, "", m.cfg.Clock.Now()); err != nil {
		return Outcome{}, err
	}
	sess := &SessionEntry{RefreshToken: t.RefreshToken, SessionID: g.SessionID, ServerDeviceID: devID, RefreshExpiresAt: t.RefreshExpiresAt}
	uid := t.User.ID
	if err := m.sec.putJSON(userKey(uid, "session"), sess); err != nil {
		return Outcome{}, err
	}
	if err := m.sec.s.Put(userKey(uid, "grant"), []byte(t.OfflineGrant)); err != nil {
		return Outcome{}, storageErr(err)
	}
	m.loadUser(uid, sess)
	m.TickClock()
	renew := renewAt(m.cfg.Clock.Now(), meta.Date, t.AccessExpiresAt, m.cfg.RefreshBefore)
	m.mu.Lock()
	m.access, m.renewAfter = t.AccessToken, renew
	u := *t.User
	m.user = &u
	m.online = true
	m.checkTOTPVersionLocked()
	m.mu.Unlock()
	if err := m.cfg.Settings.Update(func(s *platform.GlobalSettings) { s.LastUserID = uid }); err != nil {
		return Outcome{}, err
	}
	return m.afterOnlineAuth(ctx), nil
}

// refreshKeys stores BE's published keys (embedded keys stay trusted).
func (m *Manager) refreshKeys(ctx context.Context) {
	keys, err := m.cfg.API.Keys(ctx)
	if err != nil {
		return
	}
	out := map[string]string{}
	for _, k := range keys {
		if k.Kid != "" && k.PublicKey != "" {
			out[k.Kid] = k.PublicKey
		}
	}
	maps.Copy(out, EmbeddedKeys)
	_ = m.sec.putJSON(keyGrantKeys, out)
}

// renewAt says when a token should be renewed, on this computer's clock. Its
// life is measured between the server's own times, so a wrong clock here does
// not matter. It is renewed `before` early, or half-way for a short token; an
// expiry that makes no sense gets 10 minutes, never a renewal per request.
func renewAt(now, server time.Time, expires string, before time.Duration) time.Time {
	if server.IsZero() {
		server = now
	}
	exp, err := time.Parse(time.RFC3339, expires)
	life := exp.Sub(server)
	switch {
	case err != nil || life <= 0:
		return now.Add(10 * time.Minute)
	case life <= 2*before:
		return now.Add(life / 2)
	}
	return now.Add(life - before)
}

// ── refresh (§3.4) ─────────────────────────────────────────────────────

func (m *Manager) refresh(ctx context.Context, rejected string) error {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()
	m.mu.Lock()
	if m.sess == nil {
		m.mu.Unlock()
		return ErrLoginRequired
	}
	// Single flight: someone refreshed while we waited.
	if m.access != "" && m.access != rejected && m.cfg.Clock.Now().Before(m.renewAfter) {
		m.mu.Unlock()
		return nil
	}
	sess := *m.sess
	uid := m.userID
	dev := m.dev
	m.mu.Unlock()
	if dev.DeviceUUID == "" {
		d, err := m.sec.deviceIdentity()
		if err != nil {
			return err
		}
		dev = d
		m.mu.Lock()
		m.dev = d
		m.mu.Unlock()
	}

	now := m.cfg.Clock.Now()
	if sess.Pending != nil && now.Sub(sess.Pending.StartedAt) > refreshReplayLimit {
		// The server keeps a refresh answer for 120 s, so a replay is no longer
		// possible. Ask again with a new request id and let the server decide:
		// if the lost request never reached it, the old token is still current
		// and this succeeds; if it was processed, the server reports the reuse
		// and ends the session, exactly as before.
		m.cfg.Log.Warn("refresh answer lost; asking again with a new request id")
		sess.Pending = nil
	}
	firstSend := sess.Pending == nil
	if firstSend {
		sess.Pending = &PendingRefresh{RequestID: uuid.Must(uuid.NewV7()).String(), StartedAt: now}
		if err := m.sec.putJSON(userKey(uid, "session"), &sess); err != nil {
			return err
		}
		m.setPending(uid, sess.Pending)
	}

	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
	t, meta, err := m.cfg.API.Refresh(rctx, sess.RefreshToken, sess.Pending.RequestID, dev.DeviceUUID)
	cancel()
	if err != nil {
		if apiclient.IsNetwork(err) {
			m.SetOnline(false)
			if firstSend && apiclient.NotSent(err) {
				// The request never left this computer: nothing to replay.
				sess.Pending = nil
				_ = m.sec.putJSON(userKey(uid, "session"), &sess)
				m.setPending(uid, nil)
			} else {
				// The answer may have been lost after the server rotated the
				// token: replay the same request id soon, inside the window.
				m.replaySoon(uid)
			}
			return err
		}
		ae := apiclient.AsAPI(err)
		// The server answered: the pending marker is resolved either way.
		sess.Pending = nil
		_ = m.sec.putJSON(userKey(uid, "session"), &sess)
		m.setPending(uid, nil)
		if ae != nil {
			m.cfg.Log.Warn("the server refused to renew the sign-in", "status", ae.Status, "reason", ae.Code)
			switch ae.Code {
			case "SESSION_REVOKED", "REFRESH_REUSED", "UNAUTHENTICATED", "INVALID_REFRESH_TOKEN":
				m.endSession(SessionEnd{UserID: uid, Code: codeOr(ae.Code, "SESSION_REVOKED"), Wipe: ae.Wipe})
			case "ACCOUNT_DISABLED":
				m.endSession(SessionEnd{UserID: uid, Code: "ACCOUNT_DISABLED"})
			case "CLIENT_UPGRADE_REQUIRED":
				m.SetUpgradeRequired(ae.Message)
			}
		}
		return err
	}
	renew := renewAt(m.cfg.Clock.Now(), meta.Date, t.AccessExpiresAt, m.cfg.RefreshBefore)
	sess.RefreshToken, sess.RefreshExpiresAt, sess.Pending = t.RefreshToken, t.RefreshExpiresAt, nil
	if err := m.sec.putJSON(userKey(uid, "session"), &sess); err != nil {
		return err
	}
	m.mu.Lock()
	if m.sess != nil && m.userID == uid {
		*m.sess = sess
		m.access, m.renewAfter = t.AccessToken, renew
		m.online = true
		if t.User != nil {
			u := *t.User
			m.user = &u
		}
	}
	m.mu.Unlock()
	m.TickClock()
	if t.OfflineGrant != "" {
		m.acceptGrant(t.OfflineGrant)
	}
	return nil
}

// setPending mirrors the persisted pending marker in memory.
func (m *Manager) setPending(uid string, p *PendingRefresh) {
	m.mu.Lock()
	if m.sess != nil && m.userID == uid {
		m.sess.Pending = p
	}
	m.mu.Unlock()
}

// replaySoon replays a refresh whose answer was lost, with the same request
// id, a few times inside the server's replay window, so a network blip at
// the moment the access token renews does not cost the session. Only one
// replay loop runs at a time; it stops once any refresh resolves the marker.
func (m *Manager) replaySoon(uid string) {
	if !m.replaying.CompareAndSwap(false, true) {
		return
	}
	sleep := m.cfg.Sleep
	if sleep == nil {
		sleep = func(ctx context.Context, d time.Duration) error {
			select {
			case <-time.After(d):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	go func() {
		defer m.replaying.Store(false)
		for _, d := range replayDelays {
			if err := sleep(context.Background(), d); err != nil {
				return
			}
			m.mu.Lock()
			pending := m.sess != nil && m.userID == uid && m.sess.Pending != nil
			m.mu.Unlock()
			if !pending {
				return
			}
			err := m.refresh(context.Background(), "")
			if err == nil || !apiclient.IsNetwork(err) {
				return
			}
		}
	}()
}

func codeOr(c, d string) string {
	if c == "UNAUTHENTICATED" || c == "INVALID_REFRESH_TOKEN" {
		return d
	}
	return c
}

// outcomeForAuthError maps a refresh failure at startup.
func (m *Manager) outcomeForAuthError(err error) Outcome {
	uid := m.UserID()
	if errors.Is(err, ErrRefreshUnknown) {
		return Outcome{State: StateLoginRequired, UserID: uid, Reason: "refresh_outcome_unknown"}
	}
	if ae := apiclient.AsAPI(err); ae != nil {
		switch ae.Code {
		case "ACCOUNT_DISABLED":
			return Outcome{State: StateLoginRequired, UserID: uid, Reason: "account_disabled"}
		case "CLIENT_UPGRADE_REQUIRED":
			// Sync is blocked, local use continues offline-style.
			m.SetOnline(false)
			return m.offlineOutcome()
		case "SESSION_REVOKED", "REFRESH_REUSED", "UNAUTHENTICATED":
			if ae.Wipe {
				return Outcome{State: StateLoginRequired, UserID: uid, Reason: "wiped"}
			}
			return Outcome{State: StateLoginRequired, UserID: uid, Reason: "session_revoked"}
		}
		if ae.Status >= 500 {
			m.SetOnline(false)
			return m.offlineOutcome()
		}
	}
	return Outcome{State: StateLoginRequired, UserID: uid, Reason: "session_revoked"}
}

// endSession forgets the in-memory session and reports it. A wipe keeps
// the refresh token until Wipe confirms; otherwise the secrets go now.
func (m *Manager) endSession(e SessionEnd) {
	if !e.Wipe {
		m.endLocal(e.UserID, false)
	} else {
		m.mu.Lock()
		m.access, m.renewAfter, m.online = "", time.Time{}, false
		m.mu.Unlock()
	}
	if m.cfg.OnSessionEnd != nil {
		go m.cfg.OnSessionEnd(e)
	}
}

// endLocal deletes the session, grant and TOTP secrets and clears memory.
func (m *Manager) endLocal(userID string, all bool) {
	if userID != "" {
		if err := m.sec.deleteUser(userID, all); err != nil {
			m.cfg.Log.Error("secrets not deleted", "err", err)
		}
	}
	m.mu.Lock()
	if m.userID == userID {
		m.sess, m.access, m.renewAfter, m.rawGrant, m.grant, m.user, m.online = nil, "", time.Time{}, "", nil, nil, false
		m.userID, m.guard = "", nil
	}
	m.mu.Unlock()
	_ = m.cfg.Settings.Update(func(s *platform.GlobalSettings) {
		if s.LastUserID == userID {
			s.LastUserID = ""
		}
	})
}

// ExpireOffline signs out after the offline window closed (owner rule).
func (m *Manager) ExpireOffline() {
	uid := m.UserID()
	if uid == "" {
		return
	}
	m.endLocal(uid, false)
}

// ── offline TOTP (§3.8, owner: every launch when 2FA is on) ────────────

// TOTPStatus is the lockout state for the unlock screen.
type TOTPStatus struct {
	LockedUntil string `json:"locked_until,omitempty"`
	Failed      int    `json:"failed"`
}

// TOTPStatus reports the persisted lockout.
func (m *Manager) TOTPStatus() TOTPStatus {
	m.tgl.Lock()
	defer m.tgl.Unlock()
	st := TOTPStatus{Failed: m.tg.Failed}
	if m.tg.LockoutUntil.After(m.cfg.Clock.Now()) {
		st.LockedUntil = m.tg.LockoutUntil.UTC().Format(time.RFC3339)
	}
	return st
}

// UnlockTOTP verifies a code against the device-held secret.
func (m *Manager) UnlockTOTP(code string) error {
	m.mu.Lock()
	uid, guard := m.userID, m.guard
	m.mu.Unlock()
	if uid == "" || guard == nil {
		return ErrLoginRequired
	}
	var sec TOTPSecret
	ok, err := m.sec.getJSON(userKey(uid, "totp"), &sec)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoTOTPSecret
	}
	now := m.cfg.Clock.Now()
	m.tgl.Lock()
	if m.tg.LockoutUntil.After(now) {
		m.tgl.Unlock()
		return ErrTOTPLocked
	}
	last := m.tg.LastTOTPStep
	m.tgl.Unlock()
	step, match, err := MatchTOTP(sec, code, guard.TOTPTime(), last)
	if err != nil {
		return err
	}
	m.tgl.Lock()
	if !match {
		m.tg.Failed++
		if m.tg.Failed >= 5 {
			m.tg.Failed = 0
			m.tg.LockoutLevel++
			d := 30 * time.Second << (m.tg.LockoutLevel - 1)
			if d > 15*time.Minute || d <= 0 {
				d = 15 * time.Minute
			}
			m.tg.LockoutUntil = now.Add(d)
		}
		m.tgl.Unlock()
		_ = m.saveTimeGuard(uid)
		return ErrTOTPWrong
	}
	m.tg.LastTOTPStep, m.tg.Failed, m.tg.LockoutLevel, m.tg.LockoutUntil = step, 0, 0, time.Time{}
	m.tgl.Unlock()
	// Persist the used step before unlocking (replay guard).
	return m.saveTimeGuard(uid)
}

// ProvisionTOTP fetches the sealed secret with a fresh code (online) and
// stores it; the server verified the code, so this also unlocks.
func (m *Manager) ProvisionTOTP(ctx context.Context, code string) error {
	m.mu.Lock()
	uid, dev := m.userID, m.dev
	m.mu.Unlock()
	if uid == "" {
		return ErrLoginRequired
	}
	if dev.DeviceUUID == "" {
		d, err := m.sec.deviceIdentity()
		if err != nil {
			return err
		}
		dev = d
	}
	res, err := m.cfg.API.OfflineSecret(ctx, strings.TrimSpace(code))
	if err != nil {
		return err
	}
	sealed, err := base64.StdEncoding.DecodeString(res.SealedSecret)
	if err != nil {
		return fmt.Errorf("auth: sealed secret encoding")
	}
	pub, priv, err := dev.keys()
	if err != nil {
		return err
	}
	plain, ok := box.OpenAnonymous(nil, sealed, pub, priv)
	if !ok {
		return fmt.Errorf("auth: sealed secret did not open")
	}
	sec := TOTPSecret{Secret: string(plain), Version: res.SecretVersion, Algorithm: res.Algorithm, Digits: res.Digits, Period: res.Period}
	if err := m.sec.putJSON(userKey(uid, "totp"), sec); err != nil {
		return err
	}
	if step, ok, _ := MatchTOTP(sec, code, m.cfg.Clock.Now(), -1); ok {
		m.tgl.Lock()
		if step > m.tg.LastTOTPStep {
			m.tg.LastTOTPStep = step
		}
		m.tgl.Unlock()
		_ = m.saveTimeGuard(uid)
	}
	return nil
}

// ── account operations (§3.9) ──────────────────────────────────────────

// ChangePassword changes the password and stores the fresh tokens.
func (m *Manager) ChangePassword(ctx context.Context, current, next, confirmation string) (Outcome, error) {
	t, err := m.cfg.API.ChangePassword(ctx, current, next, confirmation)
	if err != nil {
		return Outcome{}, err
	}
	m.mu.Lock()
	uid := m.userID
	if m.sess == nil {
		m.mu.Unlock()
		return Outcome{}, ErrLoginRequired
	}
	m.sess.RefreshToken, m.sess.RefreshExpiresAt, m.sess.Pending = t.RefreshToken, t.RefreshExpiresAt, nil
	sess := *m.sess
	m.access = t.AccessToken
	m.renewAfter = renewAt(m.cfg.Clock.Now(), time.Time{}, t.AccessExpiresAt, m.cfg.RefreshBefore)
	if m.user != nil {
		m.user.MustChangePassword = false
	}
	m.mu.Unlock()
	if err := m.sec.putJSON(userKey(uid, "session"), &sess); err != nil {
		return Outcome{}, err
	}
	if u, err := m.cfg.API.Me(ctx); err == nil {
		m.mu.Lock()
		m.user = &u
		m.mu.Unlock()
	}
	return m.afterOnlineAuth(ctx), nil
}

// Logout ends the session here (server first when online). Data is kept.
func (m *Manager) Logout(ctx context.Context) {
	uid := m.UserID()
	if m.HasSession() {
		lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if err := m.cfg.API.Logout(lctx); err != nil {
			m.cfg.Log.Info("server logout not confirmed", "err", err.Error())
		}
		cancel()
	}
	m.endLocal(uid, false)
}

// LogoutAll revokes every session of the user, then signs out here.
func (m *Manager) LogoutAll(ctx context.Context, password string) error {
	if err := m.cfg.API.LogoutAll(ctx, password); err != nil {
		return err
	}
	m.endLocal(m.UserID(), false)
	return nil
}

// Wipe finishes a wipe order (§3.8 steps 3–4): deleteData has already run
// (step 2); confirm to the server best-effort, then delete every secret.
func (m *Manager) Wipe(ctx context.Context, userID string) {
	var sess SessionEntry
	if ok, _ := m.sec.getJSON(userKey(userID, "session"), &sess); ok && sess.RefreshToken != "" {
		dev, err := m.sec.deviceIdentity()
		if err == nil {
			wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := m.cfg.API.WipeConfirm(wctx, sess.RefreshToken, dev.DeviceUUID); err != nil {
				m.cfg.Log.Warn("wipe not confirmed to the server", "err", err.Error())
			}
			cancel()
		}
	}
	m.endLocal(userID, true)
}
