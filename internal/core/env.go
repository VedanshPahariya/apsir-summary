package core

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/clock"
	"github.com/upca/cricketsummary/internal/store"
)

// Session is the signed-in user as commands see it. It never carries a secret.
type Session struct {
	UserID         string
	ServerDeviceID string // this device's server id (from login); "" before the first login
	Roles          []string
}

// SuperAdmin reports the super_admin role.
func (s Session) SuperAdmin() bool { return slices.Contains(s.Roles, "super_admin") }

// Change is the data:changed hint emitted after a commit.
type Change struct {
	ResourceType string   `json:"resource_type"`
	IDs          []string `json:"ids"`
	RootID       string   `json:"root_id,omitempty"`
}

// Env is everything commands need. One Env per open user database.
type Env struct {
	DB      *store.DB
	Clock   clock.Clock
	NewID   func() string
	Session func() (Session, error)
	// OnCommit runs after a successful commit (events, sync nudge).
	OnCommit func([]Change)
	// FailAfter is a test hook: when it returns an error for a step name the
	// command fails there, proving nothing is left behind (D7.T1.S1).
	FailAfter func(step string) error

	mu             sync.Mutex
	reviewConfirms map[string]bool // match id -> confirmed this session
}

// NewEnv builds an Env with UUIDv7 ids and the real clock unless overridden.
func NewEnv(db *store.DB, session func() (Session, error)) *Env {
	return &Env{
		DB:      db,
		Clock:   clock.Real{},
		NewID:   func() string { return uuid.Must(uuid.NewV7()).String() },
		Session: session,
	}
}

// ConfirmReview records that the user accepted review mode for a match in
// this session (Section 6.4).
func (e *Env) ConfirmReview(matchID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.reviewConfirms == nil {
		e.reviewConfirms = map[string]bool{}
	}
	e.reviewConfirms[matchID] = true
}

func (e *Env) reviewConfirmed(matchID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.reviewConfirms[matchID]
}

// ts formats a timestamp as ISO 8601 UTC with microseconds and Z.
func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000Z") }

// ErrNotReady is returned before the first snapshot completes.
var errNotReady = apperr.New(apperr.NotReady)

// Exec runs one command in one transaction (Section 6.1). It returns nil only
// after COMMIT; then it emits changes.
func (e *Env) Exec(ctx context.Context, fn func(w *Writer) error) error {
	sess, err := e.Session()
	if err != nil {
		return err
	}
	var w *Writer
	err = e.DB.Write(ctx, func(tx store.Tx) error {
		w = newWriter(ctx, tx, e, sess)
		if err := w.ready(); err != nil {
			return err
		}
		if err := fn(w); err != nil {
			return err
		}
		return w.finish()
	})
	if err != nil {
		return err
	}
	if e.OnCommit != nil && w != nil {
		e.OnCommit(w.changeList())
	}
	return nil
}

func (e *Env) step(name string) error {
	if e.FailAfter == nil {
		return nil
	}
	if err := e.FailAfter(name); err != nil {
		return err
	}
	return nil
}

// errInjected marks a test-injected failure.
var errInjected = errors.New("injected failure")
