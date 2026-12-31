package bindings

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/upca/cricketsummary/internal/app"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
	"github.com/upca/cricketsummary/internal/testkit/fakebe"
)

func signIn(t *testing.T, k *app.Kernel, role string) {
	t.Helper()
	id := "0193b5e8-7c1a-7f00-8000-0000000000aa"
	if err := k.OpenUser(context.Background(), id, core.Session{UserID: id, Roles: []string{role}}); err != nil {
		t.Fatal(err)
	}
}

// Only the Super Admin sees the notice: nobody signed in, or an ordinary
// user, gets nothing and the server is not asked.
func TestServerInfoIsForTheSuperAdmin(t *testing.T) {
	for _, tc := range []struct {
		role string
		show bool
	}{{"", false}, {"user", false}, {"super_admin", true}} {
		k, asked := kernel(t), false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked = asked || r.URL.Path == "/api/v1/server/info"
			_, _ = io.WriteString(w, `{"success":true,"data":{"paid":false,"show_popup":true,"html":"<p>x</p>"}}`)
		}))
		defer srv.Close()
		if err := (&AuthService{base{k: k}}).SetServerURL(context.Background(), srv.URL+"/api/v1"); err != nil {
			t.Fatal(err)
		}
		if tc.role != "" {
			signIn(t, k, tc.role)
		}
		got, err := (&AppService{base{k: k}}).ServerInfo(context.Background())
		if err != nil || got.ShowPopup != tc.show || asked != tc.show {
			t.Errorf("role %q: %+v, asked %v, %v", tc.role, got, asked, err)
		}
	}
}

// The renewal notice shows only when the server asks for it; anything else
// (paid, offline, an older server, a broken answer) shows nothing, no error.
func TestServerInfo(t *testing.T) {
	const unpaid = `{"success":true,"data":{"renewal_month":"2026-12-01","paid":false,"show_popup":true,"html":"<p>I'm coming from the server</p>"}}`
	for name, tc := range map[string]struct {
		status int
		body   string
		show   bool
	}{
		"unpaid":       {200, unpaid, true},
		"paid":         {200, `{"success":true,"data":{"renewal_month":"2026-12-01","paid":true,"show_popup":false,"html":null}}`, false},
		"no html":      {200, `{"success":true,"data":{"paid":false,"show_popup":true,"html":null}}`, false},
		"too large":    {200, strings.Replace(unpaid, "I'm", strings.Repeat("x", maxNoticeHTML), 1), false},
		"old server":   {404, `{"success":false,"error":{"code":"NOT_FOUND","message":"x"}}`, false},
		"not deployed": {200, "<html>parked</html>", false},
		"server error": {500, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			k := kernel(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/server/info" && r.Header.Get("Authorization") != "" {
					t.Errorf("called %s with authorization %q", r.URL.Path, r.Header.Get("Authorization"))
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			if err := (&AuthService{base{k: k}}).SetServerURL(context.Background(), srv.URL+"/api/v1"); err != nil {
				t.Fatal(err)
			}
			signIn(t, k, "super_admin")
			for _, up := range []bool{true, false} {
				if !up {
					srv.Close() // offline
				}
				got, err := (&AppService{base{k: k}}).ServerInfo(context.Background())
				if err != nil || got.ShowPopup != (tc.show && up) || (got.HTML != "") != got.ShowPopup {
					t.Fatalf("up=%v: %+v, %v", up, got, err)
				}
			}
		})
	}
}

// The live server is the default; plain HTTP is only for it and this computer.
func TestServerAddress(t *testing.T) {
	k := kernel(t)
	s := &AuthService{base{k: k}}
	if got := k.BaseURL(); got != "http://apsir.cricweb.in/api/v1" {
		t.Fatalf("default server %q", got)
	}
	if strings.Contains(app.Version, "dev") {
		t.Fatalf("version %q", app.Version)
	}
	for raw, ok := range map[string]bool{"http://localhost:8000/api/v1": true, "http://127.0.0.1:8000/api/v1": true, "https://x.in/api/v1": true,
		"http://apsir.cricweb.in/api/v1": true, "https://apsir.cricweb.in/api/v1": true, "http://apsir.cricweb.in.evil.in/api/v1": false, "http://cricweb.in/api/v1": false,
		"http://192.168.1.5/api/v1": false, "http://localhost.evil.in/api/v1": false, "": true} {
		if err := s.SetServerURL(context.Background(), raw); (err == nil) != ok {
			t.Errorf("%q: %v", raw, err)
		}
	}
	if err := s.SetServerURL(context.Background(), ""); err != nil || k.BaseURL() != app.APIBaseURL {
		t.Fatalf("clearing the address: %v, %s", err, k.BaseURL())
	}
}

// A computer that saved localhost under an earlier build moves to the new
// default server by itself; a choice made under this build is kept.
func TestOldSavedServerDoesNotHideTheDefault(t *testing.T) {
	const local = "http://localhost:8000/api/v1"
	start := func(p platform.Paths) *app.Kernel {
		st, err := platform.LoadSettings(p.Settings())
		if err != nil {
			t.Fatal(err)
		}
		k := app.NewKernel(p, st, secretstore.NewMemory(), slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
		t.Cleanup(k.Shutdown)
		return k
	}
	p := platform.Paths{Root: t.TempDir()}
	// settings.json exactly as earlier builds wrote it.
	if err := platform.WriteFileAtomic(p.Settings(), []byte(`{"schema_version":1,"api_base_url":"`+local+`","theme":"dark"}`)); err != nil {
		t.Fatal(err)
	}
	k := start(p)
	if k.BaseURL() != app.APIBaseURL {
		t.Fatalf("still on the old address: %s", k.BaseURL())
	}
	set := func(k *app.Kernel, raw string) {
		if err := (&AuthService{base{k: k}}).SetServerURL(context.Background(), raw); err != nil {
			t.Fatal(err)
		}
	}
	set(k, local)
	if k = start(p); k.BaseURL() != local {
		t.Fatalf("a deliberate choice was lost: %s", k.BaseURL())
	}
	// A later build with another default (for example https) wins again.
	old := app.APIBaseURL
	defer func() { app.APIBaseURL = old }()
	app.APIBaseURL = "https://apsir.cricweb.in/api/v1"
	if k.BaseURL() != app.APIBaseURL {
		t.Fatalf("new default ignored: %s", k.BaseURL())
	}
	// Saving the default itself is not a choice.
	set(k, app.APIBaseURL)
	if g := k.Settings.Get(); g.APIBaseURL != "" || g.Theme != "dark" {
		t.Fatalf("default pinned or settings lost: %+v", g)
	}
}

// The whole path on a computer left on localhost by an earlier build: it
// reaches the built-in server without anyone changing the address, signs in,
// and only the Super Admin gets the renewal notice.
func TestOldComputerSignsInToTheDefaultServer(t *testing.T) {
	be := fakebe.New(&fakebe.User{ID: "0193a000-0000-7000-8000-000000000001", Username: "boss", Password: "secret123", Roles: []string{"super_admin"}},
		&fakebe.User{ID: "0193a000-0000-7000-8000-000000000002", Username: "ram", Password: "secret123", Roles: []string{"user"}})
	defer be.Close()
	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/server/info" {
			_, _ = io.WriteString(w, `{"success":true,"data":{"paid":false,"show_popup":true,"html":"<p>renew</p>"}}`)
			return
		}
		be.Config.Handler.ServeHTTP(w, r)
	}))
	defer live.Close()
	old := app.APIBaseURL
	defer func() { app.APIBaseURL = old }()
	app.APIBaseURL = live.URL + "/api/v1"
	for name, show := range map[string]bool{"boss": true, "ram": false} {
		p := platform.Paths{Root: t.TempDir()}
		if err := platform.WriteFileAtomic(p.Settings(), []byte(`{"schema_version":1,"api_base_url":"http://localhost:1/api/v1"}`)); err != nil {
			t.Fatal(err)
		}
		st, err := platform.LoadSettings(p.Settings())
		if err != nil {
			t.Fatal(err)
		}
		k := app.NewKernel(p, st, secretstore.NewMemory(), slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
		k.Start(context.Background())
		auth := &AuthService{base{k: k}}
		if s, _ := auth.ServerStatus(context.Background()); s.State != "online" || s.ServerURL != app.APIBaseURL {
			t.Fatalf("sign-in screen shows %+v", s)
		}
		if res, err := auth.Login(context.Background(), name, "secret123"); err != nil || res.Result != "ok" {
			t.Fatalf("%s login: %+v %v", name, res, err)
		}
		if got, _ := (&AppService{base{k: k}}).ServerInfo(context.Background()); got.ShowPopup != show {
			t.Errorf("%s: notice shown = %v", name, got.ShowPopup)
		}
		k.Shutdown()
	}
}
