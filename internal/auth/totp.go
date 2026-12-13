package auth

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 default, as BE provisions (algorithm SHA1)
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

// TOTPSecret is the provisioned offline secret (stored in user/<id>/totp).
type TOTPSecret struct {
	Secret    string `json:"secret"` // base32
	Version   int    `json:"secret_version"`
	Algorithm string `json:"algorithm"`
	Digits    int    `json:"digits"`
	Period    int    `json:"period"`
}

func (s TOTPSecret) period() int64 {
	if s.Period <= 0 {
		return 30
	}
	return int64(s.Period)
}

func (s TOTPSecret) digits() int {
	if s.Digits <= 0 {
		return 6
	}
	return s.Digits
}

func decodeBase32(secret string) ([]byte, error) {
	s := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	s = strings.TrimRight(s, "=")
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(s)
}

// HOTP is RFC 4226 with SHA-1.
func HOTP(key []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, code%mod)
}

// MatchTOTP checks code against steps t-1, t, t+1 in constant time and
// returns the matching step. Steps ≤ lastUsed are refused (replay).
func MatchTOTP(sec TOTPSecret, code string, at time.Time, lastUsed int64) (int64, bool, error) {
	key, err := decodeBase32(sec.Secret)
	if err != nil {
		return 0, false, fmt.Errorf("totp: bad secret")
	}
	code = strings.TrimSpace(code)
	if len(code) != sec.digits() {
		return 0, false, nil
	}
	step := at.Unix() / sec.period()
	var found int64 = -1
	for _, s := range []int64{step - 1, step, step + 1} {
		if s <= lastUsed {
			continue
		}
		want := HOTP(key, uint64(s), sec.digits())
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 && found < 0 {
			found = s
		}
	}
	if found < 0 {
		return 0, false, nil
	}
	return found, true, nil
}
