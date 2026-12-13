package syncengine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
)

// pullAll pulls until has_more is false (desktop §7.5); each page and its
// cursor commit together.
func (e *Engine) pullAll(ctx context.Context) error {
	for range 10_000 {
		var cursor int64
		if err := e.cfg.DB.Reader().QueryRowContext(ctx, "SELECT last_pulled_seq FROM sync_state WHERE id = 1").Scan(&cursor); err != nil {
			return err
		}
		page, _, err := e.cfg.API.Pull(ctx, cursor, e.cfg.PullLimit)
		if err != nil {
			if ae := apiclient.AsAPI(err); ae != nil && (ae.Code == "CURSOR_EXPIRED" || ae.Status == 410) {
				return errCursorExpired
			}
			return inPhase("pull", err)
		}
		err = e.commit(ctx, func(a *applier) error {
			for _, c := range page.Changes {
				if !mirrored[c.Type] {
					e.cfg.Log.Warn("pull: unknown type skipped", "type", c.Type)
					continue
				}
				var err error
				switch c.Op {
				case "upsert":
					if c.Record == nil {
						continue
					}
					if _, ok := c.Record["id"]; !ok {
						c.Record["id"] = c.ID
					}
					if dl, ok := c.Record["deleted_at"]; ok && dl != nil && c.Type != "sync_conflicts" {
						err = a.remove(c.Type, c.ID, "delete")
					} else {
						err = a.upsert(c.Type, c.Record)
					}
				case "delete":
					err = a.remove(c.Type, c.ID, "delete")
				case "revoke":
					err = a.remove(c.Type, c.ID, "revoke")
				case "stub":
					rec := c.Record
					if rec == nil {
						rec = map[string]any{}
					}
					rec["id"] = c.ID
					err = a.stub(c.Type, rec)
				default:
					e.cfg.Log.Warn("pull: unknown op skipped", "op", c.Op)
				}
				if errors.Is(err, errDirtyClash) {
					e.cfg.Log.Warn("pull: change skipped, an unsent local row holds its key", "type", c.Type)
					continue
				}
				if err != nil {
					return fmt.Errorf("apply %s %s: %w", c.Op, c.Type, err)
				}
			}
			if err := a.fixMissingRefs(); err != nil {
				return err
			}
			_, err := a.tx.ExecContext(ctx, `UPDATE sync_state SET last_pulled_seq = max(last_pulled_seq, ?), server_seq_seen = max(server_seq_seen, ?), last_pull_at = ? WHERE id = 1`,
				page.NextCursor, page.ServerSeq, time.Now().UTC().Format(time.RFC3339))
			return err
		})
		if err != nil {
			return inPhase("pull", err)
		}
		if !page.HasMore || page.NextCursor <= cursor {
			return nil
		}
	}
	return nil
}
