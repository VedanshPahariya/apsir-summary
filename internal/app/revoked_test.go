package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
	"github.com/upca/cricketsummary/internal/testkit/fakebe"
)

// The server ends a session (the same device signed in again, an
// administrator signed it out) and answers every request with 401
// SESSION_REVOKED. The app must ask for a new sign-in and keep the data, not
// stay "signed in" and show HTTP 401 at every sync.
func TestRevokedSessionAsksForSignIn(t *testing.T) {
	ctx := context.Background()
	be := fakebe.New(&fakebe.User{ID: "0193a000-0000-7000-8000-000000000001", Username: "boss", Password: "secret123", Roles: []string{"super_admin"}})
	defer be.Close()
	p := platform.Paths{Root: t.TempDir()}
	st, err := platform.LoadSettings(p.Settings())
	if err != nil {
		t.Fatal(err)
	}
	k := NewKernel(p, st, secretstore.NewMemory(), slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	defer k.Shutdown()
	if err := k.SetBaseURL(be.BaseURL()); err != nil {
		t.Fatal(err)
	}
	k.Start(ctx)
	if res, err := k.Login(ctx, "boss", "secret123"); err != nil || res.Result != "ok" {
		t.Fatalf("%+v %v", res, err)
	}
	u, err := k.User()
	if err != nil {
		t.Fatal(err)
	}
	db := u.DB.Path()
	be.RevokeAll(false)
	_ = k.SyncNow(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for k.AuthState().State != StateLoginRequired {
		if time.Now().After(deadline) {
			t.Fatalf("still %s after the server ended the session", k.AuthState().State)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(db); err != nil || k.AuthState().Reason != "session_revoked" {
		t.Fatalf("reason %q, data: %v", k.AuthState().Reason, err)
	}
	if res, err := k.Login(ctx, "boss", "secret123"); err != nil || res.Result != "ok" {
		t.Fatalf("signing in again: %+v %v", res, err)
	}
}
