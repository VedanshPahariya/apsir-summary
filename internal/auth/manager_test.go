package auth

import (
	"context"
	"encoding/base32"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/clock"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
	"github.com/upca/cricketsummary/internal/testkit/fakebe"
)

type rig struct {
	be    *fakebe.Server
	clk   *clock.Fake
	sec   *secretstore.Memory
	set   *platform.SettingsStore
	ends  []SessionEnd
	endMu sync.Mutex
	endCh chan SessionEnd
	// baseURL overrides the server address when set (an unreachable server).
	baseURL func() string
	// replaySleep drives background refresh replays; nil turns them off so
	// tests stay deterministic.
	replaySleep func(context.Context, time.Duration) error
}

func newRig(t *testing.T, users ...*fakebe.User) *rig {
	t.Helper()
	r := &rig{clk: clock.NewFake(time.Now().UTC().Truncate(time.Second)), sec: secretstore.NewMemory(), endCh: make(chan SessionEnd, 4)}
	r.be = fakebe.New(users...)
	r.be.Now = r.clk.Now
	t.Cleanup(r.be.Close)
	var err error
	if r.set, err = platform.LoadSettings(filepath.Join(t.TempDir(), "settings.json")); err != nil {
		t.Fatal(err)
	}
	// The fake's key is trusted like a fetched key.
	EmbeddedKeys[fakebe.Kid] = r.be.PublicKeyB64()
	t.Cleanup(func() { delete(EmbeddedKeys, fakebe.Kid) })
	return r
}

func (r *rig) manager() *Manager {
	base := r.be.BaseURL
	if r.baseURL != nil {
		base = r.baseURL
	}
	api := apiclient.New(apiclient.Config{BaseURL: base, AppVersion: "test", SyncSchema: 1, RetryTries: 1,
		Sleep: func(context.Context, time.Duration) error { return nil }})
	sleep := r.replaySleep
	if sleep == nil {
		sleep = func(context.Context, time.Duration) error { return errors.New("replays off in this test") }
	}
	m := New(Config{API: api, Secrets: r.sec, Settings: r.set, Clock: r.clk, AppVersion: "test", HealthTimeout: time.Second,
		OnSessionEnd: func(e SessionEnd) { r.endCh <- e }, Sleep: sleep})
	return m
}

var plain = &fakebe.User{ID: "0193a000-0000-7000-8000-000000000001", Username: "scorer", Password: "secret123", Roles: []string{"user"}}

// D6.T1.S2 + owner rule: login, online start, offline start, 30-day logout.
func TestD6T1S2_LoginStartupOfflineExpiry(t *testing.T) {
	r := newRig(t, plain)
	ctx := context.Background()
	m := r.manager()
	res, err := m.Login(ctx, " scorer ", "secret123")
	if err != nil || res.Result != "ok" || res.Outcome.State != StateReady {
		t.Fatalf("login: %+v %v", res, err)
	}
	if r.set.Get().LastUserID != plain.ID {
		t.Fatal("last_user_id not set")
	}
	// Online restart refreshes.
	m2 := r.manager()
	out, err := m2.Startup(ctx)
	if err != nil || out.State != StateReady || !out.Online {
		t.Fatalf("online start: %+v %v", out, err)
	}
	// Offline restart opens on the grant.
	r.be.Down = true
	m3 := r.manager()
	out, _ = m3.Startup(ctx)
	if out.State != StateReadyOffline {
		t.Fatalf("offline start: %+v", out)
	}
	// 30 days without refresh: signed out, secrets gone.
	r.clk.Advance(31 * 24 * time.Hour)
	m4 := r.manager()
	out, _ = m4.Startup(ctx)
	if out.State != StateLoginRequired || out.Reason != "offline_expired" {
		t.Fatalf("expired start: %+v", out)
	}
	if _, err := r.sec.Get(userKey(plain.ID, "session")); !errors.Is(err, secretstore.ErrNotFound) {
		t.Fatal("session secret kept after offline expiry")
	}
	if r.set.Get().LastUserID != "" {
		t.Fatal("last user kept after offline expiry")
	}
}

// Clock rollback while offline asks to connect, data kept.
func TestD6T3S2_ClockRollback(t *testing.T) {
	r := newRig(t, plain)
	ctx := context.Background()
	if _, err := r.manager().Login(ctx, "scorer", "secret123"); err != nil {
		t.Fatal(err)
	}
	r.be.Down = true
	r.clk.Advance(-time.Hour)
	out, _ := r.manager().Startup(ctx)
	if out.State != StateConnectToContinue || out.Reason != "clock_rollback" {
		t.Fatalf("rollback: %+v", out)
	}
}

// D6.T1.S3 + D6.T3.S2: 2FA login, provisioning, TOTP on every launch,
// lockout after 5 wrong codes, replay refused.
func TestD6T3S2_TwoFactorEveryLaunch(t *testing.T) {
	key := []byte("12345678901234567890")
	u := &fakebe.User{ID: "0193a000-0000-7000-8000-000000000002", Username: "admin2", Password: "secret123", Roles: []string{"super_admin"},
		TOTPSecret: base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(key)}
	r := newRig(t, u)
	ctx := context.Background()
	m := r.manager()
	res, err := m.Login(ctx, "admin2", "secret123")
	if err != nil || res.Result != "two_factor_required" {
		t.Fatalf("login: %+v %v", res, err)
	}
	out, err := m.SubmitTwoFactor(ctx, fakebe.Code(key, r.clk.Now().Unix()), "")
	if err != nil || out.State != StateTOTPSetupRequired {
		t.Fatalf("challenge: %+v %v", out, err)
	}
	r.clk.Advance(30 * time.Second)
	if err := m.ProvisionTOTP(ctx, fakebe.Code(key, r.clk.Now().Unix())); err != nil {
		t.Fatalf("provision: %v", err)
	}
	// Next launch, online: TOTP still required (owner rule).
	r.clk.Advance(time.Minute)
	m2 := r.manager()
	out, _ = m2.Startup(ctx)
	if out.State != StateTOTPRequired || !out.Online {
		t.Fatalf("online 2FA start: %+v", out)
	}
	// Offline launch: TOTP required; 5 wrong codes lock.
	r.be.Down = true
	m3 := r.manager()
	out, _ = m3.Startup(ctx)
	if out.State != StateTOTPRequired {
		t.Fatalf("offline 2FA start: %+v", out)
	}
	for i := 0; i < 5; i++ {
		if err := m3.UnlockTOTP("000000"); !errors.Is(err, ErrTOTPWrong) {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}
	good := fakebe.Code(key, r.clk.Now().Unix())
	if err := m3.UnlockTOTP(good); !errors.Is(err, ErrTOTPLocked) {
		t.Fatalf("lockout not applied: %v", err)
	}
	// Lockout persists across a restart.
	if st := r.manager(); st != nil {
		_, _ = st.Startup(ctx)
		if st.TOTPStatus().LockedUntil == "" {
			t.Fatal("lockout lost on restart")
		}
	}
	r.clk.Advance(31 * time.Second)
	good = fakebe.Code(key, r.clk.Now().Unix())
	if err := m3.UnlockTOTP(good); err != nil {
		t.Fatalf("good code refused after lockout: %v", err)
	}
	if err := m3.UnlockTOTP(good); !errors.Is(err, ErrTOTPWrong) {
		t.Fatalf("replayed code accepted: %v", err)
	}
}

// D6.T2.S2: a lost refresh response is retried with the same request id.
func TestD6T2S2_InterruptedRefresh(t *testing.T) {
	r := newRig(t, plain)
	ctx := context.Background()
	if _, err := r.manager().Login(ctx, "scorer", "secret123"); err != nil {
		t.Fatal(err)
	}
	m := r.manager()
	r.be.DropRefreshResponse = true
	if _, err := m.Startup(ctx); err != nil {
		t.Fatal(err)
	}
	// The dropped response left a pending marker; the next refresh replays.
	if !m.HasSession() {
		t.Fatal("session lost after a dropped response")
	}
	if _, err := m.AccessToken(ctx); err != nil {
		t.Fatalf("replay refresh failed: %v", err)
	}
	if r.be.Calls["POST /auth/refresh"] != 2 {
		t.Fatalf("refresh calls = %d", r.be.Calls["POST /auth/refresh"])
	}
	// After the replay window the app asks again with a new request id and
	// the server decides. Here the server had rotated the token, so it reports
	// the reuse and the session ends (the server's decision, not a guess).
	m2 := r.manager()
	r.be.DropRefreshResponse = true
	_, _ = m2.Startup(ctx)
	r.clk.Advance(101 * time.Second)
	_, err := m2.AccessToken(ctx)
	if !apiclient.HasCode(err, "REFRESH_REUSED") {
		t.Fatalf("stale pending refresh: %v", err)
	}
	select {
	case e := <-r.endCh:
		if e.Code != "REFRESH_REUSED" {
			t.Fatalf("session end: %+v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no session end reported")
	}
}

// A refresh that never reached the server (connection refused) must not
// cost the session: the marker is cleared and a later refresh succeeds,
// however long after.
func TestRefreshNotSentKeepsSession(t *testing.T) {
	r := newRig(t, plain)
	ctx := context.Background()
	m := r.manager()
	if _, err := m.Login(ctx, "scorer", "secret123"); err != nil {
		t.Fatal(err)
	}
	down := true
	r.baseURL = func() string {
		if down {
			return "http://127.0.0.1:1/api/v1"
		}
		return r.be.BaseURL()
	}
	m2 := r.manager()
	if out, err := m2.Startup(ctx); err != nil || out.State != StateReadyOffline {
		t.Fatalf("offline start: %+v %v", out, err)
	}
	if _, err := m2.AccessToken(ctx); !apiclient.IsNetwork(err) {
		t.Fatalf("refresh with the server down: %v", err)
	}
	m2.mu.Lock()
	pending := m2.sess != nil && m2.sess.Pending != nil
	m2.mu.Unlock()
	if pending || !m2.HasSession() {
		t.Fatalf("pending=%v session=%v after a request that was never sent", pending, m2.HasSession())
	}
	r.clk.Advance(10 * time.Minute)
	down = false
	if _, err := m2.AccessToken(ctx); err != nil {
		t.Fatalf("refresh once the server is back: %v", err)
	}
	select {
	case e := <-r.endCh:
		t.Fatalf("session ended: %+v", e)
	default:
	}
}

// A refresh whose answer was lost is replayed in the background with the
// same request id, so the rotated token is recovered and nobody is signed out.
func TestRefreshReplaysLostAnswer(t *testing.T) {
	r := newRig(t, plain)
	ctx := context.Background()
	if _, err := r.manager().Login(ctx, "scorer", "secret123"); err != nil {
		t.Fatal(err)
	}
	r.replaySleep = func(context.Context, time.Duration) error { return nil }
	m := r.manager()
	r.be.DropRefreshResponse = true
	if _, err := m.Startup(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		m.mu.Lock()
		done := m.sess != nil && m.sess.Pending == nil && m.access != ""
		m.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lost refresh answer was not replayed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	calls := r.be.Calls["POST /auth/refresh"]
	if _, err := m.AccessToken(ctx); err != nil {
		t.Fatalf("token after replay: %v", err)
	}
	if r.be.Calls["POST /auth/refresh"] != calls {
		t.Fatal("a fresh token caused another refresh")
	}
	select {
	case e := <-r.endCh:
		t.Fatalf("session ended: %+v", e)
	default:
	}
}

// A caller that gives up does not abandon the refresh half-way.
func TestRefreshIgnoresCallerCancel(t *testing.T) {
	r := newRig(t, plain)
	ctx := context.Background()
	m := r.manager()
	if _, err := m.Login(ctx, "scorer", "secret123"); err != nil {
		t.Fatal(err)
	}
	r.clk.Advance(61 * time.Minute)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := m.AccessToken(cancelled); err != nil {
		t.Fatalf("refresh with a cancelled caller: %v", err)
	}
	m.mu.Lock()
	pending := m.sess.Pending
	m.mu.Unlock()
	if pending != nil {
		t.Fatal("pending marker left behind")
	}
}

// D6.T2.S3: SESSION_REVOKED with wipe reports a wipe.
func TestD6T2S3_RevokedWithWipe(t *testing.T) {
	r := newRig(t, plain)
	ctx := context.Background()
	if _, err := r.manager().Login(ctx, "scorer", "secret123"); err != nil {
		t.Fatal(err)
	}
	r.be.RevokeAll(true)
	out, _ := r.manager().Startup(ctx)
	if out.State != StateLoginRequired || out.Reason != "wiped" {
		t.Fatalf("revoked start: %+v", out)
	}
	select {
	case e := <-r.endCh:
		if !e.Wipe || e.UserID != plain.ID {
			t.Fatalf("session end: %+v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no session end reported")
	}
}

// The token's life is measured on the server's clock: a computer whose clock
// is hours ahead (or a short-lived token, or an unreadable expiry) must not
// renew the token before every single request.
func TestTokenLifeIgnoresAWrongComputerClock(t *testing.T) {
	r := newRig(t, plain)
	r.be.Now = func() time.Time { return r.clk.Now().Add(-3 * time.Hour) }
	ctx := context.Background()
	m := r.manager()
	if _, err := m.Login(ctx, "scorer", "secret123"); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if _, err := m.AccessToken(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := r.be.Calls["POST /auth/refresh"]; n != 0 {
		t.Fatalf("%d renewals for 10 requests with a fresh token", n)
	}
	r.clk.Advance(56 * time.Minute) // 5 minutes before the end of its hour
	if _, err := m.AccessToken(ctx); err != nil || r.be.Calls["POST /auth/refresh"] != 1 {
		t.Fatalf("renewals %d, %v", r.be.Calls["POST /auth/refresh"], err)
	}
}

func TestTokenLife(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		expires string
		server  time.Time
		renew   time.Duration
	}{
		"an hour":             {"2026-12-31T11:00:00Z", now, 55 * time.Minute},
		"server clock behind": {"2026-12-31T08:00:00Z", now.Add(-3 * time.Hour), 55 * time.Minute},
		"three minutes":       {"2026-12-31T10:03:00Z", now, 90 * time.Second},
		"unreadable":          {"soon", now, 10 * time.Minute},
		"already over":        {"2026-12-31T09:00:00Z", now, 10 * time.Minute},
	} {
		if got := renewAt(now, tc.server, tc.expires, 5*time.Minute).Sub(now); got != tc.renew {
			t.Errorf("%s: renew after %v, want %v", name, got, tc.renew)
		}
	}
}

// One sign-in lasts: 60 days of a request every 5 minutes, the app closed and
// opened again every day, and a week without internet, with one login.
func TestOneSignInLastsForMonths(t *testing.T) {
	r := newRig(t, plain)
	ctx := context.Background()
	m := r.manager()
	if _, err := m.Login(ctx, "scorer", "secret123"); err != nil {
		t.Fatal(err)
	}
	for day := range 60 {
		if day == 30 { // a week offline, opened every day
			r.be.Down = true
			for range 7 {
				r.clk.Advance(24 * time.Hour)
				m = r.manager()
				if out, err := m.Startup(ctx); err != nil || out.State != StateReadyOffline {
					t.Fatalf("offline: %+v %v", out, err)
				}
			}
			r.be.Down = false
		}
		m = r.manager() // the app is opened again
		if out, err := m.Startup(ctx); err != nil || out.State != StateReady {
			t.Fatalf("day %d: %+v %v", day, out, err)
		}
		for range 8 * 12 { // eight hours of syncing
			r.clk.Advance(5 * time.Minute)
			if _, err := m.AccessToken(ctx); err != nil {
				t.Fatalf("day %d: %v", day, err)
			}
			if _, err := m.cfg.API.Me(ctx); err != nil {
				t.Fatalf("day %d: %v", day, err)
			}
		}
		r.clk.Advance(16 * time.Hour)
	}
	if n := r.be.Calls["POST /auth/login"]; n != 1 {
		t.Fatalf("%d sign-ins", n)
	}
	t.Logf("1 sign-in, %d automatic renewals", r.be.Calls["POST /auth/refresh"])
}
