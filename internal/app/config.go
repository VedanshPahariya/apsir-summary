// Package app holds the Kernel: ordered init and shutdown, the per-user
// session, background workers and the startup state machine (Section 2.3).
package app

import "time"

// Build-time values, set with -ldflags "-X github.com/upca/cricketsummary/internal/app.Version=…".
var (
	Version = "0.1.0-dev"
	// APIBaseURL is the default server; Settings can override it. Release
	// packaging sets the production HTTPS address (owner decision 3).
	APIBaseURL = "http://localhost:8000/api/v1"
	// RequireHTTPS refuses plain-HTTP server addresses (release builds).
	RequireHTTPS = "false"
)

// Config holds every Section 2.5 tunable.
type Config struct {
	SyncSchemaVersion   int
	ConnectTimeout      time.Duration
	RequestTimeout      time.Duration
	PushTimeout         time.Duration
	RetryTries          int
	RetryMin, RetryMax  time.Duration
	PushDebounce        time.Duration
	AutoSyncInterval    time.Duration
	PushMaxMutations    int
	PushMaxBytes        int
	PullLimit           int
	SnapshotLimit       int
	RefreshBeforeExpiry time.Duration
	ClockRollbackTol    time.Duration
	BusyTimeoutMS       int
	WALAutoCheckpoint   int
	CheckpointInterval  time.Duration
	BackupCheckInterval time.Duration
	PageSizeDefault     int
	PageSizeMax         int
	ShutdownWait        time.Duration
	FullIntegrityEvery  time.Duration
	DataChangedCoalesce time.Duration
}

// DefaultConfig returns the Section 2.5 defaults.
func DefaultConfig() Config {
	return Config{
		SyncSchemaVersion: 1,
		ConnectTimeout:    10 * time.Second, RequestTimeout: 30 * time.Second, PushTimeout: 60 * time.Second,
		RetryTries: 5, RetryMin: time.Second, RetryMax: time.Minute,
		PushDebounce: 2 * time.Second, AutoSyncInterval: 5 * time.Minute,
		PushMaxMutations: 200, PushMaxBytes: 2 << 20, PullLimit: 500, SnapshotLimit: 1000,
		RefreshBeforeExpiry: 5 * time.Minute, ClockRollbackTol: 5 * time.Minute,
		BusyTimeoutMS: 5000, WALAutoCheckpoint: 1000, CheckpointInterval: 10 * time.Minute,
		BackupCheckInterval: 5 * time.Minute, PageSizeDefault: 50, PageSizeMax: 200,
		ShutdownWait: 5 * time.Second, FullIntegrityEvery: 7 * 24 * time.Hour, DataChangedCoalesce: 100 * time.Millisecond,
	}
}

// HTTPSOnly reports whether this build refuses plain-HTTP servers.
func HTTPSOnly() bool { return RequireHTTPS == "true" }
