package bindings

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/upca/cricketsummary/internal/app"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/devseed/sample"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/query"
	"github.com/upca/cricketsummary/internal/store"
)

// ── SyncService ─────────────────────────────────────────────────────────

// SyncService shows the outbox and sync state. Pushing and pulling arrive
// with the backend integration (D9); until then every change waits safely
// in the outbox.
type SyncService struct{ base }

// SyncStatus is the sync:state payload (Section 7.8).
type SyncStatus struct {
	State         string  `json:"state"`
	PendingCount  int     `json:"pending_count"`
	FailedCount   int     `json:"failed_count"`
	ReviewCount   int     `json:"review_count"`
	LastSuccessAt *string `json:"last_success_at"`
}

// Status returns the sync state with its counts.
// Example: SyncService.Status() → {state: "offline", pending_count: 12}
func (s *SyncService) Status(ctx context.Context) (SyncStatus, error) {
	qq, err := s.q()
	if err != nil {
		return SyncStatus{}, err
	}
	c, err := qq.SyncCounts(ctx)
	if err != nil {
		return SyncStatus{}, fail(err)
	}
	d, err := qq.DashboardSummary(ctx, nil)
	if err != nil {
		return SyncStatus{}, fail(err)
	}
	// Precedence (7.8): offline outranks failed, conflict and pending.
	return SyncStatus{State: "offline", PendingCount: c.Pending, FailedCount: c.Failed, ReviewCount: c.Review, LastSuccessAt: d.LastSyncSuccess}, nil
}

// SyncNow starts a sync cycle (needs the backend integration).
// Example: SyncService.SyncNow() → error NEEDS_CONNECTION
func (s *SyncService) SyncNow(_ context.Context) error { return apperr.New(apperr.NeedsConnection) }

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

// ── DevService ──────────────────────────────────────────────────────────

// DevService exists only in developer builds (DevMode); every method
// refuses in release builds.
type DevService struct{ base }

func (s *DevService) guard() error {
	if !app.IsDev() {
		return apperr.WithMessage(apperr.Forbidden, "Developer tools are not available in this build.")
	}
	return nil
}

// StartProfile opens the offline developer profile (reference data seeded,
// snapshot marked complete). Nothing in it is ever synced.
// Example: DevService.StartProfile("Developer", false) → "0193…" (user id)
func (s *DevService) StartProfile(ctx context.Context, name string, superAdmin bool) (string, error) {
	if err := s.guard(); err != nil {
		return "", err
	}
	id, err := s.k.StartDevProfile(ctx, name, superAdmin)
	return id, fail(err)
}

// SeedFakeData enters a small, consistent sample: a tournament, two teams of
// 11, and one completed T20 match, through the normal commands.
// Example: DevService.SeedFakeData() → {match_id: "…", …}
func (s *DevService) SeedFakeData(ctx context.Context) (sample.Result, error) {
	if err := s.guard(); err != nil {
		return sample.Result{}, err
	}
	e, err := s.env()
	if err != nil {
		return sample.Result{}, err
	}
	r, err := sample.Enter(ctx, e, time.Now())
	return r, fail(err)
}

// DumpOutbox returns every outbox row (for debugging sync).
// Example: DevService.DumpOutbox() → {items: […]}
func (s *DevService) DumpOutbox(ctx context.Context) (query.Page[query.OutboxItem], error) {
	if err := s.guard(); err != nil {
		return query.Page[query.OutboxItem]{}, err
	}
	qq, err := s.q()
	if err != nil {
		return query.Page[query.OutboxItem]{}, err
	}
	p, err := qq.Outbox(ctx, nil, "", query.ListQuery{Limit: query.MaxLimit})
	return p, fail(err)
}

func openPath(p string) error { return platform.OpenFolder(p) }
