package app

import (
	"context"
	"errors"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/syncengine"
)

// newSyncEngine builds the per-user sync engine.
func (k *Kernel) newSyncEngine(u *UserSession) *syncengine.Engine {
	return syncengine.New(syncengine.Config{
		DB: u.DB, API: k.API, UserID: u.UserID, Log: k.Log,
		Session: func() core.Session {
			k.mu.RLock()
			defer k.mu.RUnlock()
			return u.Session
		},
		Emit:          k.send,
		OnChange:      func(c []core.Change) { u.coalescer.Add(c) },
		SetOnline:     k.Auth.SetOnline,
		SetUpgrade:    k.Auth.SetUpgradeRequired,
		OnGrant:       k.Auth.AcceptGrant,
		SchemaVersion: k.Cfg.SyncSchemaVersion, PushMax: k.Cfg.PushMaxMutations, PushMaxBytes: k.Cfg.PushMaxBytes,
		PullLimit: k.Cfg.PullLimit, SnapshotLimit: k.Cfg.SnapshotLimit,
	})
}

// NudgeSync asks the sync worker for a cycle (debounced).
func (k *Kernel) NudgeSync() {
	k.mu.RLock()
	u := k.user
	k.mu.RUnlock()
	if u == nil || u.nudge == nil {
		return
	}
	select {
	case u.nudge <- struct{}{}:
	default:
	}
}

// SyncNow runs a cycle at once (ignored while one runs).
func (k *Kernel) SyncNow(ctx context.Context) error {
	u, err := k.User()
	if err != nil {
		return err
	}
	if !k.Auth.HasSession() {
		return apperr.WithMessage(apperr.Unauthenticated, "Sign in again to sync.")
	}
	err = u.Sync.Cycle(ctx)
	if errors.Is(err, syncengine.ErrBusy) {
		return nil
	}
	if err != nil {
		k.afterCycle(u)
		return APIError(err)
	}
	k.afterCycle(u)
	return nil
}

// SyncReference brings a reference value just saved on the server to this
// computer. The lists are read directly, so waiting uploads or a cycle already
// running cannot hold it back; the ordinary sync is the fallback.
func (k *Kernel) SyncReference(ctx context.Context) error {
	u, err := k.User()
	if err != nil {
		return err
	}
	err = u.Sync.RefreshReference(ctx)
	if err == nil {
		k.NudgeSync()
		return nil
	}
	k.Log.Warn("reference lists not refreshed after a save", "err", err.Error())
	return k.SyncNow(ctx)
}

// afterCycle publishes READY vs READY_OFFLINE when connectivity changed.
func (k *Kernel) afterCycle(u *UserSession) {
	st := k.AuthState().State
	online := k.Auth.Online()
	if (st == StateReady && !online) || (st == StateReadyOffline && online) {
		k.publishReady()
	}
}

// syncWorker runs cycles on nudges (2 s debounce), every interval, and
// when the server comes back; while offline it probes /health with backoff.
func (k *Kernel) syncWorker(u *UserSession) Worker {
	return Worker{Name: "sync", Run: func(ctx context.Context) error {
		probe := 15 * time.Second
		interval := k.Cfg.AutoSyncInterval
		timer := time.NewTimer(time.Second) // first cycle right after unlock
		defer timer.Stop()
		var debounce <-chan time.Time
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-u.nudge:
				if debounce == nil {
					debounce = time.After(k.Cfg.PushDebounce)
				}
				continue
			case <-debounce:
				debounce = nil
			case <-timer.C:
			}
			next := interval
			if k.Auth.HasSession() && k.Auth.UpgradeRequired() == "" {
				if !k.Auth.Online() {
					hctx, cancel := context.WithTimeout(ctx, 5*time.Second)
					_, _, herr := k.API.Health(hctx)
					cancel()
					if herr != nil {
						u.Sync.SetOffline(true)
						k.afterCycle(u)
						next = probe
						if probe < 5*time.Minute {
							probe *= 2
						}
						resetTimer(timer, next)
						continue
					}
				}
				probe = 15 * time.Second
				err := u.Sync.Cycle(ctx)
				if apiclient.IsNetwork(err) {
					next = probe
				}
				k.afterCycle(u)
			}
			resetTimer(timer, next)
		}
	}}
}

func resetTimer(t *time.Timer, d time.Duration) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(d)
}
