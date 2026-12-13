// Package auth is sign-in, the session, offline access and wipe (desktop §3).
// Secrets live only in the secret store or in this package's memory; nothing
// here is ever returned to the UI.
package auth

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Grant is the offline grant payload (BE §5.3).
type Grant struct {
	Kid               string    `json:"kid"`
	UserID            string    `json:"user_id"`
	DeviceID          string    `json:"device_id"`
	SessionID         string    `json:"session_id"`
	Roles             []string  `json:"roles"`
	TwoFactorEnabled  bool      `json:"two_factor_enabled"`
	TOTPSecretVersion int       `json:"totp_secret_version"`
	OfflineUnlock     string    `json:"offline_unlock"`
	IssuedAt          time.Time `json:"issued_at"`
	OfflineUntil      time.Time `json:"offline_until"`
}

// Grant verification errors. GRANT_INVALID is logged without the contents.
var (
	ErrGrantInvalid = errors.New("GRANT_INVALID")
	ErrGrantExpired = errors.New("OFFLINE_GRANT_EXPIRED")
)

// EmbeddedKeys are the offline-grant public keys compiled into the app;
// always trusted (desktop §3.1). From BE GET /auth/keys, kid 2026-12.
var EmbeddedKeys = map[string]string{
	"2026-12": "HvgZa0dtQVUvjXclxJoyrwhF+3eeGXMD0j8BtTnBQqQ=",
}

// ParseGrant checks the signature against keys (kid → base64 public key)
// and decodes the payload. It does not check identity or time.
func ParseGrant(raw string, keys map[string]string) (*Grant, error) {
	payloadB64, sigB64, ok := strings.Cut(raw, ".")
	if !ok || payloadB64 == "" || sigB64 == "" || strings.Contains(sigB64, ".") {
		return nil, fmt.Errorf("%w: malformed", ErrGrantInvalid)
	}
	payload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, fmt.Errorf("%w: payload encoding", ErrGrantInvalid)
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, fmt.Errorf("%w: signature encoding", ErrGrantInvalid)
	}
	var head struct {
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(payload, &head); err != nil || head.Kid == "" {
		return nil, fmt.Errorf("%w: payload", ErrGrantInvalid)
	}
	pubB64, ok := keys[head.Kid]
	if !ok {
		return nil, fmt.Errorf("%w: unknown kid", ErrGrantInvalid)
	}
	pub, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: bad key", ErrGrantInvalid)
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), payload, sig) {
		return nil, fmt.Errorf("%w: signature", ErrGrantInvalid)
	}
	var g Grant
	if err := json.Unmarshal(payload, &g); err != nil {
		return nil, fmt.Errorf("%w: payload", ErrGrantInvalid)
	}
	return &g, nil
}

// CheckGrant applies desktop §3.6 rules 2–3: identity and time window.
func CheckGrant(g *Grant, userID, deviceID, sessionID string, now time.Time) error {
	if g.UserID != userID || (deviceID != "" && g.DeviceID != deviceID) || (sessionID != "" && g.SessionID != sessionID) {
		return fmt.Errorf("%w: identity", ErrGrantInvalid)
	}
	if g.IssuedAt.After(now.Add(5 * time.Minute)) {
		return fmt.Errorf("%w: issued in the future", ErrGrantInvalid)
	}
	if !now.Before(g.OfflineUntil) {
		return ErrGrantExpired
	}
	return nil
}
