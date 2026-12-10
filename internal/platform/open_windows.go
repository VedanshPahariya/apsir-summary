//go:build windows

package platform

import "os/exec"

// OpenFolder opens a folder in Windows Explorer.
func OpenFolder(path string) error {
	// explorer.exe returns exit code 1 even on success; only a start failure is an error.
	return exec.Command("explorer.exe", path).Start()
}
