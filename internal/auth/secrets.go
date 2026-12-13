package auth

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/nacl/box"

	"github.com/upca/cricketsummary/internal/clock"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
)

// Secret store keys (desktop §3.1).
const (
	keyDevice    = "device/identity"
	keyGrantKeys = "app/grant_keys"
)

func userKey(userID, name string) string { return "user/" + userID + "/" + name }

// DeviceIdentity is this Windows profile's device (desktop §3.2).
type DeviceIdentity struct {
	DeviceUUID string `json:"device_uuid"`
	PrivateKey string `json:"private_key"` // base64 X25519
	PublicKey  string `json:"public_key"`  // base64 X25519
}

func (d DeviceIdentity) keys() (*[32]byte, *[32]byte, error) {
	pub, err1 := base64.StdEncoding.DecodeString(d.PublicKey)
	priv, err2 := base64.StdEncoding.DecodeString(d.PrivateKey)
	if err1 != nil || err2 != nil || len(pub) != 32 || len(priv) != 32 {
		return nil, nil, errors.New("device key damaged")
	}
	var p, s [32]byte
	copy(p[:], pub)
	copy(s[:], priv)
	return &p, &s, nil
}

// PendingRefresh marks a refresh whose outcome is not yet known (§3.4).
type PendingRefresh struct {
	RequestID string    `json:"request_id"`
	StartedAt time.Time `json:"started_at"`
}

// SessionEntry is user/<id>/session.
type SessionEntry struct {
	RefreshToken     string          `json:"refresh_token"`
	SessionID        string          `json:"session_id"`
	ServerDeviceID   string          `json:"device_id"`
	RefreshExpiresAt string          `json:"refresh_expires_at"`
	Pending          *PendingRefresh `json:"pending,omitempty"`
}

// TimeGuardEntry is user/<id>/timeguard.
type TimeGuardEntry struct {
	Clock        clock.State `json:"clock"`
	LastTOTPStep int64       `json:"last_totp_step"`
	Failed       int         `json:"failed"`
	LockoutUntil time.Time   `json:"lockout_until"`
	LockoutLevel int         `json:"lockout_level"`
}

type secrets struct{ s secretstore.Store }

func storageErr(err error) error {
	if err == nil || errors.Is(err, secretstore.ErrNotFound) {
		return err
	}
	return fmt.Errorf("%w: %v", ErrSecureStorage, err)
}

// ErrSecureStorage means Credential Manager failed (never falls back to a file).
var ErrSecureStorage = errors.New("SECURE_STORAGE_UNAVAILABLE")

func (s secrets) getJSON(key string, v any) (bool, error) {
	b, err := s.s.Get(key)
	if errors.Is(err, secretstore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, storageErr(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, nil // damaged entry: treated as missing
	}
	return true, nil
}

func (s secrets) putJSON(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return storageErr(s.s.Put(key, b))
}

func (s secrets) del(key string) error { return storageErr(s.s.Delete(key)) }

// deviceIdentity loads or creates the device identity.
func (s secrets) deviceIdentity() (DeviceIdentity, error) {
	var d DeviceIdentity
	ok, err := s.getJSON(keyDevice, &d)
	if err != nil {
		return d, err
	}
	if ok && d.DeviceUUID != "" {
		if _, _, kerr := d.keys(); kerr == nil {
			return d, nil
		}
	}
	pub, priv, err := box.GenerateKey(rand.Reader)
	if err != nil {
		return d, err
	}
	d = DeviceIdentity{
		DeviceUUID: uuid.Must(uuid.NewV7()).String(),
		PrivateKey: base64.StdEncoding.EncodeToString(priv[:]),
		PublicKey:  base64.StdEncoding.EncodeToString(pub[:]),
	}
	return d, s.putJSON(keyDevice, d)
}

// grantKeys returns embedded keys plus fetched ones (embedded always win).
func (s secrets) grantKeys() map[string]string {
	out := map[string]string{}
	var fetched map[string]string
	if ok, _ := s.getJSON(keyGrantKeys, &fetched); ok {
		for k, v := range fetched {
			out[k] = v
		}
	}
	for k, v := range EmbeddedKeys {
		out[k] = v
	}
	return out
}

func (s secrets) deleteUser(userID string, all bool) error {
	names := []string{"session", "grant", "totp"}
	if all {
		names = append(names, "timeguard")
	}
	var first error
	for _, n := range names {
		if err := s.del(userKey(userID, n)); err != nil && first == nil {
			first = err
		}
	}
	return first
}
