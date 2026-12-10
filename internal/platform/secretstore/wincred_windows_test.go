//go:build windows

package secretstore

import (
	"os"
	"testing"
)

// TestD1T2S1_WindowsContract writes real generic credentials under
// UPCA.CricketSummary/test-<pid>/ and removes them afterwards.
func TestD1T2S1_WindowsContract(t *testing.T) {
	if os.Getenv("UPCA_SKIP_WINCRED") != "" {
		t.Skip("UPCA_SKIP_WINCRED set")
	}
	contract(t, NewWindows(), "test-"+itoaPid())
}

func itoaPid() string {
	n := os.Getpid()
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
