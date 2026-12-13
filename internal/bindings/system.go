package bindings

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/upca/cricketsummary/internal/app"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/query"
	"github.com/upca/cricketsummary/internal/store"
	"github.com/upca/cricketsummary/internal/syncengine"
)

// ── SyncService ─────────────────────────────────────────────────────────

// SyncService runs sync and shows what is waiting, failed or under review
// (desktop §7.7–7.8).
type SyncService struct{ base }

// SyncStatus is the sync:state payload (Section 7.8).
type SyncStatus = syncengine.State

// Status returns the sync state with its counts.
// Example: SyncService.Status() → {state: "pending", pending_count: 12, failed_count: 0, review_count: 0}
func (s *SyncService) Status(ctx context.Context) (SyncStatus, error) {
	u, err := s.user()
	if err != nil {
		return SyncStatus{}, err
	}
	st, err := u.Sync.Status(ctx)
	return st, fail(err)
}

// SyncNow starts a sync cycle at once (ignored while one is running).
// Example: SyncService.SyncNow() → null
func (s *SyncService) SyncNow(ctx context.Context) error {
	return s.k.SyncNow(ctx)
}

// ResyncEverything downloads everything again in the background; unsent
// changes are kept and the app stays usable.
// Example: SyncService.ResyncEverything() → null
func (s *SyncService) ResyncEverything(ctx context.Context) error {
	u, err := s.user()
	if err != nil {
		return err
	}
	if err := u.Sync.ResyncEverything(ctx); err != nil {
		return fail(err)
	}
	s.k.NudgeSync()
	return nil
}

// DiscardChange drops a failed change and restores the server's version.
// Example: SyncService.DiscardChange("<mutation id>") → null
func (s *SyncService) DiscardChange(ctx context.Context, mutationID string) error {
	u, err := s.user()
	if err != nil {
		return err
	}
	return fail(u.Sync.Discard(ctx, mutationID))
}

// FixAndResend sends the record's current values again as a new change.
// Example: SyncService.FixAndResend("<mutation id>") → null
func (s *SyncService) FixAndResend(ctx context.Context, mutationID string) error {
	u, err := s.user()
	if err != nil {
		return err
	}
	if err := u.Sync.FixAndResend(ctx, mutationID); err != nil {
		return fail(err)
	}
	s.k.NudgeSync()
	return nil
}

// MergedChanges lists edits the server merged with someone else's.
// Example: SyncService.MergedChanges("", {}) → {items: [{kind: "field_overwrite", resource_type: "players"}]}
func (s *SyncService) MergedChanges(ctx context.Context, rootID string, q query.ListQuery) (query.Page[query.ConflictItem], error) {
	return s.conflicts(ctx, []string{"auto_resolved"}, rootID, q)
}

// ReviewOutcomes lists the Super Admin's decisions on this user's changes.
// Example: SyncService.ReviewOutcomes("", {}) → {items: [{status: "accepted", resolution_note: "…"}]}
func (s *SyncService) ReviewOutcomes(ctx context.Context, rootID string, q query.ListQuery) (query.Page[query.ConflictItem], error) {
	return s.conflicts(ctx, []string{"accepted", "rejected", "merged"}, rootID, q)
}

func (s *SyncService) conflicts(ctx context.Context, st []string, rootID string, q query.ListQuery) (query.Page[query.ConflictItem], error) {
	qq, err := s.q()
	if err != nil {
		return query.Page[query.ConflictItem]{}, err
	}
	p, err := qq.Conflicts(ctx, st, rootID, q)
	return p, fail(err)
}

// PendingChanges lists unsent and in-flight changes, optionally for one match.
// Example: SyncService.PendingChanges("", {limit: 50}) → {items: [{op, resource_type, fields}]}
func (s *SyncService) PendingChanges(ctx context.Context, rootID string, q query.ListQuery) (query.Page[query.OutboxItem], error) {
	return s.outbox(ctx, []string{"pending", "in_flight", "deferred"}, rootID, q)
}

// FailedChanges lists rejected changes.
// Example: SyncService.FailedChanges("", {}) → {items: […]}
func (s *SyncService) FailedChanges(ctx context.Context, rootID string, q query.ListQuery) (query.Page[query.OutboxItem], error) {
	return s.outbox(ctx, []string{"rejected"}, rootID, q)
}

// AwaitingReview lists changes queued for the Super Admin.
// Example: SyncService.AwaitingReview("", {}) → {items: […]}
func (s *SyncService) AwaitingReview(ctx context.Context, rootID string, q query.ListQuery) (query.Page[query.OutboxItem], error) {
	return s.outbox(ctx, []string{"conflict_queued"}, rootID, q)
}

// AccessRemoved lists changes kept after access was removed.
// Example: SyncService.AccessRemoved("", {}) → {items: […]}
func (s *SyncService) AccessRemoved(ctx context.Context, rootID string, q query.ListQuery) (query.Page[query.OutboxItem], error) {
	return s.outbox(ctx, []string{"access_removed"}, rootID, q)
}

func (s *SyncService) outbox(ctx context.Context, st []string, rootID string, q query.ListQuery) (query.Page[query.OutboxItem], error) {
	qq, err := s.q()
	if err != nil {
		return query.Page[query.OutboxItem]{}, err
	}
	p, err := qq.Outbox(ctx, st, rootID, q)
	return p, fail(err)
}

// ── SettingsService ─────────────────────────────────────────────────────

// SettingsService covers database info and backups.
type SettingsService struct{ base }

// DatabaseInfo describes the local data file.
type DatabaseInfo struct {
	Path          string `json:"path"`
	SizeBytes     int64  `json:"size_bytes"`
	WALSizeBytes  int64  `json:"wal_size_bytes"`
	SchemaVersion int    `json:"schema_version"`
	BackupsFolder string `json:"backups_folder"`
	Health        string `json:"health"`
}

// DatabaseInfo returns paths, sizes and schema version.
// Example: SettingsService.DatabaseInfo() → {path, size_bytes, schema_version: 2}
func (s *SettingsService) DatabaseInfo(ctx context.Context) (DatabaseInfo, error) {
	u, err := s.user()
	if err != nil {
		return DatabaseInfo{}, err
	}
	v, _ := u.DB.SchemaVersion(ctx)
	b, _ := s.k.Paths.Backups(u.UserID)
	return DatabaseInfo{Path: u.DB.Path(), SizeBytes: size(u.DB.Path()), WALSizeBytes: size(u.DB.Path() + "-wal"),
		SchemaVersion: v, BackupsFolder: b, Health: s.k.DBHealth().State}, nil
}

func size(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return st.Size()
}

// Backups lists verified backups, newest first.
// Example: SettingsService.Backups() → [{id, kind: "hourly", created_at, size_bytes}]
func (s *SettingsService) Backups(_ context.Context) ([]store.Manifest, error) {
	u, err := s.user()
	if err != nil {
		return nil, err
	}
	dir, _ := s.k.Paths.Backups(u.UserID)
	list, err := store.ListBackups(dir)
	if list == nil {
		list = []store.Manifest{}
	}
	return list, fail(err)
}

// BackupNow takes a verified manual backup.
// Example: SettingsService.BackupNow() → {id, kind: "manual", sha256, …}
func (s *SettingsService) BackupNow(ctx context.Context) (store.Manifest, error) {
	u, err := s.user()
	if err != nil {
		return store.Manifest{}, err
	}
	dir, _ := s.k.Paths.Backups(u.UserID)
	m, err := u.DB.Backup(ctx, dir, store.BackupOptions{Kind: store.BackupManual, AppVersion: app.Version, Now: time.Now(), FreeSpace: platform.FreeSpace})
	if err == store.ErrLowDisk {
		return m, apperr.WithMessage(apperr.DBFull, "Not enough free disk space for a backup.")
	}
	return m, fail(err)
}

// ExportBackup copies a backup to a folder chosen by the user.
// Example: SettingsService.ExportBackup("<backup id>", "E:\\") → "E:\\upca-manual-….db"
func (s *SettingsService) ExportBackup(_ context.Context, backupID, destDir string) (string, error) {
	u, err := s.user()
	if err != nil {
		return "", err
	}
	dir, _ := s.k.Paths.Backups(u.UserID)
	list, err := store.ListBackups(dir)
	if err != nil {
		return "", fail(err)
	}
	for _, m := range list {
		if m.ID == backupID {
			p, err := store.ExportBackup(dir, m, filepath.Clean(destDir))
			return p, fail(err)
		}
	}
	return "", apperr.New(apperr.NotFound)
}

// RestoreBackup restores a backup (current data is kept in quarantine).
// Example: SettingsService.RestoreBackup("<backup id>") → {id, kind, …}
func (s *SettingsService) RestoreBackup(ctx context.Context, backupID string) (store.Manifest, error) {
	u, err := s.user()
	if err != nil {
		return store.Manifest{}, err
	}
	m, err := s.k.RestoreBackup(ctx, u.UserID, backupID)
	return m, fail(err)
}

// ── RecoveryService ─────────────────────────────────────────────────────

// RecoveryService drives the recovery screen (Section 5.6).
type RecoveryService struct{ base }

// RecoveryState is the recovery screen's data.
type RecoveryState struct {
	Auth    app.AuthStateEvent `json:"auth"`
	Health  app.DBHealthEvent  `json:"health"`
	Backups []store.Manifest   `json:"backups"`
}

// State returns the health and the backups available to restore.
// Example: RecoveryService.State() → {health: {state: "corrupt"}, backups: […]}
func (s *RecoveryService) State(_ context.Context) (RecoveryState, error) {
	st := RecoveryState{Auth: s.k.AuthState(), Health: s.k.DBHealth(), Backups: []store.Manifest{}}
	if st.Auth.User != nil {
		dir, err := s.k.Paths.Backups(*st.Auth.User)
		if err == nil {
			if list, err := store.ListBackups(dir); err == nil && list != nil {
				st.Backups = list
			}
		}
	}
	return st, nil
}

// RestoreLatestBackup quarantines the damaged files and restores the newest
// verified backup.
// Example: RecoveryService.RestoreLatestBackup() → {id, kind, …}
func (s *RecoveryService) RestoreLatestBackup(ctx context.Context) (store.Manifest, error) {
	st := s.k.AuthState()
	if st.User == nil {
		return store.Manifest{}, apperr.WithMessage(apperr.NotReady, "No user is selected.")
	}
	m, err := s.k.RestoreLatestBackup(ctx, *st.User)
	return m, fail(err)
}

func openPath(p string) error { return platform.OpenFolder(p) }
