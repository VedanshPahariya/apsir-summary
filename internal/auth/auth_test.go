package auth

import (
	"encoding/base32"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fixture struct {
	Kid       string `json:"kid"`
	PublicKey string `json:"public_key"`
	Grant     string `json:"grant"`
}

func loadFixture(t *testing.T) fixture {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "reference", "offline_grant_fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// D6.T3.S1: BE's published fixture verifies byte for byte; one changed byte fails.
func TestD6T3S1_GrantFixture(t *testing.T) {
	f := loadFixture(t)
	if EmbeddedKeys[f.Kid] != f.PublicKey {
		t.Fatalf("embedded key for %s differs from the BE fixture", f.Kid)
	}
	g, err := ParseGrant(f.Grant, EmbeddedKeys)
	if err != nil {
		t.Fatalf("fixture refused: %v", err)
	}
	if g.UserID != "9c035cc1-0b1f-4244-9917-ba3bb147ab1e" || g.Kid != "2026-12" {
		t.Fatalf("payload decoded wrong: %+v", g)
	}
	at := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	if err := CheckGrant(g, g.UserID, g.DeviceID, g.SessionID, at); err != nil {
		t.Fatalf("valid window refused: %v", err)
	}
	if err := CheckGrant(g, g.UserID, g.DeviceID, g.SessionID, g.OfflineUntil.Add(time.Second)); !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("expired grant not refused: %v", err)
	}
	if err := CheckGrant(g, "someone-else", g.DeviceID, g.SessionID, at); !errors.Is(err, ErrGrantInvalid) {
		t.Fatalf("other user accepted: %v", err)
	}
	for i := 0; i < len(f.Grant); i += 37 {
		b := []byte(f.Grant)
		if b[i] == '.' {
			continue
		}
		if b[i] == 'A' {
			b[i] = 'B'
		} else {
			b[i] = 'A'
		}
		if _, err := ParseGrant(string(b), EmbeddedKeys); err == nil {
			t.Fatalf("tampered byte %d accepted", i)
		}
	}
	if _, err := ParseGrant(f.Grant, map[string]string{"other": f.PublicKey}); err == nil {
		t.Fatal("unknown kid accepted")
	}
}

// D6.T3.S2: RFC 6238 SHA-1 vectors (6-digit truncation of the 8-digit table).
func TestD6T3S2_TOTPVectors(t *testing.T) {
	key := []byte("12345678901234567890")
	sec := TOTPSecret{Secret: base32.StdEncoding.EncodeToString(key), Digits: 8, Period: 30}
	cases := map[int64]string{59: "94287082", 1111111109: "07081804", 1111111111: "14050471", 1234567890: "89005924", 2000000000: "69279037"}
	for ts, want := range cases {
		if got := HOTP(key, uint64(ts/30), 8); got != want {
			t.Fatalf("T=%d got %s want %s", ts, got, want)
		}
		if _, ok, _ := MatchTOTP(sec, want, time.Unix(ts, 0), -1); !ok {
			t.Fatalf("T=%d not matched", ts)
		}
	}
	// ±1 step accepted, ±2 refused, replay refused.
	sec.Digits = 6
	at := time.Unix(1_700_000_000, 0)
	step := at.Unix() / 30
	for d, want := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		code := HOTP(key, uint64(step+d), 6)
		if _, ok, _ := MatchTOTP(sec, code, at, -1); ok != want {
			t.Fatalf("offset %d: ok=%v want %v", d, ok, want)
		}
	}
	code := HOTP(key, uint64(step), 6)
	if _, ok, _ := MatchTOTP(sec, code, at, step); ok {
		t.Fatal("replayed step accepted")
	}
}
