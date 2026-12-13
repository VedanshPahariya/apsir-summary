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
	api := apiclient.New(apiclient.Config{BaseURL: r.be.BaseURL, AppVersion: "test", SyncSchema: 1, RetryTries: 1,
		Sleep: func(context.Context, time.Duration) error { return nil }})
	m := New(Config{API: api, Secrets: r.sec, Settings: r.set, Clock: r.clk, AppVersion: "test", HealthTimeout: time.Second,
		OnSessionEnd: func(e SessionEnd) { r.endCh <- e }})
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
	// After 100 s a pending refresh is abandoned: login required, no retry.
	m2 := r.manager()
	r.be.DropRefreshResponse = true
	_, _ = m2.Startup(ctx)
	r.clk.Advance(101 * time.Second)
	if _, err := m2.AccessToken(ctx); !errors.Is(err, ErrRefreshUnknown) {
		t.Fatalf("stale pending refresh retried: %v", err)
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
