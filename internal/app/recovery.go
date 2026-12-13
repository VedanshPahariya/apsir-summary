package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/store"
)

// QuarantineResult describes one quarantine folder.
type QuarantineResult struct {
	Folder string            `json:"folder"`
	Files  map[string]string `json:"files"` // name -> sha256
}

// Quarantine copies upca.db, -wal and -shm byte for byte into
// quarantine\<timestamp>\ and verifies the copies (Section 5.6 step 1). It
// never modifies the originals. The database must be closed.
func Quarantine(dbPath, quarantineDir string, now time.Time) (QuarantineResult, error) {
	folder := filepath.Join(quarantineDir, now.UTC().Format("20060102T150405Z"))
	res := QuarantineResult{Folder: folder, Files: map[string]string{}}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return res, err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := dbPath + suffix
		if _, err := os.Stat(src); err != nil {
			continue
		}
		dst := filepath.Join(folder, filepath.Base(src))
		if err := store.CopyFileSync(src, dst); err != nil {
			return res, fmt.Errorf("quarantine %s: %w", filepath.Base(src), err)
		}
		a, _, err := store.HashFile(src)
		if err != nil {
			return res, err
		}
		b, _, err := store.HashFile(dst)
		if err != nil {
			return res, err
		}
		if a != b {
			return res, fmt.Errorf("quarantine copy of %s does not match", filepath.Base(src))
		}
		res.Files[filepath.Base(src)] = a
	}
	return res, nil
}

// RestoreLatestBackup quarantines the current files, then restores the
// newest verified backup and reopens the database (Section 5.6 step 2).
func (k *Kernel) RestoreLatestBackup(ctx context.Context, userID string) (store.Manifest, error) {
	backups, err := k.Paths.Backups(userID)
	if err != nil {
		return store.Manifest{}, apperr.From(err)
	}
	list, err := store.ListBackups(backups)
	if err != nil || len(list) == 0 {
		return store.Manifest{}, apperr.WithMessage(apperr.NotFound, "No verified backup is available.")
	}
	return k.RestoreBackup(ctx, userID, list[0].ID)
}

// RestoreBackup restores one backup by id, safely and reversibly: a
// pre_restore backup when the current database still opens, a quarantine
// copy always, then verify-and-swap.
func (k *Kernel) RestoreBackup(ctx context.Context, userID, backupID string) (store.Manifest, error) {
	dbPath, err := k.Paths.UserDB(userID)
	if err != nil {
		return store.Manifest{}, apperr.From(err)
	}
	backups, _ := k.Paths.Backups(userID)
	quarantine, _ := k.Paths.Quarantine(userID)
	list, err := store.ListBackups(backups)
	if err != nil {
		return store.Manifest{}, apperr.From(err)
	}
	var m *store.Manifest
	for i := range list {
		if list[i].ID == backupID {
			m = &list[i]
		}
	}
	if m == nil {
		return store.Manifest{}, apperr.WithMessage(apperr.NotFound, "That backup could not be found.")
	}
	k.setHealth("recovering", "Restoring a backup")
	var sess core.Session
	if u, err := k.User(); err == nil && u.UserID == userID {
		sess = u.Session
		if _, err := u.DB.Backup(ctx, backups, store.BackupOptions{Kind: store.BackupPreRestore, AppVersion: Version, Now: time.Now()}); err != nil {
			k.Log.Warn("pre_restore backup failed; relying on quarantine", "err", err)
		}
	} else {
		st := k.AuthState()
		if k.Auth.UserID() != userID && (st.State != StateRecovery || st.User == nil || *st.User != userID) {
			return store.Manifest{}, apperr.WithMessage(apperr.Unauthenticated, "Sign in to restore this data.")
		}
		sess = core.Session{UserID: userID, ServerDeviceID: k.Auth.ServerDeviceID(), Roles: k.Auth.Roles()}
	}
	prepared, err := store.PrepareRestore(ctx, backups, *m, dbPath)
	if err != nil {
		k.setHealth("corrupt", "The backup could not be verified.")
		return store.Manifest{}, apperr.From(err)
	}
	k.CloseUser()
	q, err := Quarantine(dbPath, quarantine, time.Now())
	if err != nil {
		_ = os.Remove(prepared)
		return store.Manifest{}, apperr.From(err)
	}
	if err := store.SwapIn(prepared, dbPath, filepath.Join(q.Folder, "replaced")); err != nil {
		return store.Manifest{}, apperr.From(err)
	}
	k.recoveryLog(userID, "backup_restored", map[string]any{"backup": m.ID, "quarantine": q.Folder})
	if err := k.OpenUser(ctx, userID, sess); err != nil {
		return store.Manifest{}, err
	}
	k.publishReady()
	if u, err := k.User(); err == nil {
		_ = u.DB.Write(ctx, func(tx store.Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO recovery_events (occurred_at, kind, details) VALUES (?, 'backup_restored', json_object('backup', ?, 'quarantine', ?))`,
				time.Now().UTC().Format(time.RFC3339Nano), m.ID, q.Folder)
			return err
		})
	}
	return *m, nil
}
