package app

import (
	"sort"
	"sync"
	"time"

	"github.com/upca/cricketsummary/internal/core"
)

// Event names (Section 10.3). Events are hints: the UI re-reads via bindings.
const (
	EvStartup        = "app:startup"
	EvAuthState      = "auth:state"
	EvDBHealth       = "db:health"
	EvSyncState      = "sync:state"
	EvSyncSnapshot   = "sync:snapshot"
	EvDataChanged    = "data:changed"
	EvNotice         = "notice"
	EvUpdateRequired = "app:update_required"
)

// Emitter sends an event to the UI.
type Emitter interface {
	Emit(name string, data any)
}

// EmitterFunc adapts a function.
type EmitterFunc func(name string, data any)

// Emit implements Emitter.
func (f EmitterFunc) Emit(name string, data any) { f(name, data) }

// StartupEvent is app:startup.
type StartupEvent struct {
	Step     string `json:"step"`
	Progress int    `json:"progress"` // 0–100
	Message  string `json:"message"`
}

// AuthStateEvent is auth:state.
type AuthStateEvent struct {
	State        string  `json:"state"`
	User         *string `json:"user,omitempty"`
	Reason       string  `json:"reason,omitempty"`
	OfflineUntil *string `json:"offline_until,omitempty"`
}

// DBHealthEvent is db:health.
type DBHealthEvent struct {
	State  string `json:"state"` // ok | checking | corrupt | migrating | recovering
	Detail string `json:"detail"`
}

// NoticeEvent is notice.
type NoticeEvent struct {
	Level   string `json:"level"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Ref     string `json:"ref,omitempty"`
}

// Coalescer merges data:changed hints and emits at most one batch per
// window (100 ms), so 1,000 rapid commits never flood the UI (D10.T2.S3).
type Coalescer struct {
	emit   Emitter
	window time.Duration
	mu     sync.Mutex
	byType map[string]map[string]bool
	roots  map[string]map[string]bool
	timer  *time.Timer
	closed bool
}

// NewCoalescer returns a coalescer emitting on e.
func NewCoalescer(e Emitter, window time.Duration) *Coalescer {
	return &Coalescer{emit: e, window: window, byType: map[string]map[string]bool{}, roots: map[string]map[string]bool{}}
}

// Add queues changes.
func (c *Coalescer) Add(changes []core.Change) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	for _, ch := range changes {
		if c.byType[ch.ResourceType] == nil {
			c.byType[ch.ResourceType], c.roots[ch.ResourceType] = map[string]bool{}, map[string]bool{}
		}
		for _, id := range ch.IDs {
			c.byType[ch.ResourceType][id] = true
		}
		if ch.RootID != "" {
			c.roots[ch.ResourceType][ch.RootID] = true
		}
	}
	if c.timer == nil {
		c.timer = time.AfterFunc(c.window, c.flush)
	}
}

func (c *Coalescer) flush() {
	c.mu.Lock()
	byType, roots := c.byType, c.roots
	c.byType, c.roots, c.timer = map[string]map[string]bool{}, map[string]map[string]bool{}, nil
	c.mu.Unlock()
	types := make([]string, 0, len(byType))
	for t := range byType {
		types = append(types, t)
	}
	sort.Strings(types)
	for _, t := range types {
		ev := core.Change{ResourceType: t, IDs: keys(byType[t])}
		if r := keys(roots[t]); len(r) == 1 {
			ev.RootID = r[0]
		}
		c.emit.Emit(EvDataChanged, ev)
	}
}

// Close stops future emits (pending ones are dropped: events are hints).
func (c *Coalescer) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
