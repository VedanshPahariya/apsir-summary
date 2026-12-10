// Package platform holds OS specifics: paths, global settings, atomic file
// replacement. Windows types never leave this package (Section 2.1).
package platform

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ErrBadUserID means a user id is not a UUID; it would otherwise become a path.
var ErrBadUserID = errors.New("invalid user id")

// Paths resolves every folder the app uses. Root is
// %LOCALAPPDATA%\UPCA\CricketSummary (local, never roaming, never the
// install folder).
type Paths struct {
	Root string
}

// DefaultPaths returns the per-user local data root.
func DefaultPaths() (Paths, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		var err error
		if base, err = os.UserCacheDir(); err != nil {
			return Paths{}, err
		}
	}
	return Paths{Root: filepath.Join(base, "UPCA", "CricketSummary")}, nil
}

// Settings is the global settings.json path.
func (p Paths) Settings() string { return filepath.Join(p.Root, "settings.json") }

// Logs is the global log folder.
func (p Paths) Logs() string { return filepath.Join(p.Root, "logs") }

// UserDir is users\<user_id>; the id must be a UUID.
func (p Paths) UserDir(userID string) (string, error) {
	if !uuidRe.MatchString(userID) {
		return "", ErrBadUserID
	}
	return filepath.Join(p.Root, "users", userID), nil
}

// UserDB is users\<user_id>\upca.db.
func (p Paths) UserDB(userID string) (string, error) {
	d, err := p.UserDir(userID)
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "upca.db"), nil
}

// Backups is users\<user_id>\backups.
func (p Paths) Backups(userID string) (string, error) {
	d, err := p.UserDir(userID)
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "backups"), nil
}

// Quarantine is users\<user_id>\quarantine.
func (p Paths) Quarantine(userID string) (string, error) {
	d, err := p.UserDir(userID)
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "quarantine"), nil
}

// RecoveryLog is users\<user_id>\recovery.log (outside the database, which
// may be the broken part).
func (p Paths) RecoveryLog(userID string) (string, error) {
	d, err := p.UserDir(userID)
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "recovery.log"), nil
}

// EnsureUser creates the user's folders with owner-only permissions.
func (p Paths) EnsureUser(userID string) error {
	for _, f := range []func(string) (string, error){p.UserDir, p.Backups, p.Quarantine} {
		d, err := f(userID)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	return os.MkdirAll(p.Logs(), 0o700)
}
