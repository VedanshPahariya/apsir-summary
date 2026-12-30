package syncengine

import (
	"context"
	"errors"
	"strings"
	"time"
)

// referenceEvery is how often a cycle compares the reference lists directly.
const referenceEvery = 30 * time.Minute

// RefreshReference reads every reference list from the server (GET
// /reference) and stores the rows this device lacks or has an older version
// of. It does not wait for uploads or a running cycle, so a value the Super
// Admin just saved is usable at once, and it also brings values the pull
// never delivered. Rows are never removed: the server only deactivates them.
func (e *Engine) RefreshReference(ctx context.Context) error {
	if err := e.prepare(ctx); err != nil {
		return err
	}
	lists, err := e.cfg.API.Reference(ctx)
	if err != nil {
		return inPhase("pull", err)
	}
	known := 0
	err = e.commit(ctx, func(a *applier) error {
		for _, t := range SnapshotOrder { // zones before the districts in them
			if !referenceTables[t] {
				continue
			}
			rows, ok := lists[t]
			if !ok {
				rows, ok = lists[strings.ReplaceAll(t, "_", "-")]
			}
			if !ok {
				continue
			}
			known++
			for _, row := range rows {
				id, _ := row["id"].(string)
				ver, _ := normalize("version", row["version"]).(int64)
				if id == "" || row["deleted_at"] != nil {
					continue
				}
				prev, err := a.local(t, id)
				if err != nil {
					return err
				}
				if prev.exists && prev.version >= ver {
					continue
				}
				if err := a.upsert(t, row); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if known == 0 {
		return errors.New("GET /reference returned no list this app knows")
	}
	return nil
}

// refreshReferenceIfDue runs in a cycle after the pull; a failure only logs,
// because the pull stays the main way reference data arrives.
func (e *Engine) refreshReferenceIfDue(ctx context.Context) {
	if !e.referenceAt.IsZero() && time.Since(e.referenceAt) < referenceEvery {
		return
	}
	e.referenceAt = time.Now()
	if err := e.RefreshReference(ctx); err != nil {
		e.cfg.Log.Warn("reference lists not refreshed", "err", err.Error())
	}
}
