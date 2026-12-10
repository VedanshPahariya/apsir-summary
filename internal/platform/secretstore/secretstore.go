// Package secretstore keeps secrets (tokens, grant, TOTP secret, device key)
// in Windows Credential Manager, or in memory for tests. There is no file
// fallback: when Credential Manager fails the app reports
// SECURE_STORAGE_UNAVAILABLE (Section 3.1).
package secretstore

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

// Prefix is prepended to every Credential Manager target name.
const Prefix = "UPCA.CricketSummary/"

// MaxBlob is the Credential Manager blob limit (CRED_MAX_CREDENTIAL_BLOB_SIZE).
const MaxBlob = 2560

var (
	// ErrNotFound means no secret is stored under the key.
	ErrNotFound = errors.New("secret not found")
	// ErrTooLarge means the value exceeds MaxBlob bytes.
	ErrTooLarge = errors.New("secret exceeds the 2,560-byte Credential Manager limit")
	// ErrUnavailable wraps any failure of the underlying store.
	ErrUnavailable = errors.New("secure storage unavailable")
	// ErrBadKey means the key is empty or contains characters we never use.
	ErrBadKey = errors.New("invalid secret key")
)

// Store is the secret storage contract. Keys are relative to Prefix, for
// example "device/identity" or "user/<id>/session".
type Store interface {
	Get(key string) ([]byte, error)
	Put(key string, value []byte) error
	Delete(key string) error // deleting a missing key is not an error
	List(prefix string) ([]string, error)
}

// ValidKey allows only [A-Za-z0-9/_-.] so a key can never escape its prefix.
func ValidKey(k string) bool {
	if k == "" || strings.Contains(k, "..") || strings.HasPrefix(k, "/") {
		return false
	}
	for _, r := range k {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '/' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

// Memory is an in-memory Store for tests. FailAll simulates an unavailable store.
type Memory struct {
	mu      sync.Mutex
	m       map[string][]byte
	FailAll bool
}

// NewMemory returns an empty in-memory store.
func NewMemory() *Memory { return &Memory{m: map[string][]byte{}} }

// Get implements Store.
func (s *Memory) Get(key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailAll {
		return nil, ErrUnavailable
	}
	if !ValidKey(key) {
		return nil, ErrBadKey
	}
	v, ok := s.m[key]
	if !ok {
		return nil, ErrNotFound
	}
	return append([]byte(nil), v...), nil
}

// Put implements Store.
func (s *Memory) Put(key string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailAll {
		return ErrUnavailable
	}
	if !ValidKey(key) {
		return ErrBadKey
	}
	if len(value) > MaxBlob {
		return ErrTooLarge
	}
	s.m[key] = append([]byte(nil), value...)
	return nil
}

// Delete implements Store.
func (s *Memory) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailAll {
		return ErrUnavailable
	}
	delete(s.m, key)
	return nil
}

// List implements Store.
func (s *Memory) List(prefix string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailAll {
		return nil, ErrUnavailable
	}
	var out []string
	for k := range s.m {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, nil
}
