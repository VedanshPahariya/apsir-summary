// Package clock provides trusted time (Section 3.7, DA10): the last server
// time plus a persisted wall-clock high-water mark, so rolling the Windows
// clock back cannot extend offline access.
package clock

import (
	"errors"
	"sync"
	"time"
)

// Defaults from Section 2.5.
const (
	RollbackTolerance = 5 * time.Minute
	SkewWarning       = 2 * time.Minute
)

// ErrClockRollback means the wall clock is behind the high-water mark by more
// than the tolerance; offline access is refused until the app reconnects.
var ErrClockRollback = errors.New("the computer clock was moved back")

// Clock is the wall-clock source. Real and fake clocks implement it.
type Clock interface {
	Now() time.Time
}

// Real is the system clock.
type Real struct{}

// Now implements Clock.
func (Real) Now() time.Time { return time.Now() }

// Fake is a settable clock for tests.
type Fake struct {
	mu sync.Mutex
	t  time.Time
}

// NewFake returns a fake clock at t.
func NewFake(t time.Time) *Fake { return &Fake{t: t} }

// Now implements Clock.
func (f *Fake) Now() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.t }

// Set moves the clock to t (backwards allowed: that is the point).
func (f *Fake) Set(t time.Time) { f.mu.Lock(); f.t = t; f.mu.Unlock() }

// Advance moves the clock forward by d.
func (f *Fake) Advance(d time.Duration) { f.mu.Lock(); f.t = f.t.Add(d); f.mu.Unlock() }

// State is persisted in the time guard secret (Section 3.1) after every change.
type State struct {
	LastServerTime time.Time     `json:"last_server_time"`
	LastServerWall time.Time     `json:"last_server_wall"`
	HighWater      time.Time     `json:"high_water"`
	Skew           time.Duration `json:"skew"` // server − wall at the last observation
}

// Guard computes trusted time. Persist is called with every new state.
type Guard struct {
	mu      sync.Mutex
	clk     Clock
	st      State
	persist func(State) error
}

// NewGuard restores a guard from its persisted state.
func NewGuard(clk Clock, st State, persist func(State) error) *Guard {
	return &Guard{clk: clk, st: st, persist: persist}
}

// State returns a copy of the current state.
func (g *Guard) State() State { g.mu.Lock(); defer g.mu.Unlock(); return g.st }

func (g *Guard) save() error {
	if g.persist == nil {
		return nil
	}
	return g.persist(g.st)
}

// ObserveServer records a server time from meta.server_time (or the Date
// header) and raises the high-water mark to it.
func (g *Guard) ObserveServer(server time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	wall := g.clk.Now()
	g.st.LastServerTime, g.st.LastServerWall = server.UTC(), wall.UTC()
	g.st.Skew = server.Sub(wall)
	if server.After(g.st.HighWater) {
		g.st.HighWater = server.UTC()
	}
	if wall.After(g.st.HighWater) {
		g.st.HighWater = wall.UTC()
	}
	return g.save()
}

// Tick raises the high-water mark to wall now; run every minute and at
// shutdown. It never lowers the mark.
func (g *Guard) Tick() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if now := g.clk.Now(); now.After(g.st.HighWater) {
		g.st.HighWater = now.UTC()
		return g.save()
	}
	return nil
}

// OfflineNow is trusted now while offline: max(wall, high-water mark), or
// ErrClockRollback when wall is more than the tolerance behind the mark.
func (g *Guard) OfflineNow() (time.Time, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	wall := g.clk.Now()
	if g.st.HighWater.Sub(wall) > RollbackTolerance {
		return time.Time{}, ErrClockRollback
	}
	if wall.After(g.st.HighWater) {
		return wall.UTC(), nil
	}
	return g.st.HighWater, nil
}

// SkewTooLarge reports whether Windows' clock differs from the server by
// more than 2 minutes (show a warning while online).
func (g *Guard) SkewTooLarge() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.st.Skew
	if s < 0 {
		s = -s
	}
	return s > SkewWarning
}

// TOTPTime is wall now corrected by the last known skew, so a wrong Windows
// clock does not lock a user out of offline TOTP.
func (g *Guard) TOTPTime() time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.clk.Now().Add(g.st.Skew)
}
