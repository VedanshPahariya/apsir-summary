package syncengine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/devseed"
	"github.com/upca/cricketsummary/internal/devseed/sample"
	"github.com/upca/cricketsummary/internal/store"
)

const uid = "0193b5e8-7c1a-7f00-8000-0000000000aa"

// fakeServer is a minimal BE for engine tests: push answers "applied",
// REST section writes are recorded, pull pages are queued by the test.
type fakeServer struct {
	*httptest.Server
	mu        sync.Mutex
	calls     []string
	pushes    [][]byte
	pulls     []apiclient.PullPage
	dropPush  int // close the connection after processing N pushes
	processed map[string]bool
	snapshot  map[string][]map[string]any
	// rejectInUse makes team/ground deletes fail RESOURCE_IN_USE until
	// inUseCleared, mimicking a server-side match still referencing them.
	rejectInUse   bool
	inUseCleared  bool
	deletedOnFake map[string]bool
	// firstResults replays the first result per mutation id, like the real
	// server's idempotency store: a retry must use a new mutation id.
	firstResults map[string]map[string]any
	// failPath answers a server error (failStatus) for paths with this prefix.
	failPath   string
	failStatus int
	reference  map[string]any // GET /reference
	// refuse answers 422 with the returned details when it returns any.
	refuse func(method, path string, body []byte) map[string][]string
	bodies map[string][]byte // last body per "METHOD path"
}

func newFake(t *testing.T) *fakeServer {
	f := &fakeServer{processed: map[string]bool{}, snapshot: map[string][]map[string]any{}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeServer) ok(w http.ResponseWriter, data any, meta map[string]any) {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["request_id"] = "r"
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data, "meta": meta})
}

func (f *fakeServer) handle(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	var body []byte
	if r.Body != nil {
		buf := new(strings.Builder)
		_, _ = ioCopy(buf, r)
		body = []byte(buf.String())
	}
	f.mu.Lock()
	f.calls = append(f.calls, r.Method+" "+path)
	if f.bodies == nil {
		f.bodies = map[string][]byte{}
	}
	f.bodies[r.Method+" "+path] = body
	var refused map[string][]string
	if f.refuse != nil {
		refused = f.refuse(r.Method, path, body)
	}
	f.mu.Unlock()
	switch {
	case refused != nil:
		w.WriteHeader(422)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error": map[string]any{"code": "DISMISSAL_RULE",
			"message": "A stumping must be credited to the innings wicketkeeper.", "details": refused}})
	case f.failPath != "" && strings.HasPrefix(path, f.failPath):
		w.WriteHeader(f.failStatus)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error": map[string]any{"code": "SERVER_ERROR", "message": "Server error."}})
	case path == "/reference":
		f.ok(w, f.reference, nil)
	case path == "/sync/push":
		f.mu.Lock()
		f.pushes = append(f.pushes, body)
		drop := f.dropPush > 0
		if drop {
			f.dropPush--
		}
		f.mu.Unlock()
		var pb apiclient.PushBody
		_ = json.Unmarshal(body, &pb)
		var results []map[string]any
		for _, m := range pb.Mutations {
			f.mu.Lock()
			if prev, ok := f.firstResults[m.MutationID]; ok {
				f.mu.Unlock()
				replay := map[string]any{}
				for k, v := range prev {
					replay[k] = v
				}
				replay["duplicate"] = true
				results = append(results, replay)
				continue
			}
			f.mu.Unlock()
			if f.rejectInUse && !f.inUseCleared && m.Op == "delete" && (m.Type == "teams" || m.Type == "grounds") {
				res := map[string]any{"mutation_id": m.MutationID, "status": "rejected",
					"error_code": "RESOURCE_IN_USE", "message": "A non-deleted match still references this record."}
				f.mu.Lock()
				if f.firstResults == nil {
					f.firstResults = map[string]map[string]any{}
				}
				f.firstResults[m.MutationID] = res
				f.mu.Unlock()
				results = append(results, res)
				continue
			}
			if m.Op == "delete" {
				f.mu.Lock()
				if f.deletedOnFake == nil {
					f.deletedOnFake = map[string]bool{}
				}
				f.deletedOnFake[m.Type+":"+m.ID] = true
				f.mu.Unlock()
			}
			v := int64(1)
			if m.BaseVersion != nil {
				v = *m.BaseVersion + 1
			}
			rec := map[string]any{"id": m.ID, "version": v, "owner_user_id": uid}
			for k, val := range m.Fields {
				rec[k] = val
			}
			if m.Type == "players" {
				rec["display_name"] = rec["name"].(string) + " (1)"
			}
			res := map[string]any{"mutation_id": m.MutationID, "status": "applied", "resulting_version": v, "record": rec}
			f.mu.Lock()
			if f.processed[m.MutationID] {
				res["duplicate"] = true
			}
			f.processed[m.MutationID] = true
			if f.firstResults == nil {
				f.firstResults = map[string]map[string]any{}
			}
			f.firstResults[m.MutationID] = res
			f.mu.Unlock()
			results = append(results, res)
		}
		if drop {
			hj, _ := w.(http.Hijacker)
			c, _, _ := hj.Hijack()
			_ = c.Close()
			return
		}
		f.ok(w, map[string]any{"results": results, "batch_id": pb.BatchID}, nil)
	case path == "/sync/pull":
		f.mu.Lock()
		var p apiclient.PullPage
		if len(f.pulls) > 0 {
			p, f.pulls = f.pulls[0], f.pulls[1:]
		}
		f.mu.Unlock()
		if p.Changes == nil {
			p.Changes = []apiclient.Change{}
			p.NextCursor = 0
		}
		f.ok(w, p, nil)
	case path == "/sync/ack":
		w.WriteHeader(204)
	case path == "/sync/status":
		f.ok(w, map[string]any{"server_seq": 10}, nil)
	case path == "/sync/snapshot":
		var types []map[string]any
		for _, t := range SnapshotOrder {
			types = append(types, map[string]any{"type": t, "count": len(f.snapshot[t])})
		}
		f.ok(w, map[string]any{"snapshot_id": "0193b5e8-7c1a-7f00-8000-00000000ffff", "cursor_seq": 42,
			"expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339), "resource_types": types}, nil)
	case strings.HasPrefix(path, "/sync/snapshot/") && strings.HasSuffix(path, "/complete"):
		f.ok(w, map[string]any{"cursor": 42}, nil)
	case strings.HasPrefix(path, "/sync/snapshot/"):
		typ := path[strings.LastIndex(path, "/")+1:]
		rows := f.snapshot[typ]
		if rows == nil {
			rows = []map[string]any{}
		}
		f.ok(w, rows, map[string]any{"has_more": false, "next_after_id": nil})
	case r.Method == "GET" && strings.HasPrefix(path, "/innings/") && strings.Count(path, "/") == 3:
		f.ok(w, []map[string]any{}, nil)
	case r.Method == "GET":
		f.ok(w, map[string]any{}, nil)
	default:
		f.ok(w, map[string]any{"id": "x"}, nil)
	}
}

func ioCopy(b *strings.Builder, r *http.Request) (int64, error) {
	buf := make([]byte, 32<<10)
	var n int64
	for {
		k, err := r.Body.Read(buf)
		b.Write(buf[:k])
		n += int64(k)
		if err != nil {
			return n, nil
		}
	}
}

type creds struct{}

func (creds) AccessToken(context.Context) (string, error)   { return "tok", nil }
func (creds) ServerDeviceID() string                        { return "0193b5e8-7c1a-7f00-8000-00000000dddd" }
func (creds) RefreshAfter401(context.Context, string) error { return nil }

func setup(t *testing.T, seed bool) (*store.DB, *core.Env, *Engine, *fakeServer) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "upca.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(ctx, store.MigrateOptions{AppVersion: "t"}); err != nil {
		t.Fatal(err)
	}
	if seed {
		if err := devseed.Seed(ctx, db, devseed.Options{UserID: uid, UserName: "T"}); err != nil {
			t.Fatal(err)
		}
	}
	sess := core.Session{UserID: uid, ServerDeviceID: "0193b5e8-7c1a-7f00-8000-00000000dddd", Roles: []string{"user"}}
	env := core.NewEnv(db, func() (core.Session, error) { return sess, nil })
	f := newFake(t)
	api := apiclient.New(apiclient.Config{BaseURL: func() string { return f.URL + "/api/v1" }, AppVersion: "t", SyncSchema: 1, RetryTries: 1})
	api.SetCredentials(creds{})
	e := New(Config{DB: db, API: api, UserID: uid, Session: func() core.Session { return sess }})
	return db, env, e, f
}

func count(t *testing.T, db *store.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.Reader().QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// D9.T4 + owner decision 1: LWW types go through push; the match aggregate
// is flushed through REST in dependency order; everything ends applied.
func TestD9T4_PushAndMatchFlush(t *testing.T) {
	ctx := context.Background()
	db, env, e, f := setup(t, true)
	r, err := sample.Enter(ctx, env, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Cycle(ctx); err != nil {
		t.Fatalf("cycle: %v", err)
	}
	if n := count(t, db, "SELECT count(*) FROM outbox WHERE status NOT IN ('applied', 'cancelled')"); n != 0 {
		rows, _ := db.Reader().Query("SELECT resource_type, status, coalesce(error_code,''), coalesce(error_details,'') FROM outbox WHERE status NOT IN ('applied','cancelled') LIMIT 5")
		for rows.Next() {
			var a, b, c, d string
			_ = rows.Scan(&a, &b, &c, &d)
			t.Logf("left: %s %s %s %s", a, b, c, d)
		}
		rows.Close()
		t.Fatalf("%d mutations not applied", n)
	}
	// Players got the server display name from the push result.
	var dn string
	_ = db.Reader().QueryRow("SELECT display_name FROM players WHERE id = ?", r.PlayersA[0]).Scan(&dn)
	if !strings.HasSuffix(dn, " (1)") {
		t.Fatalf("display name not applied: %q", dn)
	}
	if n := count(t, db, "SELECT count(*) FROM players WHERE l_sync_state <> 'synced' OR version <> 1"); n != 0 {
		t.Fatalf("%d players not clean", n)
	}
	// REST order: match create → lock → squads → innings → sections → result.
	idx := func(prefix string) int {
		for i, c := range f.calls {
			if strings.HasPrefix(c, prefix) {
				return i
			}
		}
		return -1
	}
	order := []string{"POST /sync/push", "POST /matches", "POST /matches/" + r.MatchID + "/lock", "PUT /matches/" + r.MatchID + "/squads/",
		"POST /matches/" + r.MatchID + "/innings", "PATCH /innings/", "PUT /innings/" + r.InningsIDs[0] + "/extras",
		"PUT /innings/" + r.InningsIDs[0] + "/batting", "PUT /innings/" + r.InningsIDs[0] + "/bowling",
		"PUT /innings/" + r.InningsIDs[0] + "/fall-of-wickets", "PUT /matches/" + r.MatchID + "/result"}
	last := -1
	for _, o := range order {
		i := idx(o)
		if i < 0 || i < last {
			t.Fatalf("call %q at %d (after %d); calls: %v", o, i, last, f.calls)
		}
		last = i
	}
	// Nothing in the match aggregate went through push.
	for _, b := range f.pushes {
		for _, typ := range []string{`"type":"matches"`, `"type":"innings"`, `"type":"batting_entries"`, `"type":"match_squads"`} {
			if strings.Contains(string(b), typ) {
				t.Fatalf("match aggregate pushed: %s", typ)
			}
		}
	}
	// Ack after pull.
	if idx("POST /sync/ack") < 0 && count(t, db, "SELECT last_pulled_seq FROM sync_state") > 0 {
		t.Fatal("no ack")
	}
}

// D9.T6.S2: a push whose response is lost is resent byte for byte; the
// server answers duplicates and nothing is applied twice.
func TestD9T6S2_LostPushResponseResendsSameBody(t *testing.T) {
	ctx := context.Background()
	db, env, e, f := setup(t, true)
	if _, err := env.CreateMaster(ctx, "ground", core.MasterInput{Name: "Green Park"}); err != nil {
		t.Fatal(err)
	}
	f.dropPush = 1
	if err := e.Cycle(ctx); err == nil {
		t.Fatal("lost response not reported")
	}
	if n := count(t, db, "SELECT count(*) FROM push_batches WHERE status = 'in_flight'"); n != 1 {
		t.Fatalf("in-flight batches = %d", n)
	}
	if err := e.Cycle(ctx); err != nil {
		t.Fatalf("resend: %v", err)
	}
	if len(f.pushes) != 2 || string(f.pushes[0]) != string(f.pushes[1]) {
		t.Fatalf("resent body differs (%d pushes)", len(f.pushes))
	}
	if n := count(t, db, "SELECT count(*) FROM outbox WHERE status = 'applied'"); n != 1 {
		t.Fatalf("applied = %d", n)
	}
	if n := count(t, db, "SELECT count(*) FROM grounds WHERE l_sync_state = 'synced' AND version = 1"); n != 1 {
		t.Fatal("ground not clean after resend")
	}
}

// D9.T2.S1 + D9.T3: snapshot applies raw MySQL rows, sweeps rows the server
// no longer shows, then pull applies upserts (replacing clean rows by
// natural key), deletes and stubs.
func TestD9T2S1_SnapshotAndPull(t *testing.T) {
	ctx := context.Background()
	db, _, e, f := setup(t, false)
	zone := "0193b5e8-7c1a-7f00-8000-0000000000a1"
	dist := "0193b5e8-7c1a-7f00-8000-0000000000a2"
	ptype := "0193b5e8-7c1a-7f00-8000-0000000000a3"
	player := "0193b5e8-7c1a-7f00-8000-0000000000b1"
	f.snapshot["zones"] = []map[string]any{{"id": zone, "zone_name": "East", "code": "E", "is_active": 1, "sort_order": 1, "version": 1,
		"created_at": "2026-12-11 10:00:00", "updated_at": "2026-12-11 10:00:00", "deleted_at": nil, "extra_server_col": "x"}}
	f.snapshot["districts"] = []map[string]any{{"id": dist, "name": "Kanpur", "zone_id": zone, "is_active": 1, "sort_order": 1, "version": 1}}
	f.snapshot["player_types"] = []map[string]any{{"id": ptype, "name": "Batter", "code": "BATTER", "requires_batting_style": 0, "requires_bowling_type": 0, "is_active": 1, "sort_order": 1, "version": 1}}
	f.snapshot["players"] = []map[string]any{{"id": player, "name": "Ravi Kumar", "display_name": "Ravi Kumar", "district_id": dist, "zone_id": zone,
		"player_type_id": ptype, "age": 22, "owner_user_id": "someone-else-0000-0000-0000-000000000000", "version": 3,
		"date_of_birth": "2004-05-01 00:00:00", "created_at": "2026-12-11T10:00:00+00:00"}}
	if err := e.Cycle(ctx); err != nil {
		t.Fatalf("snapshot cycle: %v", err)
	}
	if !e.SnapshotDone(ctx) || count(t, db, "SELECT last_pulled_seq FROM sync_state") != 42 {
		t.Fatal("snapshot not completed at the cursor")
	}
	var dob, created, level string
	if err := db.Reader().QueryRow("SELECT date_of_birth, created_at, l_access_level FROM players WHERE id = ?", player).Scan(&dob, &created, &level); err != nil {
		t.Fatal(err)
	}
	if dob != "2004-05-01" || created != "2026-12-11T10:00:00.000000Z" || level != "edit" {
		t.Fatalf("normalised %q %q %q", dob, created, level)
	}
	// Pull: newer version upserts; a stub; a delete of an unreferenced row.
	f.pulls = []apiclient.PullPage{{NextCursor: 50, ServerSeq: 50, Changes: []apiclient.Change{
		{Seq: 43, Type: "players", ID: player, Op: "upsert", Version: 4, Record: map[string]any{"id": player, "name": "Ravi K", "display_name": "Ravi K",
			"district_id": dist, "zone_id": zone, "player_type_id": ptype, "age": 23, "owner_user_id": uid, "version": 4}},
		{Seq: 44, Type: "teams", ID: "0193b5e8-7c1a-7f00-8000-0000000000c1", Op: "stub", Record: map[string]any{"display_name": "Hidden XI", "is_stub": true}},
		{Seq: 45, Type: "player_types", ID: ptype, Op: "upsert", Version: 1, Record: map[string]any{"id": ptype, "name": "Batter", "code": "BATTER", "version": 1}},
		{Seq: 46, Type: "unknown_things", ID: "x", Op: "upsert"},
	}}}
	if err := e.Cycle(ctx); err != nil {
		t.Fatalf("pull cycle: %v", err)
	}
	var name string
	var age, ver int
	_ = db.Reader().QueryRow("SELECT name, age, version, l_access_level FROM players WHERE id = ?", player).Scan(&name, &age, &ver, &level)
	if name != "Ravi K" || age != 23 || ver != 4 || level != "edit" {
		t.Fatalf("upsert %s %d %d %s", name, age, ver, level)
	}
	if count(t, db, "SELECT count(*) FROM teams WHERE l_is_stub = 1 AND team_name = 'Hidden XI'") != 1 {
		t.Fatal("stub not applied")
	}
	if count(t, db, "SELECT last_pulled_seq FROM sync_state") != 50 {
		t.Fatal("cursor not advanced")
	}
	// An older version never overwrites a newer one.
	f.pulls = []apiclient.PullPage{{NextCursor: 51, Changes: []apiclient.Change{{Seq: 51, Type: "players", ID: player, Op: "upsert", Version: 2,
		Record: map[string]any{"id": player, "name": "Old", "display_name": "Old", "district_id": dist, "player_type_id": ptype, "age": 30, "owner_user_id": uid, "version": 2}}}}}
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	_ = db.Reader().QueryRow("SELECT name FROM players WHERE id = ?", player).Scan(&name)
	if name != "Ravi K" {
		t.Fatalf("older version applied: %s", name)
	}
	// Delete op removes the row.
	f.pulls = []apiclient.PullPage{{NextCursor: 52, Changes: []apiclient.Change{{Seq: 52, Type: "players", ID: player, Op: "delete"}}}}
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if count(t, db, "SELECT count(*) FROM players WHERE id = ?", player) != 0 {
		t.Fatal("delete not applied")
	}
}

// Pulling a server row whose natural key matches a clean local row with a
// different id replaces the local row (squads re-created by the server).
func TestD9T3_PullReplacesByNaturalKey(t *testing.T) {
	ctx := context.Background()
	db, env, e, f := setup(t, true)
	r, err := sample.Enter(ctx, env, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	var localID string
	var slot int
	if err := db.Reader().QueryRow("SELECT id, slot FROM match_squads WHERE match_id = ? AND player_id = ?", r.MatchID, r.PlayersA[0]).Scan(&localID, &slot); err != nil {
		t.Fatal(err)
	}
	serverID := "0193b5e8-7c1a-7f00-8000-0000000000e1"
	f.pulls = []apiclient.PullPage{{NextCursor: 60, Changes: []apiclient.Change{{Seq: 60, Type: "match_squads", ID: serverID, Op: "upsert", Version: 1,
		Record: map[string]any{"id": serverID, "match_id": r.MatchID, "team_id": r.TeamAID, "player_id": r.PlayersA[0], "slot": slot, "version": 1}}}}}
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if count(t, db, "SELECT count(*) FROM match_squads WHERE id = ?", localID) != 0 || count(t, db, "SELECT count(*) FROM match_squads WHERE id = ?", serverID) != 1 {
		t.Fatal("local squad row not replaced by the server's")
	}
}

// Deleting a match and its team in the same cycle: the team delete reaches
// the push batch before the match flush deletes the match, so the server
// answers RESOURCE_IN_USE. The delete must defer and retry (applied once
// the reference is gone), not land in the rejected queue.
func TestDeleteInUseDefersAndRetries(t *testing.T) {
	ctx := context.Background()
	db, env, e, f := setup(t, true)
	r, err := sample.Enter(ctx, env, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	env.ConfirmReview(r.MatchID)
	if err := env.DeleteMatch(ctx, r.MatchID); err != nil {
		t.Fatal(err)
	}
	if err := env.DeleteRoot(ctx, "teams", r.TeamAID); err != nil {
		t.Fatal(err)
	}

	f.mu.Lock()
	f.rejectInUse = true
	f.mu.Unlock()
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "SELECT count(*) FROM outbox WHERE resource_type = 'teams' AND op = 'delete' AND status = 'rejected'"); n != 0 {
		t.Fatalf("%d team deletes terminally rejected, want deferred retry", n)
	}
	if n := count(t, db, "SELECT count(*) FROM outbox WHERE resource_type = 'teams' AND op = 'delete' AND status = 'deferred'"); n != 1 {
		t.Fatalf("team delete deferred rows = %d, want 1", n)
	}

	// The match flush deleted the match server-side in that cycle; clear the
	// fake's in-use state and make the deferred delete due.
	f.mu.Lock()
	f.inUseCleared = true
	f.mu.Unlock()
	if err := db.Write(ctx, func(tx store.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE outbox SET next_attempt_at = '' WHERE status = 'deferred'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "SELECT count(*) FROM outbox WHERE resource_type = 'teams' AND op = 'delete' AND status = 'applied'"); n != 1 {
		t.Fatalf("team delete applied rows = %d, want 1", n)
	}
	f.mu.Lock()
	gone := f.deletedOnFake["teams:"+r.TeamAID]
	f.mu.Unlock()
	if !gone {
		t.Fatal("server never received the team delete")
	}
}

// Something the server cannot take must not stop downloads: a new zone still
// arrives while the upload keeps failing, and the failure is still reported.
func TestFailedUploadStillDownloads(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		path   string
		status int
		want   int
	}{
		"player push fails":  {"/sync/push", 500, 1},
		"match upload fails": {"/matches", 500, 1},
		"signed out":         {"/sync/push", 401, 0},
	} {
		t.Run(name, func(t *testing.T) {
			db, env, e, f := setup(t, true)
			if _, err := sample.Enter(ctx, env, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)); err != nil {
				t.Fatal(err)
			}
			waiting := count(t, db, "SELECT count(*) FROM players")
			f.failPath, f.failStatus = tc.path, tc.status
			zone := "0193b5e8-7c1a-7f00-8000-0000000000f1"
			f.pulls = []apiclient.PullPage{{NextCursor: 50, ServerSeq: 50, Changes: []apiclient.Change{
				{Seq: 50, Type: "zones", ID: zone, Op: "upsert", Version: 1, Record: map[string]any{"id": zone, "zone_name": "West", "code": "WEST", "is_active": true, "version": 1}}}}}
			if err := e.Cycle(ctx); err == nil {
				t.Fatal("the failed upload was not reported")
			}
			if n := count(t, db, "SELECT count(*) FROM zones WHERE id = ? AND is_active = 1", zone); n != tc.want {
				t.Fatalf("zone rows = %d, want %d", n, tc.want)
			}
			if n := count(t, db, "SELECT count(*) FROM players"); n != waiting {
				t.Fatalf("players %d, want %d", n, waiting)
			}
			// Once the server recovers, everything waiting is sent.
			f.failPath = ""
			if err := e.Cycle(ctx); err != nil {
				t.Fatal(err)
			}
			if n := count(t, db, "SELECT count(*) FROM outbox WHERE status NOT IN ('applied', 'cancelled')"); n != 0 {
				t.Fatalf("%d changes still waiting", n)
			}
		})
	}
}

// Reference values the pull never delivered arrive from GET /reference, with
// uploads failing and without touching rows that are already current.
func TestRefreshReference(t *testing.T) {
	ctx := context.Background()
	db, _, e, f := setup(t, false)
	zone, dist := "0193b5e8-7c1a-7f00-8000-0000000000f1", "0193b5e8-7c1a-7f00-8000-0000000000f2"
	zoneRow := map[string]any{"id": zone, "zone_name": "West", "code": "WEST", "is_active": true, "sort_order": 1, "version": 2}
	f.reference = map[string]any{"generated_at": "2026-12-30T10:00:00Z",
		"districts": []map[string]any{{"id": dist, "name": "Etah", "code": "ETAH", "zone_id": zone, "is_active": true, "version": 1}},
		"zones":     []map[string]any{zoneRow}}
	f.failPath, f.failStatus = "/sync", 500
	if err := e.RefreshReference(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "SELECT count(*) FROM districts d JOIN zones z ON z.id = d.zone_id WHERE z.zone_name = 'West' AND z.is_active = 1"); n != 1 {
		t.Fatal("zone and district not stored")
	}
	// Renamed and turned off on the server; an older copy is ignored.
	zoneRow["zone_name"], zoneRow["is_active"], zoneRow["version"] = "West Zone", false, 3
	if err := e.RefreshReference(ctx); err != nil {
		t.Fatal(err)
	}
	zoneRow["zone_name"], zoneRow["version"] = "Old", 1
	if err := e.RefreshReference(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "SELECT count(*) FROM zones WHERE zone_name = 'West Zone' AND is_active = 0 AND version = 3"); n != 1 {
		t.Fatal("zone update not applied")
	}
	f.reference = map[string]any{}
	if err := e.RefreshReference(ctx); err == nil {
		t.Fatal("an unusable answer must be reported so the caller syncs instead")
	}
}
