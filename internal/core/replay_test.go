package core

import (
	"encoding/json"
	"fmt"
	"testing"
)

// replayOnServer models the server for one table: it starts from the last
// server-confirmed state (shadows, or synced rows), applies every pending
// mutation one at a time in seq order (as BE push does), and fails on any
// moment where two live rows share (parent, slot) or (parent, unique).
func replayOnServer(t *testing.T, h *harness, table, parentCol, slotCol, uniqueCol string) {
	t.Helper()
	type rec map[string]any
	server := map[string]rec{}
	for _, r := range h.rows("SELECT * FROM " + table) {
		id := asStr(r["id"])
		if asInt(r["version"]) == 0 {
			continue // local create the server has never seen
		}
		shadow := h.rows("SELECT record FROM row_shadows WHERE resource_type = ? AND resource_id = ?", table, id)
		if len(shadow) == 1 {
			var m map[string]any
			_ = json.Unmarshal([]byte(asStr(shadow[0]["record"])), &m)
			if m["deleted_at"] == nil {
				server[id] = norm(m)
			}
			continue
		}
		if r["deleted_at"] == nil {
			server[id] = rec(r)
		}
	}
	check := func(step string) {
		seen := map[string]string{}
		for id, r := range server {
			for _, col := range []string{slotCol, uniqueCol} {
				if col == "" || r[col] == nil {
					continue
				}
				k := fmt.Sprint(col, "|", r[parentCol], "|", r[col])
				if other, dup := seen[k]; dup {
					t.Fatalf("server collision after %s: %s and %s share %s", step, id, other, k)
				}
				seen[k] = id
			}
		}
	}
	check("baseline")
	for _, m := range h.rows(`SELECT * FROM outbox WHERE resource_type = ? AND status = 'pending' ORDER BY seq`, table) {
		id := asStr(m["resource_id"])
		switch asStr(m["op"]) {
		case "create":
			r := rec{}
			for k, v := range fieldsOf(m) {
				r[columnFor(table, k)] = normJSON(v)
			}
			server[id] = r
		case "update":
			r := server[id]
			if r == nil {
				t.Fatalf("update of %s which the server does not have", id)
			}
			for k, v := range fieldsOf(m) {
				r[columnFor(table, k)] = normJSON(v)
			}
		case "delete":
			delete(server, id)
		}
		check(asStr(m["op"]) + " " + id)
	}
	// The end state equals the local live rows.
	local := map[string]bool{}
	for _, r := range h.rows("SELECT id FROM " + table + " WHERE deleted_at IS NULL") {
		local[asStr(r["id"])] = true
	}
	if len(local) != len(server) {
		t.Fatalf("server has %d rows, device %d", len(server), len(local))
	}
}

func normJSON(v any) any {
	if f, ok := v.(float64); ok {
		return int64(f)
	}
	return v
}

func norm(m map[string]any) map[string]any {
	for k, v := range m {
		m[k] = normJSON(v)
	}
	return m
}
