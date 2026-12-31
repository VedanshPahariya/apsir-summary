package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/auth"
	"github.com/upca/cricketsummary/internal/clock"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
	"github.com/upca/cricketsummary/internal/query"
	"github.com/upca/cricketsummary/internal/store"
	"github.com/upca/cricketsummary/internal/syncengine"
)

// Auth states (Section 3.5).
const (
	StateStarting          = "STARTING"
	StateLoginRequired     = "LOGIN_REQUIRED"
	StateConnectToContinue = "CONNECT_TO_CONTINUE"
	StateTOTPRequired      = "TOTP_REQUIRED"
	// StateTOTPSetupRequired asks for a fresh code to provision offline TOTP.
	StateTOTPSetupRequired = "TOTP_SETUP_REQUIRED"
	// StatePasswordChangeRequired allows only change password and logout.
	StatePasswordChangeRequired = "PASSWORD_CHANGE_REQUIRED"
	StateReady                  = "READY"
	StateReadyOffline           = "READY_OFFLINE"
	StateRecovery               = "RECOVERY"
)

// UserSession is the open database of the signed-in user.
type UserSession struct {
	UserID  string
	DB      *store.DB
	Env     *core.Env
	Q       query.Queries
	Session core.Session

	Sync *syncengine.Engine

	coalescer *Coalescer
	sup       *Supervisor
	nudge     chan struct{}
}

// Kernel owns every long-lived service of the process.
type Kernel struct {
	Cfg      Config
	Paths    platform.Paths
	Settings *platform.SettingsStore
	Secrets  secretstore.Store
	Log      *slog.Logger
	Clock    clock.Clock
	API      *apiclient.Client
	Auth     *auth.Manager

	emit Emitter

	mu        sync.RWMutex
	user      *UserSession
	authState AuthStateEvent
	dbHealth  DBHealthEvent
	steps     []StartupEvent
	closing   bool
}

// NewKernel builds the kernel: paths → logging → settings → secret store →
// API client → auth. Nothing here opens a user database.
func NewKernel(paths platform.Paths, settings *platform.SettingsStore, secrets secretstore.Store, log *slog.Logger, emit Emitter) *Kernel {
	if emit == nil {
		emit = EmitterFunc(func(string, any) {})
	}
	k := &Kernel{Cfg: DefaultConfig(), Paths: paths, Settings: settings, Secrets: secrets, Log: log, Clock: clock.Real{}, emit: emit,
		authState: AuthStateEvent{State: StateStarting}, dbHealth: DBHealthEvent{State: "ok"}}
	var mgr *auth.Manager
	k.API = apiclient.New(apiclient.Config{
		BaseURL: k.BaseURL, AppVersion: Version, SyncSchema: k.Cfg.SyncSchemaVersion, Log: log,
		RetryTries: k.Cfg.RetryTries, RetryMin: k.Cfg.RetryMin, RetryMax: k.Cfg.RetryMax,
		OnResponse: func(m apiclient.Meta) {
			if mgr != nil {
				mgr.Observe(m)
			}
		},
	})
	mgr = auth.New(auth.Config{API: k.API, Secrets: secrets, Settings: settings, Clock: k.Clock, Log: log, AppVersion: Version,
		RefreshBefore: k.Cfg.RefreshBeforeExpiry, OnSessionEnd: k.onSessionEnd})
	k.Auth = mgr
	return k
}

// BaseURL is the server address: the one chosen on the sign-in screen, else
// the build default. A choice made under another default is ignored, so a new
// build moves every computer to its server (it used to stay on localhost).
func (k *Kernel) BaseURL() string {
	g := k.Settings.Get()
	if u := strings.TrimSpace(g.APIBaseURL); u != "" && g.APIBaseURLOver == APIBaseURL {
		return u
	}
	return APIBaseURL
}

// SetBaseURL saves a chosen server address. Empty, or the default itself,
// means no choice: the computer then follows the default of later builds.
func (k *Kernel) SetBaseURL(u string) error {
	over := APIBaseURL
	if u == "" || strings.EqualFold(u, APIBaseURL) {
		u, over = "", ""
	}
	return k.Settings.Update(func(g *platform.GlobalSettings) { g.APIBaseURL, g.APIBaseURLOver = u, over })
}

// SetEmitter replaces the emitter once the Wails app exists.
func (k *Kernel) SetEmitter(e Emitter) {
	k.mu.Lock()
	k.emit = e
	k.mu.Unlock()
}

func (k *Kernel) send(name string, data any) {
	k.mu.RLock()
	e := k.emit
	k.mu.RUnlock()
	e.Emit(name, data)
}

func (k *Kernel) step(step string, progress int, msg string) {
	ev := StartupEvent{Step: step, Progress: progress, Message: msg}
	k.mu.Lock()
	k.steps = append(k.steps, ev)
	k.mu.Unlock()
	k.send(EvStartup, ev)
}

func (k *Kernel) setAuth(ev AuthStateEvent) {
	k.mu.Lock()
	k.authState = ev
	k.mu.Unlock()
	k.send(EvAuthState, ev)
}

func (k *Kernel) setHealth(state, detail string) {
	ev := DBHealthEvent{State: state, Detail: detail}
	k.mu.Lock()
	k.dbHealth = ev
	k.mu.Unlock()
	k.send(EvDBHealth, ev)
}

// AuthState returns the current unlock state.
func (k *Kernel) AuthState() AuthStateEvent { k.mu.RLock(); defer k.mu.RUnlock(); return k.authState }

// DBHealth returns the current database health.
func (k *Kernel) DBHealth() DBHealthEvent { k.mu.RLock(); defer k.mu.RUnlock(); return k.dbHealth }

// StartupSteps returns the steps so far (for a UI that attaches late).
func (k *Kernel) StartupSteps() []StartupEvent {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return append([]StartupEvent(nil), k.steps...)
}

// User returns the open session or NOT_READY.
func (k *Kernel) User() (*UserSession, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.user == nil {
		return nil, apperr.WithMessage(apperr.NotReady, "Sign in to continue.")
	}
	return k.user, nil
}

// Start runs the startup state machine behind the splash (desktop §3.5).
// It never blocks the UI thread: callers run it on a goroutine.
func (k *Kernel) Start(ctx context.Context) {
	k.step("settings", 10, "Reading settings")
	if k.Settings.Recovered != "" {
		k.send(EvNotice, NoticeEvent{Level: "warning", Code: "SETTINGS_RESET", Message: "Settings were damaged and have been reset. The old file was kept."})
	}
	if w := k.Settings.Get().WipePending; w != "" {
		k.step("wipe", 20, "Finishing a remote wipe")
		k.finishWipe(ctx, w)
	}
	k.step("unlock", 30, "Checking sign-in")
	out, err := k.Auth.Startup(ctx)
	if err != nil {
		k.Log.Error("startup sign-in check failed", "err", err)
		if errors.Is(err, auth.ErrSecureStorage) {
			k.send(EvNotice, NoticeEvent{Level: "error", Code: string(apperr.SecureStorageUnavailable), Message: apperr.Messages[apperr.SecureStorageUnavailable]})
		}
	}
	if err := k.Advance(ctx, out); err != nil {
		k.Log.Error("startup did not finish", "err", err)
	}
}

// Advance moves the app to the state an auth step produced: READY and
// READY_OFFLINE open the user's database; every other state waits for the
// user. No database is ever opened without a verified session.
func (k *Kernel) Advance(ctx context.Context, out auth.Outcome) error {
	switch out.State {
	case auth.StateReady, auth.StateReadyOffline:
		return k.openAuthenticated(ctx, out)
	case "":
		out.State = auth.StateLoginRequired
	}
	if out.State == auth.StateLoginRequired {
		k.CloseUser()
	}
	k.step("ready", 100, "Waiting for sign-in")
	ev := AuthStateEvent{State: out.State, Reason: out.Reason}
	if out.UserID != "" {
		uid := out.UserID
		ev.User = &uid
	}
	if gi := k.Auth.GrantInfo(); gi.OfflineUntil != "" && out.State != auth.StateLoginRequired {
		ev.OfflineUntil = &gi.OfflineUntil
	}
	k.setAuth(ev)
	return nil
}

// openAuthenticated opens (or keeps) the signed-in user's database.
func (k *Kernel) openAuthenticated(ctx context.Context, out auth.Outcome) error {
	sess := core.Session{UserID: out.UserID, ServerDeviceID: k.Auth.ServerDeviceID(), Roles: k.Auth.Roles()}
	if u, err := k.User(); err == nil && u.UserID == out.UserID {
		k.mu.Lock()
		u.Session = sess
		k.mu.Unlock()
	} else {
		k.CloseUser()
		if err := k.OpenUser(ctx, out.UserID, sess); err != nil {
			return err
		}
	}
	k.saveProfile(ctx)
	k.publishReady()
	return nil
}

// publishReady emits READY (online) or READY_OFFLINE with the grant window.
func (k *Kernel) publishReady() {
	u, err := k.User()
	if err != nil {
		return
	}
	state := StateReadyOffline
	if k.Auth.Online() {
		state = StateReady
	}
	uid := u.UserID
	ev := AuthStateEvent{State: state, User: &uid}
	if until := k.Auth.GrantInfo().OfflineUntil; until != "" {
		ev.OfflineUntil = &until
	}
	k.setAuth(ev)
	k.NudgeSync()
}

// saveProfile stores the server's user payload in local_user (no secrets).
func (k *Kernel) saveProfile(ctx context.Context) {
	p := k.Auth.Profile()
	u, err := k.User()
	if p == nil || err != nil || p.ID != u.UserID {
		return
	}
	roles, _ := json.Marshal(p.Roles)
	perms, _ := json.Marshal(append([]string{}, p.Permissions...))
	now := time.Now().UTC().Format(time.RFC3339)
	err = u.DB.Write(ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO local_user (id, phone, username, name, roles, permissions, two_factor_enabled, must_change_password, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET phone = excluded.phone, username = excluded.username, name = excluded.name, roles = excluded.roles,
			permissions = excluded.permissions, two_factor_enabled = excluded.two_factor_enabled,
			must_change_password = excluded.must_change_password, updated_at = excluded.updated_at`,
			p.ID, p.Phone, p.Username, p.Name, string(roles), string(perms), b2i(p.TwoFactorEnabled), b2i(p.MustChangePassword), now)
		return err
	})
	if err != nil {
		k.Log.Warn("profile not saved", "err", err)
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// OpenUser opens and health-checks a user's database (Section 5.5), then
// starts its workers. Recovery states stop here without creating anything.
func (k *Kernel) OpenUser(ctx context.Context, userID string, sess core.Session) error {
	if err := k.Paths.EnsureUser(userID); err != nil {
		return apperr.From(err)
	}
	dbPath, _ := k.Paths.UserDB(userID)
	backups, _ := k.Paths.Backups(userID)
	k.step("database", 40, "Opening local data")
	k.setHealth("checking", "")

	// 5.5.1 a missing database with backups goes to recovery, never silently fresh.
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		if list, _ := store.ListBackups(backups); len(list) > 0 {
			k.setHealth("corrupt", "The local data file is missing, but backups exist.")
			k.setAuth(AuthStateEvent{State: StateRecovery, User: &userID, Reason: "database_missing"})
			k.recoveryLog(userID, "database_missing", map[string]any{"backups": len(list)})
			return apperr.New(apperr.DBCorrupt)
		}
	}
	db, err := store.Open(ctx, dbPath, store.Options{})
	if err != nil {
		return k.failOpen(userID, err)
	}
	// 5.5.3 quick_check every start; full check after an unclean exit or weekly.
	full := db.UncleanExit() || k.fullCheckDue(db)
	k.step("integrity", 55, "Checking local data")
	if err := checkIntegrity(ctx, db, full); err != nil {
		_ = db.CloseAbruptly()
		return k.failOpen(userID, err)
	}
	k.step("migrate", 70, "Updating local data")
	err = db.Migrate(ctx, store.MigrateOptions{AppVersion: Version, BeforeMigrate: func(ctx context.Context, from, to int) error {
		k.setHealth("migrating", fmt.Sprintf("Updating from version %d to %d", from, to))
		_, err := db.Backup(ctx, backups, store.BackupOptions{Kind: store.BackupPreMigration, AppVersion: Version, Now: time.Now(), FreeSpace: platform.FreeSpace})
		return err
	}})
	if err != nil {
		if errors.Is(err, store.ErrNewerSchema) {
			k.send(EvNotice, NoticeEvent{Level: "error", Code: "NEWER_SCHEMA", Message: "This data was saved by a newer version of the app. It is open read-only."})
		} else {
			_ = db.CloseAbruptly()
			return k.failOpen(userID, err)
		}
	}
	if full {
		_ = db.Write(ctx, func(tx store.Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO app_settings (key, value, updated_at) VALUES ('last_full_integrity_at', ?, ?)
				ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
				jsonString(time.Now().UTC().Format(time.RFC3339)), time.Now().UTC().Format(time.RFC3339))
			return err
		})
	}
	// 5.5.5 outbox sanity: in_flight mutations without a batch go back to pending.
	_ = db.Write(ctx, func(tx store.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE outbox SET status = 'pending' WHERE status = 'in_flight'
			AND (batch_id IS NULL OR batch_id NOT IN (SELECT batch_id FROM push_batches WHERE status = 'in_flight'))`)
		if err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				k.Log.Warn("orphaned in-flight mutations reset", "count", n)
			}
		}
		return err
	})

	var rolesJSON sql.NullString
	_ = db.Reader().QueryRowContext(ctx, "SELECT roles FROM local_user WHERE id = ?", userID).Scan(&rolesJSON)
	if rolesJSON.Valid && len(sess.Roles) == 0 {
		var roles []string
		if json.Unmarshal([]byte(rolesJSON.String), &roles) == nil && len(roles) > 0 {
			sess.Roles = roles
		}
	}
	u := &UserSession{UserID: userID, DB: db, Session: sess, Q: query.Queries{DB: db}}
	u.coalescer = NewCoalescer(EmitterFunc(k.send), k.Cfg.DataChangedCoalesce)
	u.Env = core.NewEnv(db, func() (core.Session, error) {
		k.mu.RLock()
		defer k.mu.RUnlock()
		if k.user == nil {
			return core.Session{}, apperr.New(apperr.NotReady)
		}
		return k.user.Session, nil
	})
	u.nudge = make(chan struct{}, 1)
	u.Env.OnCommit = func(c []core.Change) {
		u.coalescer.Add(c)
		select {
		case u.nudge <- struct{}{}:
		default:
		}
	}
	u.Sync = k.newSyncEngine(u)
	db.SetOnCorrupt(func(err error) {
		k.Log.Error("database corruption detected", "err", err)
		k.recoveryLog(userID, "corruption_detected", map[string]any{"error": err.Error()})
		k.setHealth("corrupt", "The local data file is damaged.")
	})
	u.sup = NewSupervisor(k.Log)
	k.mu.Lock()
	k.user = u
	k.mu.Unlock()
	u.sup.Start(context.Background(), k.workers(u)...)
	if n, err := core.RecalcAll(ctx, u.Env); err == nil && n > 0 {
		k.Log.Info("recalculated innings for the active formula set", "count", n)
	}
	k.setHealth("ok", "")
	k.step("ready", 100, "Ready")
	return nil
}

func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }

func (k *Kernel) fullCheckDue(db *store.DB) bool {
	var v sql.NullString
	_ = db.Reader().QueryRow(`SELECT json_extract(value, '$') FROM app_settings WHERE key = 'last_full_integrity_at'`).Scan(&v)
	if !v.Valid {
		return true
	}
	t, err := time.Parse(time.RFC3339, v.String)
	return err != nil || time.Since(t) > k.Cfg.FullIntegrityEvery
}

func checkIntegrity(ctx context.Context, db *store.DB, full bool) error {
	p := "PRAGMA quick_check"
	if full {
		p = "PRAGMA integrity_check"
	}
	var res string
	if err := db.Reader().QueryRowContext(ctx, p).Scan(&res); err != nil {
		return err
	}
	if res != "ok" {
		return &store.Error{Kind: store.KindCorrupt, Err: errors.New(res)}
	}
	return nil
}

func (k *Kernel) failOpen(userID string, err error) error {
	k.Log.Error("database open failed", "err", err)
	if store.IsCorrupt(err) || errors.Is(err, store.ErrConfigInvalid) || errors.Is(err, store.ErrBackupRequired) || errors.Is(err, store.ErrChecksumMismatch) {
		k.recoveryLog(userID, "open_failed", map[string]any{"error": err.Error()})
		k.setHealth("corrupt", "The local data file cannot be opened safely.")
		k.setAuth(AuthStateEvent{State: StateRecovery, User: &userID, Reason: "database_unusable"})
	}
	return apperr.From(err)
}

// recoveryLog appends to recovery.log, outside the database.
func (k *Kernel) recoveryLog(userID, kind string, details map[string]any) {
	p, err := k.Paths.RecoveryLog(userID)
	if err != nil {
		return
	}
	b, _ := json.Marshal(map[string]any{"at": time.Now().UTC().Format(time.RFC3339Nano), "kind": kind, "details": details})
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Sync()
	_ = f.Close()
}

// workers returns the per-user background workers.
func (k *Kernel) workers(u *UserSession) []Worker {
	backups, _ := k.Paths.Backups(u.UserID)
	var lastSeq int64 = -1
	return []Worker{
		k.authWorker(),
		k.syncWorker(u),
		{Name: "checkpoint", Run: Every(k.Cfg.CheckpointInterval, func(ctx context.Context) error {
			if err := u.DB.Checkpoint(ctx, "PASSIVE"); err != nil {
				k.Log.Warn("checkpoint failed", "err", err)
			}
			return nil
		})},
		{Name: "backup", Run: Every(k.Cfg.BackupCheckInterval, func(ctx context.Context) error {
			var seq int64
			_ = u.DB.Reader().QueryRowContext(ctx, "SELECT coalesce(max(seq), 0) + (SELECT count(*) FROM local_revisions) FROM outbox").Scan(&seq)
			changed := lastSeq >= 0 && seq != lastSeq
			list, _ := store.ListBackups(backups)
			for _, kind := range store.Due(time.Now(), list, changed || len(list) == 0) {
				if _, err := u.DB.Backup(ctx, backups, store.BackupOptions{Kind: kind, AppVersion: Version, Now: time.Now(), FreeSpace: platform.FreeSpace}); err != nil {
					k.Log.Warn("scheduled backup skipped", "kind", kind, "err", err)
					if errors.Is(err, store.ErrLowDisk) {
						k.send(EvNotice, NoticeEvent{Level: "warning", Code: "LOW_DISK", Message: "Not enough disk space for a backup. Free some space."})
					}
				}
			}
			lastSeq = seq
			if _, err := store.Prune(backups); err != nil {
				k.Log.Warn("backup pruning failed", "err", err)
			}
			return nil
		})},
	}
}

// CloseUser stops workers and closes the database cleanly.
func (k *Kernel) CloseUser() {
	k.mu.Lock()
	u := k.user
	k.user = nil
	k.mu.Unlock()
	if u == nil {
		return
	}
	u.sup.Stop(k.Cfg.ShutdownWait)
	u.coalescer.Close()
	if err := u.DB.Close(); err != nil {
		k.Log.Error("database close", "err", err)
	}
}

// Shutdown is the clean shutdown path (window close, log-off, shutdown):
// stop accepting work, wait for workers, checkpoint, close, flush.
func (k *Kernel) Shutdown() {
	k.mu.Lock()
	if k.closing {
		k.mu.Unlock()
		return
	}
	k.closing = true
	k.mu.Unlock()
	k.CloseUser()
	k.Log.Info("clean shutdown")
}

// LogsDir is the log folder (for "Open logs folder").
func (k *Kernel) LogsDir() string { return filepath.Clean(k.Paths.Logs()) }
