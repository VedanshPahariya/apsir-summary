package bindings

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/upca/cricketsummary/internal/app"
	"github.com/upca/cricketsummary/internal/core"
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
