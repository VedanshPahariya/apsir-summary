//go:build !windows

package platform

import (
	"os"

	"golang.org/x/sys/unix"
)

// replaceFile renames src over dst and syncs the directory.
func replaceFile(src, dst string) error {
	if err := os.Rename(src, dst); err != nil {
		return err
	}
	if d, err := os.Open(dstDir(dst)); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func dstDir(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[:i]
		}
	}
	return "."
}

// FreeSpace returns the bytes available to the caller on dir's volume.
func FreeSpace(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}
