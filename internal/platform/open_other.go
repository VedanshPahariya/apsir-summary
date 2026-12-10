//go:build !windows

package platform

import "os/exec"

// OpenFolder opens a folder in the desktop file manager.
func OpenFolder(path string) error { return exec.Command("xdg-open", path).Start() }
