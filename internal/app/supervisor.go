package app

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

// Worker is a long-running background job. Run must return when ctx is done.
type Worker struct {
	Name string
	Run  func(ctx context.Context) error
}

// Supervisor runs workers, recovers panics and restarts failed workers with
// exponential backoff (1 s → 60 s). Stop cancels and waits.
type Supervisor struct {
	log    *slog.Logger
	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
	// MinBackoff and MaxBackoff are tunable for tests.
	MinBackoff, MaxBackoff time.Duration
	restarts               map[string]int
}

// NewSupervisor returns a supervisor logging to log.
func NewSupervisor(log *slog.Logger) *Supervisor {
	return &Supervisor{log: log, MinBackoff: time.Second, MaxBackoff: time.Minute, restarts: map[string]int{}}
}

// Start launches workers under a context derived from parent.
func (s *Supervisor) Start(parent context.Context, workers ...Worker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	for _, w := range workers {
		s.wg.Add(1)
		go s.loop(ctx, w)
	}
}

func (s *Supervisor) loop(ctx context.Context, w Worker) {
	defer s.wg.Done()
	backoff := s.MinBackoff
	for {
		err := s.runOnce(ctx, w)
		if ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		s.restarts[w.Name]++
		s.mu.Unlock()
		s.log.Warn("worker stopped; restarting", "worker", w.Name, "err", err, "backoff", backoff.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff *= 2; backoff > s.MaxBackoff {
			backoff = s.MaxBackoff
		}
	}
}

func (s *Supervisor) runOnce(ctx context.Context, w Worker) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
			s.log.Error("worker panicked", "worker", w.Name, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
		}
	}()
	return w.Run(ctx)
}

// Restarts reports how often a worker was restarted (tests, diagnostics).
func (s *Supervisor) Restarts(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.restarts[name]
}

// Stop cancels every worker and waits up to timeout. It reports whether all
// workers stopped in time.
func (s *Supervisor) Stop(timeout time.Duration) bool {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()
	if cancel == nil {
		return true
	}
	cancel()
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		s.log.Error("workers did not stop in time", "timeout", timeout.String())
		return false
	}
}

// Every returns a worker body that calls f every interval until cancelled.
func Every(interval time.Duration, f func(ctx context.Context) error) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-t.C:
				if err := f(ctx); err != nil {
					return err
				}
			}
		}
	}
}
