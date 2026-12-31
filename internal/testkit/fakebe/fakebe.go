// Package fakebe is an httptest stand-in for the Laravel backend with only
// what the desktop's unit tests need (desktop D5.T1.S2): login, 2FA
// challenge, refresh rotation with request-id replay and reuse detection,
// Ed25519 grants, offline secret sealing, and fault injection. Contract
// tests against the real backend run with UPCA_CONTRACT_BASE_URL.
package fakebe

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/nacl/box"
)

// Kid is the test signing key id.
const Kid = "test-kid"

// User is a fake account.
type User struct {
	ID         string
	Username   string
	Password   string
	Roles      []string
	TOTPSecret string // base32; "" = 2FA off
	MustChange bool
}

type session struct {
	userID, deviceID, deviceUUID, sessionID string
	refresh                                 string
	rotated                                 map[string]bool
	replay                                  map[string]map[string]any // request_id → response
	revoked, wipe                           bool
}

// Server is the fake.
type Server struct {
	*httptest.Server
	mu       sync.Mutex
	pub      ed25519.PublicKey
	priv     ed25519.PrivateKey
	users    map[string]*User
	sessions map[string]*session // by access token
	byRT     map[string]*session // by current refresh token
	devices  map[string]string   // device_uuid → public key
	Now      func() time.Time
	GrantTTL time.Duration
	// Down makes every request fail at the transport level.
	Down bool
	// DropRefreshResponse processes a refresh but closes the connection.
	DropRefreshResponse bool
	Calls               map[string]int
	challenges          map[string]string // token → user id
}

// New starts a fake with the given users.
func New(users ...*User) *Server {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	s := &Server{pub: pub, priv: priv, users: map[string]*User{}, sessions: map[string]*session{}, byRT: map[string]*session{},
		devices: map[string]string{}, Now: time.Now, GrantTTL: 30 * 24 * time.Hour, Calls: map[string]int{}, challenges: map[string]string{}}
	for _, u := range users {
		s.users[u.Username] = u
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

// BaseURL is the API base.
func (s *Server) BaseURL() string { return s.URL + "/api/v1" }

// PublicKeyB64 is the grant key.
func (s *Server) PublicKeyB64() string { return base64.StdEncoding.EncodeToString(s.pub) }

// RevokeAll revokes every session (optionally ordering a wipe).
func (s *Server) RevokeAll(wipe bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ss := range s.byRT {
		ss.revoked, ss.wipe = true, wipe
	}
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	down := s.Down
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	s.Calls[r.Method+" "+path]++
	s.mu.Unlock()
	if down {
		hj, ok := w.(http.Hijacker)
		if ok {
			c, _, _ := hj.Hijack()
			_ = c.Close()
			return
		}
	}
	w.Header().Set("Date", s.Now().UTC().Format(http.TimeFormat)) // one clock, as on a real server
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch path {
	case "/health":
		ok(w, map[string]any{"status": "ok", "time": s.Now().UTC().Format(time.RFC3339)})
	case "/auth/keys":
		ok(w, map[string]any{"keys": []map[string]any{{"kid": Kid, "public_key": s.PublicKeyB64(), "is_active": true}}})
	case "/auth/login":
		s.login(w, body)
	case "/auth/2fa/challenge":
		s.challenge(w, body)
	case "/auth/refresh":
		s.refresh(w, r, body)
	case "/auth/2fa/offline-secret":
		s.offlineSecret(w, r, body)
	case "/auth/logout":
		if ss := s.auth(w, r); ss != nil {
			s.mu.Lock()
			ss.revoked = true
			s.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		}
	case "/auth/me":
		if ss := s.auth(w, r); ss != nil {
			ok(w, map[string]any{"user": s.userPayload(s.userByID(ss.userID))})
		}
	case "/devices/wipe-confirm":
		w.WriteHeader(http.StatusNoContent)
	default:
		// Everything else needs a live session, as on the real server.
		if s.auth(w, r) != nil {
			fail(w, http.StatusNotFound, "NOT_FOUND", nil)
		}
	}
}

func ok(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data, "meta": map[string]any{"request_id": uuid.NewString()}})
}

func fail(w http.ResponseWriter, status int, code string, extra map[string]any) {
	e := map[string]any{"code": code, "message": code}
	for k, v := range extra {
		e[k] = v
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error": e, "meta": map[string]any{"request_id": uuid.NewString()}})
}

func (s *Server) userByID(id string) *User {
	for _, u := range s.users {
		if u.ID == id {
			return u
		}
	}
	return nil
}

func (s *Server) userPayload(u *User) map[string]any {
	return map[string]any{"id": u.ID, "name": u.Username, "username": u.Username, "roles": u.Roles,
		"two_factor_enabled": u.TOTPSecret != "", "must_change_password": u.MustChange}
}

func (s *Server) auth(w http.ResponseWriter, r *http.Request) *session {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	ss := s.sessions[tok]
	s.mu.Unlock()
	if ss == nil {
		fail(w, 401, "UNAUTHENTICATED", nil)
		return nil
	}
	if ss.revoked {
		fail(w, 401, "SESSION_REVOKED", map[string]any{"wipe": ss.wipe})
		return nil
	}
	return ss
}

func (s *Server) login(w http.ResponseWriter, body map[string]any) {
	u := s.users[str(body["identifier"])]
	if u == nil || u.Password != str(body["password"]) {
		fail(w, 401, "INVALID_CREDENTIALS", nil)
		return
	}
	dev, _ := body["device"].(map[string]any)
	s.mu.Lock()
	s.devices[str(dev["device_uuid"])] = str(dev["public_key"])
	s.mu.Unlock()
	if u.TOTPSecret != "" {
		tok := uuid.NewString()
		s.mu.Lock()
		s.challenges[tok] = u.ID + "|" + str(dev["device_uuid"])
		s.mu.Unlock()
		ok(w, map[string]any{"two_factor_required": true, "challenge_token": tok, "user": s.userPayload(u)})
		return
	}
	ok(w, s.newSession(u, str(dev["device_uuid"])))
}

func (s *Server) challenge(w http.ResponseWriter, body map[string]any) {
	s.mu.Lock()
	v := s.challenges[str(body["challenge_token"])]
	delete(s.challenges, str(body["challenge_token"]))
	s.mu.Unlock()
	if v == "" {
		fail(w, 410, "CHALLENGE_EXPIRED", nil)
		return
	}
	id, devUUID, _ := strings.Cut(v, "|")
	u := s.userByID(id)
	if !s.codeOK(u, str(body["code"])) {
		fail(w, 422, "INVALID_2FA_CODE", nil)
		return
	}
	ok(w, s.newSession(u, devUUID))
}

func (s *Server) codeOK(u *User, code string) bool {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimRight(u.TOTPSecret, "="))
	if err != nil {
		return false
	}
	step := s.Now().Unix() / 30
	for _, d := range []int64{-1, 0, 1} {
		if hotp(key, uint64(step+d)) == code {
			return true
		}
	}
	return false
}

func (s *Server) newSession(u *User, devUUID string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss := &session{userID: u.ID, deviceUUID: devUUID, deviceID: uuid.NewSHA1(uuid.NameSpaceOID, []byte(u.ID+devUUID)).String(),
		sessionID: uuid.NewString(), rotated: map[string]bool{}, replay: map[string]map[string]any{}}
	return s.issue(ss, u)
}

// issue rotates tokens for ss; caller holds s.mu.
func (s *Server) issue(ss *session, u *User) map[string]any {
	access := "at_" + uuid.NewString()
	if ss.refresh != "" {
		ss.rotated[ss.refresh] = true
		delete(s.byRT, ss.refresh)
	}
	ss.refresh = "rt_" + uuid.NewString()
	s.byRT[ss.refresh] = ss
	s.sessions[access] = ss
	now := s.Now()
	return map[string]any{"two_factor_required": false, "access_token": access, "access_expires_at": now.Add(time.Hour).UTC().Format(time.RFC3339),
		"refresh_token": ss.refresh, "refresh_expires_at": now.Add(90 * 24 * time.Hour).UTC().Format(time.RFC3339),
		"offline_grant": s.grant(ss, u), "user": s.userPayload(u),
		"device": map[string]any{"id": ss.deviceID, "device_uuid": ss.deviceUUID, "name": "test", "platform": "windows"}}
}

func (s *Server) grant(ss *session, u *User) string {
	now := s.Now().UTC()
	unlock := "none"
	if u.TOTPSecret != "" {
		unlock = "totp_on_start"
	}
	p, _ := json.Marshal(map[string]any{"kid": Kid, "user_id": u.ID, "device_id": ss.deviceID, "session_id": ss.sessionID,
		"roles": u.Roles, "two_factor_enabled": u.TOTPSecret != "", "totp_secret_version": 1, "offline_unlock": unlock,
		"issued_at": now.Format(time.RFC3339), "offline_until": now.Add(s.GrantTTL).Format(time.RFC3339)})
	sig := ed25519.Sign(s.priv, p)
	return base64.RawURLEncoding.EncodeToString(p) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request, body map[string]any) {
	rt, rid := str(body["refresh_token"]), str(body["request_id"])
	s.mu.Lock()
	ss := s.byRT[rt]
	var resp map[string]any
	if ss == nil {
		for _, cand := range s.sessions {
			if cand.rotated[rt] {
				if prev, okR := cand.replay[rid]; okR {
					resp = prev
				} else {
					cand.revoked = true // reuse of a rotated token
				}
				ss = cand
				break
			}
		}
		if ss == nil {
			s.mu.Unlock()
			fail(w, 401, "SESSION_REVOKED", nil)
			return
		}
		if resp == nil {
			s.mu.Unlock()
			fail(w, 401, "REFRESH_REUSED", nil)
			return
		}
	} else if ss.revoked {
		s.mu.Unlock()
		fail(w, 401, "SESSION_REVOKED", map[string]any{"wipe": ss.wipe})
		return
	} else {
		resp = s.issue(ss, s.userByID(ss.userID))
		ss.replay[rid] = resp
	}
	drop := s.DropRefreshResponse
	s.DropRefreshResponse = false
	s.mu.Unlock()
	if drop {
		if hj, okH := w.(http.Hijacker); okH {
			c, _, _ := hj.Hijack()
			_ = c.Close()
			return
		}
	}
	ok(w, resp)
}

func (s *Server) offlineSecret(w http.ResponseWriter, r *http.Request, body map[string]any) {
	ss := s.auth(w, r)
	if ss == nil {
		return
	}
	u := s.userByID(ss.userID)
	if u.TOTPSecret == "" || !s.codeOK(u, str(body["code"])) {
		fail(w, 422, "INVALID_2FA_CODE", nil)
		return
	}
	s.mu.Lock()
	pubB64 := s.devices[ss.deviceUUID]
	s.mu.Unlock()
	pubRaw, _ := base64.StdEncoding.DecodeString(pubB64)
	var pub [32]byte
	copy(pub[:], pubRaw)
	sealed, err := box.SealAnonymous(nil, []byte(u.TOTPSecret), &pub, rand.Reader)
	if err != nil {
		fail(w, 500, "SERVER_ERROR", nil)
		return
	}
	ok(w, map[string]any{"sealed_secret": base64.StdEncoding.EncodeToString(sealed), "secret_version": 1, "algorithm": "SHA1", "digits": 6, "period": 30})
}

func str(v any) string { s, _ := v.(string); return s }
