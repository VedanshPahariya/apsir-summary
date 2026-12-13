package auth

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/clock"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
)

// Contract test against a real backend (D5.T2.S2). It runs only when
// UPCA_CONTRACT_BASE_URL, UPCA_CONTRACT_USER and UPCA_CONTRACT_PASSWORD are
// set. It signs in from a fixed test device (so repeated runs reuse one
// device row), checks the real grant and session, and signs out. It never
// changes a password or any data.
func TestContract_LoginRefreshLogout(t *testing.T) {
	base, user, pass := os.Getenv("UPCA_CONTRACT_BASE_URL"), os.Getenv("UPCA_CONTRACT_USER"), os.Getenv("UPCA_CONTRACT_PASSWORD")
	if base == "" || user == "" || pass == "" {
		t.Skip("UPCA_CONTRACT_* not set")
	}
	ctx := context.Background()
	sec := secretstore.NewMemory()
	dev, _ := json.Marshal(DeviceIdentity{DeviceUUID: "0193c0de-0000-7000-8000-00000000c0de",
		PrivateKey: "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=", PublicKey: "j0D4rSoCTtcZuvT3/AH1rS9+fDaqv1N1rmUJeQGpuG0="})
	_ = sec.Put(keyDevice, dev)
	set, err := platform.LoadSettings(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m *Manager
	api := apiclient.New(apiclient.Config{BaseURL: func() string { return base }, AppVersion: "0.1.0-contract", SyncSchema: 1,
		OnResponse: func(meta apiclient.Meta) {
			if m != nil {
				m.Observe(meta)
			}
		}})
	m = New(Config{API: api, Secrets: sec, Settings: set, Clock: clock.Real{}, AppVersion: "0.1.0-contract"})

	if _, _, err := api.Health(ctx); err != nil {
		t.Fatalf("health: %v", err)
	}
	keys, err := api.Keys(ctx)
	if err != nil || len(keys) == 0 {
		t.Fatalf("keys: %v %v", keys, err)
	}
	for _, k := range keys {
		if pub, ok := EmbeddedKeys[k.Kid]; ok && pub != k.PublicKey {
			t.Fatalf("embedded key %s differs from the server's", k.Kid)
		}
	}
	res, err := m.Login(ctx, user, pass)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	t.Logf("login result %s, state %s", res.Result, res.Outcome.State)
	if res.Result != "ok" {
		t.Skipf("account needs %s; stopping before any change", res.Result)
	}
	gi := m.GrantInfo()
	until, err := time.Parse(time.RFC3339, gi.OfflineUntil)
	if err != nil || until.Before(time.Now().Add(29*24*time.Hour)) {
		t.Fatalf("grant window %q %v", gi.OfflineUntil, err)
	}
	if m.ServerDeviceID() == "" {
		t.Fatal("no server device id")
	}
	// A forced refresh rotates the token and keeps a valid grant.
	m.mu.Lock()
	m.access = ""
	m.mu.Unlock()
	if _, err := m.AccessToken(ctx); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if res.Outcome.State != StatePasswordChangeRequired {
		if _, err := api.Me(ctx); err != nil {
			t.Fatalf("me: %v", err)
		}
	}
	m.Logout(ctx)
	if m.HasSession() {
		t.Fatal("session kept after logout")
	}
}
