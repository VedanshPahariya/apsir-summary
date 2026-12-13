//go:build !windows

package platform

import (
	"os"
	"runtime"
)

// OSVersion is a best-effort OS description off Windows (tests only).
func OSVersion() string { return runtime.GOOS }

// ComputerName is the device's default name.
func ComputerName() string {
	n, err := os.Hostname()
	if err != nil || n == "" {
		return "computer"
	}
	return n
}
