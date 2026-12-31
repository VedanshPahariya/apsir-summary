package apiclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type tokenBox struct {
	tok      string
	rejected []string
	next     func(rejected string) string
}

func (b *tokenBox) AccessToken(context.Context) (string, error) { return b.tok, nil }
func (b *tokenBox) ServerDeviceID() string                      { return "d" }
func (b *tokenBox) RefreshAfter401(_ context.Context, rejected string) error {
	b.rejected = append(b.rejected, rejected)
	if rejected == b.tok { // as auth.Manager: refresh only the token still in use
		b.tok = b.next(rejected)
	}
	return nil
}

func with401(t *testing.T, b *tokenBox, accept func(tok string) bool) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if accept(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) {
			_, _ = io.WriteString(w, `{"success":true,"data":{}}`)
			return
		}
		w.WriteHeader(401)
		_, _ = io.WriteString(w, `{"success":false,"error":{"code":"UNAUTHENTICATED","message":"Unauthenticated."}}`)
	}))
	t.Cleanup(srv.Close)
	c := New(Config{BaseURL: func() string { return srv.URL }, RetryTries: 1})
	c.SetCredentials(b)
	return c
}

// Another request renewed the token while this one was on its way: the new
// token is good and must not be thrown away by reporting it as rejected.
func Test401ReportsTheTokenThatWasSent(t *testing.T) {
	b := &tokenBox{tok: "old", next: func(string) string { return "newer" }}
	c := with401(t, b, func(tok string) bool {
		if tok == "old" {
			b.tok = "new" // renewed by the other request meanwhile
		}
		return tok == "new"
	})
	if _, err := c.Do(context.Background(), Request{Method: "GET", Path: "/x", Auth: true}, nil); err != nil {
		t.Fatalf("a good token was thrown away: %v (rejected %v)", err, b.rejected)
	}
	if len(b.rejected) != 1 || b.rejected[0] != "old" {
		t.Fatalf("rejected %v, want the token that was sent", b.rejected)
	}
}

// A token the server has only just issued is refused too: signing in again
// cannot help, so the message says where to look.
func Test401AfterRenewalExplainsItself(t *testing.T) {
	b := &tokenBox{tok: "a", next: func(string) string { return "b" }}
	c := with401(t, b, func(string) bool { return false })
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/x", Auth: true}, nil)
	ae := AsAPI(err)
	if ae == nil || ae.Status != 401 || ae.Code != "UNAUTHENTICATED" || !strings.Contains(ae.Message, "Authorization header") {
		t.Fatalf("%v", err)
	}
	if len(b.rejected) != 1 {
		t.Fatalf("renewed %d times", len(b.rejected))
	}
}
