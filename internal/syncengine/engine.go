// Package syncengine is the client side of BE's sync protocol (desktop §7):
// snapshot once, then push before pull, pull until done, apply each page
// with its cursor in one transaction, then ack. Any step can be cut off and
// run again; nothing is lost or applied twice.
//
// Owner decision (DECISIONS.md, 2026-12-11): BE push accepts the LWW types
// (masters, players, teams, rosters) but not section-row creates or squads,
// so the match aggregate is flushed through BE's REST endpoints in a fixed
// order while this device holds the match lock (matchflush.go).
package syncengine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/store"
)

// Config wires an Engine to one open user database.
type Config struct {
	DB      *store.DB
	API     *apiclient.Client
	UserID  string
	Session func() core.Session
	Log     *slog.Logger
	// Emit sends sync:state, sync:snapshot and notice events.
	Emit func(name string, data any)
	// OnChange reports committed rows (data:changed).
	OnChange func([]core.Change)
	// SetOnline records connectivity; SetUpgrade records a 426.
	SetOnline  func(bool)
	SetUpgrade func(string)
	// OnGrant receives grants carried in response bodies (sync/status).
	OnGrant func(string)

	SchemaVersion, PushMax, PushMaxBytes, PullLimit, SnapshotLimit int
}

// Engine runs one sync cycle at a time.
type Engine struct {
	cfg        Config
	staleFlush bool // a match flush waits for the next pull (cycle goroutine only)
	// referenceAt is when a cycle last compared the reference lists (cycle goroutine only).
	referenceAt time.Time
	run         sync.Mutex
	mu          sync.Mutex
	state       string // syncing while a cycle runs
	failed      bool
	cycles      int
	upgrade     string
	offline     bool
	needStatus  bool
}

// New builds an engine.
func New(cfg Config) *Engine {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Emit == nil {
		cfg.Emit = func(string, any) {}
	}
	if cfg.PushMax <= 0 {
		cfg.PushMax = 200
	}
	if cfg.PushMaxBytes <= 0 {
		cfg.PushMaxBytes = 2 << 20
	}
	if cfg.PullLimit <= 0 {
		cfg.PullLimit = 500
	}
	if cfg.SnapshotLimit <= 0 {
		cfg.SnapshotLimit = 1000
	}
	if cfg.SchemaVersion <= 0 {
		cfg.SchemaVersion = 1
	}
	return &Engine{cfg: cfg}
}

// ErrBusy means a cycle is already running ("Sync now" is then ignored).
var ErrBusy = errors.New("sync already running")

var (
	errCursorExpired   = errors.New("CURSOR_EXPIRED")
	errSnapshotExpired = errors.New("SNAPSHOT_EXPIRED")
)

// Cycle runs one full sync cycle (desktop §7.1).
func (e *Engine) Cycle(ctx context.Context) error {
	if !e.run.TryLock() {
		return ErrBusy
	}
	defer e.run.Unlock()
	e.setRunning(true)
	err := e.cycle(ctx)
	e.setRunning(false)
	e.finish(ctx, err)
	return err
}

func (e *Engine) cycle(ctx context.Context) error {
	if err := e.prepare(ctx); err != nil {
		return err
	}
	if err := e.snapshotIfNeeded(ctx); err != nil {
		return err
	}
	for attempt := 0; attempt < 2; attempt++ {
		// An upload the server cannot take must not stop downloads, or one bad
		// match would keep new zones, teams and players away for good. Unsent
		// changes are safe: pulled rows are rebased around them.
		upErr := e.upload(ctx)
		if upErr != nil && !canStillPull(upErr) {
			return upErr
		}
		err := e.pullAll(ctx)
		if upErr != nil {
			if err == nil {
				e.refreshReferenceIfDue(ctx)
				e.ack(ctx)
			}
			return upErr // still reported; the next cycle sends it again
		}
		if errors.Is(err, errCursorExpired) {
			// Push is done; start over with a fresh snapshot (§7.5).
			if err := e.resetSnapshot(ctx); err != nil {
				return err
			}
			if err := e.snapshotIfNeeded(ctx); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if e.staleFlush && attempt == 0 {
			// A match flush waited for this pull; send it now, rebased.
			e.staleFlush = false
			continue
		}
		break
	}
	e.refreshReferenceIfDue(ctx)
	e.ack(ctx)
	e.mu.Lock()
	e.cycles++
	wantStatus := e.cycles%5 == 1 || e.needStatus
	e.needStatus = false
	e.mu.Unlock()
	if wantStatus {
		e.status(ctx)
	}
	return nil
}

// upload sends everything waiting: records first, then matches.
func (e *Engine) upload(ctx context.Context) error {
	if err := e.pushAll(ctx); err != nil {
		return err
	}
	return e.flushMatches(ctx)
}

// canStillPull reports whether a failed upload says nothing about the
// connection, the session, the app version or the request rate.
func canStillPull(err error) bool {
	ae := apiclient.AsAPI(err)
	return ae != nil && ae.Status != 401 && ae.Status != 429 && ae.Code != "CLIENT_UPGRADE_REQUIRED"
}

func (e *Engine) prepare(ctx context.Context) error {
	return meta.load(ctx, e.cfg.DB.Reader())
}

func (e *Engine) setRunning(v bool) {
	e.mu.Lock()
	if v {
		e.state = "syncing"
	} else {
		e.state = ""
	}
	e.mu.Unlock()
	e.Emit(ctx0)
}

var ctx0 = context.Background()

// finish records the cycle result and failure rows.
func (e *Engine) finish(ctx context.Context, err error) {
	now := time.Now().UTC().Format(time.RFC3339)
	e.mu.Lock()
	e.failed = err != nil && !apiclient.IsNetwork(err)
	e.offline = apiclient.IsNetwork(err)
	e.mu.Unlock()
	if e.cfg.SetOnline != nil && err == nil {
		e.cfg.SetOnline(true)
	}
	if apiclient.IsNetwork(err) && e.cfg.SetOnline != nil {
		e.cfg.SetOnline(false)
	}
	if ae := apiclient.AsAPI(err); ae != nil && ae.Code == "CLIENT_UPGRADE_REQUIRED" {
		e.mu.Lock()
		e.upgrade = ae.Message
		e.mu.Unlock()
		if e.cfg.SetUpgrade != nil {
			e.cfg.SetUpgrade(ae.Message)
		}
		e.cfg.Emit("app:update_required", map[string]any{"message": ae.Message})
	}
	werr := e.cfg.DB.Write(ctx, func(tx store.Tx) error {
		if err == nil {
			_, err := tx.ExecContext(ctx, `UPDATE sync_state SET last_success_at = ?, consecutive_failures = 0, last_error_code = NULL WHERE id = 1`, now)
			return err
		}
		code, status, msg, retry := failureOf(err)
		if _, err := tx.ExecContext(ctx, `UPDATE sync_state SET last_error_code = ?, last_error_at = ?, consecutive_failures = consecutive_failures + 1 WHERE id = 1`, code, now); err != nil {
			return err
		}
		if !apiclient.IsNetwork(err) {
			_, err := tx.ExecContext(ctx, `INSERT INTO sync_failures (occurred_at, phase, http_status, error_code, message, retryable) VALUES (?, ?, ?, ?, ?, ?)`,
				now, phaseOf(err), status, code, msg, b2i(retry))
			return err
		}
		return nil
	})
	if werr != nil {
		e.cfg.Log.Warn("sync result not recorded", "err", werr)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		e.cfg.Log.Info("sync cycle ended", "err", err.Error())
	}
	e.Emit(ctx)
}

// phaseErr tags an error with the protocol phase that produced it.
type phaseErr struct {
	phase string
	err   error
}

func (p *phaseErr) Error() string { return p.phase + ": " + p.err.Error() }
func (p *phaseErr) Unwrap() error { return p.err }

func inPhase(phase string, err error) error {
	if err == nil {
		return nil
	}
	return &phaseErr{phase: phase, err: err}
}

func phaseOf(err error) string {
	var p *phaseErr
	if errors.As(err, &p) {
		return p.phase
	}
	return "push"
}

func failureOf(err error) (code string, status any, msg string, retry bool) {
	if ae := apiclient.AsAPI(err); ae != nil {
		return ae.Code, ae.Status, ae.Message, ae.Status >= 500 || ae.Status == 429
	}
	if apiclient.IsNetwork(err) {
		return "NETWORK", nil, "The server could not be reached.", true
	}
	return "INTERNAL", nil, err.Error(), true
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// commit runs fn in one write transaction and emits data changes after it.
func (e *Engine) commit(ctx context.Context, fn func(a *applier) error) error {
	var a *applier
	sess := e.cfg.Session()
	err := e.cfg.DB.Write(ctx, func(tx store.Tx) error {
		a = newApplier(ctx, tx, e.cfg.UserID, sess.SuperAdmin())
		return fn(a)
	})
	if err != nil {
		return err
	}
	e.changed(a)
	return nil
}

func (e *Engine) changed(a *applier) {
	if a == nil || e.cfg.OnChange == nil || len(a.changed) == 0 {
		return
	}
	out := make([]core.Change, 0, len(a.changed))
	for t, ids := range a.changed {
		c := core.Change{ResourceType: t}
		for id := range ids {
			c.IDs = append(c.IDs, id)
		}
		out = append(out, c)
	}
	e.cfg.OnChange(out)
	for _, n := range a.notices {
		e.cfg.Emit("notice", map[string]any{"level": "warning", "code": "RECORD_DELETED", "message": "A record you changed was deleted on the server.", "ref": n})
	}
}

// ── ack and status (§7.6) ───────────────────────────────────────────────

func (e *Engine) ack(ctx context.Context) {
	var pulled, acked int64
	if err := e.cfg.DB.Reader().QueryRowContext(ctx, "SELECT last_pulled_seq, last_acked_seq FROM sync_state WHERE id = 1").Scan(&pulled, &acked); err != nil {
		return
	}
	if pulled <= acked {
		return
	}
	if err := e.cfg.API.Ack(ctx, pulled); err != nil {
		e.cfg.Log.Info("ack failed; repeated next cycle", "err", err.Error())
		return
	}
	_ = e.cfg.DB.Write(ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE sync_state SET last_acked_seq = ? WHERE id = 1 AND last_acked_seq < ?", pulled, pulled)
		return err
	})
}

func (e *Engine) status(ctx context.Context) {
	st, err := e.cfg.API.SyncStatus(ctx)
	if err != nil {
		return
	}
	if st.OfflineGrant != "" && e.cfg.OnGrant != nil {
		e.cfg.OnGrant(st.OfflineGrant)
	}
	_ = e.cfg.DB.Write(ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE sync_state SET server_seq_seen = max(server_seq_seen, ?), oldest_retained_seq = ? WHERE id = 1",
			st.ServerSeq, st.OldestRetainedSeq)
		return err
	})
}

// ── sync:state (§7.8) ───────────────────────────────────────────────────

// State is the sync:state payload.
type State struct {
	State            string            `json:"state"`
	PendingCount     int               `json:"pending_count"`
	FailedCount      int               `json:"failed_count"`
	ReviewCount      int               `json:"review_count"`
	LastSuccessAt    *string           `json:"last_success_at"`
	Lag              int64             `json:"lag"`
	SnapshotProgress *SnapshotProgress `json:"snapshot_progress,omitempty"`
	LastErrorCode    *string           `json:"last_error_code,omitempty"`
	UpgradeMessage   string            `json:"upgrade_message,omitempty"`
	// Diagnostics for the Sync & data page: what is still waiting, by kind,
	// what this account can actually see, and when push/pull last ran.
	PendingByResource map[string]int `json:"pending_by_resource"`
	VisibleCounts     map[string]int `json:"visible_counts"`
	LastPushAt        *string        `json:"last_push_at"`
	LastPullAt        *string        `json:"last_pull_at"`
	LastPulledSeq     int64          `json:"last_pulled_seq"`
	SnapshotStatus    string         `json:"snapshot_status"`
	RecentFailures    []FailureItem  `json:"recent_failures"`
}

// FailureItem is one recent transport-level sync failure (sync_failures).
type FailureItem struct {
	OccurredAt string `json:"occurred_at"`
	Phase      string `json:"phase"`
	HTTPStatus int    `json:"http_status"`
	ErrorCode  string `json:"error_code"`
	Message    string `json:"message"`
	Retryable  bool   `json:"retryable"`
}

// visibleTables are the scoped roots counted for "visible on this device".
var visibleTables = []string{"tournaments", "teams", "players", "matches", "grounds", "umpires", "referees", "scorers"}

// Status computes the current sync state from the outbox and sync_state.
func (e *Engine) Status(ctx context.Context) (State, error) {
	var s State
	r := e.cfg.DB.Reader()
	err := r.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM outbox WHERE status IN ('pending', 'in_flight', 'deferred')),
		(SELECT count(*) FROM outbox WHERE status = 'rejected'),
		(SELECT count(*) FROM outbox WHERE status = 'conflict_queued') + (SELECT count(*) FROM sync_conflicts WHERE status = 'pending'),
		last_success_at, max(0, server_seq_seen - last_pulled_seq), last_error_code
		FROM sync_state WHERE id = 1`).Scan(&s.PendingCount, &s.FailedCount, &s.ReviewCount, &s.LastSuccessAt, &s.Lag, &s.LastErrorCode)
	if err != nil {
		return s, err
	}
	s.SnapshotProgress = e.snapshotProgress(ctx)
	s.PendingByResource = map[string]int{}
	s.VisibleCounts = map[string]int{}
	s.RecentFailures = []FailureItem{}
	var lastPush, lastPull, snapStatus sql.NullString
	var lastPulled int64
	if err := r.QueryRowContext(ctx, "SELECT last_push_at, last_pull_at, last_pulled_seq, snapshot_status FROM sync_state WHERE id = 1").Scan(&lastPush, &lastPull, &lastPulled, &snapStatus); err == nil {
		s.LastPulledSeq, s.SnapshotStatus = lastPulled, snapStatus.String
		if lastPush.Valid {
			v := lastPush.String
			s.LastPushAt = &v
		}
		if lastPull.Valid {
			v := lastPull.String
			s.LastPullAt = &v
		}
	}
	if rows, err := r.QueryContext(ctx, "SELECT resource_type, count(*) FROM outbox WHERE status IN ('pending', 'in_flight', 'deferred') GROUP BY resource_type"); err == nil {
		defer rows.Close()
		for rows.Next() {
			var res string
			var n int
			if err := rows.Scan(&res, &n); err == nil {
				s.PendingByResource[res] = n
			}
		}
		_ = rows.Err()
	}
	for _, t := range visibleTables {
		var n int
		if err := r.QueryRowContext(ctx, "SELECT count(*) FROM "+t+" WHERE deleted_at IS NULL AND l_is_stub = 0").Scan(&n); err == nil {
			s.VisibleCounts[t] = n
		}
	}
	if rows, err := r.QueryContext(ctx, "SELECT occurred_at, phase, http_status, error_code, message, retryable FROM sync_failures ORDER BY occurred_at DESC LIMIT 5"); err == nil {
		defer rows.Close()
		for rows.Next() {
			var f FailureItem
			var retry int
			if err := rows.Scan(&f.OccurredAt, &f.Phase, &f.HTTPStatus, &f.ErrorCode, &f.Message, &retry); err == nil {
				f.Retryable = retry != 0
				s.RecentFailures = append(s.RecentFailures, f)
			}
		}
		_ = rows.Err()
	}
	e.mu.Lock()
	running, failed, upgrade, offline := e.state == "syncing", e.failed, e.upgrade, e.offline
	e.mu.Unlock()
	s.UpgradeMessage = upgrade
	switch {
	case upgrade != "":
		s.State = "upgrade_required"
	case offline:
		s.State = "offline"
	case running:
		s.State = "syncing"
	case failed:
		s.State = "failed"
	case s.ReviewCount > 0 || s.FailedCount > 0:
		s.State = "conflict"
	case s.PendingCount > 0:
		s.State = "pending"
	default:
		s.State = "synced"
	}
	return s, nil
}

// SetOffline marks the engine offline (connectivity monitor).
func (e *Engine) SetOffline(v bool) {
	e.mu.Lock()
	changed := e.offline != v
	e.offline = v
	e.mu.Unlock()
	if changed {
		e.Emit(context.Background())
	}
}

// Emit publishes sync:state.
func (e *Engine) Emit(ctx context.Context) {
	s, err := e.Status(ctx)
	if err != nil {
		return
	}
	e.cfg.Emit("sync:state", s)
}

// SnapshotDone reports whether the initial download finished.
func (e *Engine) SnapshotDone(ctx context.Context) bool {
	var st string
	_ = e.cfg.DB.Reader().QueryRowContext(ctx, "SELECT snapshot_status FROM sync_state WHERE id = 1").Scan(&st)
	return st == "complete"
}

func nullStr(s sql.NullString) any {
	if !s.Valid {
		return nil
	}
	return s.String
}

func errf(format string, a ...any) error { return fmt.Errorf("syncengine: "+format, a...) }
