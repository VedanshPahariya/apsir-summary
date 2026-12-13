//go:build windows

package platform

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// OSVersion is the real Windows version from RtlGetVersion (desktop §3.2).
func OSVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("Windows %d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

// ComputerName is the device's default name.
func ComputerName() string {
	n, err := os.Hostname()
	if err != nil || n == "" {
		return "Windows PC"
	}
	return n
}
