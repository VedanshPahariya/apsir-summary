package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/auth"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/devseed/sample"
	"github.com/upca/cricketsummary/internal/overs"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
)

// TestE2E_TwoDevicesAgainstRealBackend runs only when UPCA_E2E_BASE_URL,
// UPCA_E2E_USER and UPCA_E2E_PASSWORD are set. It signs in from two fixed
// test devices (repeat runs reuse the same two device rows), downloads the
// snapshot, enters a complete T20 match offline-first, syncs it, checks it
// through the REST API, pulls it on the second device, then makes an edit
// while the server is unreachable and syncs it afterwards. It creates data
// on the server (a tournament, two teams, 22 players, masters and a match,
// all tagged with the run time) and never changes a password.
func TestE2E_TwoDevicesAgainstRealBackend(t *testing.T) {
	base, user, pass := os.Getenv("UPCA_E2E_BASE_URL"), os.Getenv("UPCA_E2E_USER"), os.Getenv("UPCA_E2E_PASSWORD")
	if base == "" || user == "" || pass == "" {
		t.Skip("UPCA_E2E_* not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Device A: sign in, snapshot.
	a := e2eKernel(t, base, "a")
	ua := e2eLogin(t, ctx, a, user, pass)
	e2eSync(t, ctx, a, "A first sync")
	if !ua.Sync.SnapshotDone(ctx) {
		t.Fatal("A: snapshot not complete")
	}
	t.Logf("A: snapshot done; %d dismissal types, %d districts", count(t, ua, "dismissal_types"), count(t, ua, "districts"))

	// Enter a full match locally with server reference ids, then sync.
	ref := func(table, code string) string {
		var id string
		var err error
		if table == "districts" {
			err = ua.DB.Reader().QueryRowContext(ctx, `SELECT id FROM districts WHERE deleted_at IS NULL ORDER BY sort_order, id LIMIT 1`).Scan(&id)
		} else {
			err = ua.DB.Reader().QueryRowContext(ctx, `SELECT id FROM `+table+` WHERE code = ?`, code).Scan(&id)
		}
		if err != nil {
			t.Fatalf("reference %s/%s not in the snapshot: %v", table, code, err)
		}
		return id
	}
	res, err := sample.EnterWith(ctx, ua.Env, time.Now(), ref)
	if err != nil {
		t.Fatalf("enter sample match: %v", err)
	}
	t.Logf("A: entered match %s (pending %d)", res.MatchID, e2eState(t, ctx, ua).PendingCount)
	e2eSync(t, ctx, a, "A pushes the match")

	// The server has the scorecard.
	i1, i2 := res.InningsIDs[0], res.InningsIDs[1]
	checkSection(t, ctx, a, "/innings/"+i1+"/batting", 11, "runs", 144)
	checkSection(t, ctx, a, "/innings/"+i2+"/batting", 11, "runs", 148)
	checkSection(t, ctx, a, "/innings/"+i1+"/bowling", 5, "runs_conceded", 150)
	checkSection(t, ctx, a, "/innings/"+i2+"/bowling", 5, "runs_conceded", 153)
	checkSection(t, ctx, a, "/innings/"+i1+"/fall-of-wickets", 3, "", 0)
	checkSection(t, ctx, a, "/innings/"+i2+"/fall-of-wickets", 6, "", 0)
	var result map[string]any
	if _, err := a.API.Do(ctx, apiclient.Request{Method: "GET", Path: "/matches/" + res.MatchID + "/result", Auth: true}, &result); err != nil {
		t.Fatalf("server result: %v", err)
	}
	if !strings.Contains(js(result), "Lucknow won by 4 wickets") {
		t.Fatalf("server result: %s", js(result))
	}

	// Device B: sign in, snapshot, sees the match with the same numbers.
	b := e2eKernel(t, base, "b")
	ub := e2eLogin(t, ctx, b, user, pass)
	e2eSync(t, ctx, b, "B first sync")
	for inn, want := range map[string]int{i1: 144, i2: 148} {
		var n, runs int
		if err := ub.DB.Reader().QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(runs),0) FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL`, inn).Scan(&n, &runs); err != nil {
			t.Fatal(err)
		}
		if n != 11 || runs != want {
			t.Fatalf("B innings %s: %d rows, %d runs (want 11, %d)", inn, n, runs, want)
		}
	}
	t.Log("B: match arrived with both scorecards")

	// A goes offline (unreachable server), edits, comes back, syncs.
	mustUpdate(t, a, "http://127.0.0.1:1/api/v1")
	ground, err := ua.Env.CreateMaster(ctx, "ground", core.MasterInput{Name: "Offline Ground " + time.Now().Format("0102-150405")})
	if err != nil {
		t.Fatal(err)
	}
	_ = a.SyncNow(ctx) // fails: offline
	if st := e2eState(t, ctx, ua); st.PendingCount == 0 {
		t.Fatalf("A offline: nothing pending: %+v", st)
	} else {
		t.Logf("A offline: state %s, pending %d", st.State, st.PendingCount)
	}
	mustUpdate(t, a, base)
	e2eSync(t, ctx, a, "A back online")
	e2eSync(t, ctx, b, "B pulls")
	var name string
	if err := ub.DB.Reader().QueryRowContext(ctx, `SELECT name FROM grounds WHERE id = ?`, ground).Scan(&name); err != nil {
		t.Fatalf("B did not receive the ground made offline on A: %v", err)
	}
	t.Logf("B: received %q", name)

	// Bowling types went up inside the player changes; after the pulls both
	// devices hold the server's rows and A has no leftover local copies.
	pbt := func(u *UserSession) int {
		var n int
		q := `SELECT COUNT(*) FROM player_bowling_types WHERE deleted_at IS NULL AND player_id IN (SELECT player_id FROM team_players WHERE team_id IN (?, ?))`
		if err := u.DB.Reader().QueryRowContext(ctx, q, res.TeamAID, res.TeamBID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if na, nb := pbt(ua), pbt(ub); na != 10 || nb != 10 {
		t.Fatalf("bowling types: A %d, B %d (want 10 each)", na, nb)
	}

	// No lost update: B edits the bowling card offline on an old copy while
	// A edits a different bowler and syncs first. B's sync must not wipe
	// A's change (section PUTs replace whole sections).
	// (B last saw the lock free; while B is offline A edits and releases.)
	if err := a.API.ReleaseLock(ctx, res.MatchID); err != nil {
		t.Fatalf("A releases the lock: %v", err)
	}
	e2eSync(t, ctx, b, "B sees the lock free")
	mustUpdate(t, b, "http://127.0.0.1:1/api/v1")
	setMaidens(t, ctx, ua, i1, 1, 1) // A, online: bowler 1
	e2eSync(t, ctx, a, "A sends bowler 1")
	if err := a.API.ReleaseLock(ctx, res.MatchID); err != nil {
		t.Fatalf("A releases the lock: %v", err)
	}
	setMaidens(t, ctx, ub, i1, 3, 1) // B, offline, old copy: bowler 3
	_ = b.SyncNow(ctx)
	mustUpdate(t, b, base)
	e2eSync(t, ctx, b, "B (stale) sends bowler 3")
	got, err := b.API.GetSection(ctx, "/innings/"+i1+"/bowling")
	if err != nil {
		t.Fatal(err)
	}
	maidens := map[int]int{}
	for _, r := range got {
		maidens[int(r["bowling_order"].(float64))] = int(r["maidens"].(float64))
	}
	if maidens[1] != 1 || maidens[3] != 1 {
		t.Fatalf("server bowling maidens by order: %v (want 1 for bowlers 1 and 3: an update was lost)", maidens)
	}
	t.Logf("server kept both edits: maidens %v", maidens)

	a.Logout(ctx)
	b.Logout(ctx)
}

func e2eKernel(t *testing.T, base, name string) *Kernel {
	t.Helper()
	paths := platform.Paths{Root: t.TempDir()}
	settings, err := platform.LoadSettings(paths.Settings())
	if err != nil {
		t.Fatal(err)
	}
	sec := secretstore.NewMemory()
	// A fixed identity per test device, derived from its name.
	seed := sha256.Sum256([]byte("upca-e2e-device-" + name))
	pub, err := curve25519.X25519(seed[:], curve25519.Basepoint)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte("upca-e2e-uuid-" + name))
	h[6] = (h[6] & 0x0f) | 0x70
	h[8] = (h[8] & 0x3f) | 0x80
	u := strings.ToLower(strings.Join([]string{hex(h[0:4]), hex(h[4:6]), hex(h[6:8]), hex(h[8:10]), hex(h[10:16])}, "-"))
	id, _ := json.Marshal(auth.DeviceIdentity{DeviceUUID: u, PrivateKey: base64.StdEncoding.EncodeToString(seed[:]), PublicKey: base64.StdEncoding.EncodeToString(pub)})
	if err := sec.Put("device/identity", id); err != nil {
		t.Fatal(err)
	}
	k := NewKernel(paths, settings, sec, quietLog(), nil)
	t.Cleanup(k.Shutdown)
	mustUpdate(t, k, base)
	k.Start(context.Background())
	return k
}

func hex(b []byte) string {
	const d = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, d[c>>4], d[c&15])
	}
	return string(out)
}

func mustUpdate(t *testing.T, k *Kernel, url string) {
	t.Helper()
	if err := k.Settings.Update(func(s *platform.GlobalSettings) { s.APIBaseURL = url }); err != nil {
		t.Fatal(err)
	}
}

func e2eLogin(t *testing.T, ctx context.Context, k *Kernel, user, pass string) *UserSession {
	t.Helper()
	res, err := k.Login(ctx, user, pass)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if res.Result != "ok" {
		t.Fatalf("login result %q (2FA or device limit; use an account without 2FA)", res.Result)
	}
	if st := k.AuthState().State; st != StateReady {
		t.Fatalf("after login: %s", st)
	}
	u, err := k.User()
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// e2eSync runs cycles until nothing is pending (a background cycle may be
// running, in which case SyncNow returns at once).
func e2eSync(t *testing.T, ctx context.Context, k *Kernel, what string) {
	t.Helper()
	u, _ := k.User()
	var st e2eSt
	for i := 0; i < 40; i++ {
		if err := k.SyncNow(ctx); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		st = e2eState(t, ctx, u)
		if st.PendingCount == 0 && st.FailedCount == 0 && st.State == "synced" && u.Sync.SnapshotDone(ctx) {
			t.Logf("%s: synced", what)
			return
		}
		if st.FailedCount > 0 || st.State == "conflict" || st.State == "failed" {
			dumpOutbox(t, u)
			t.Fatalf("%s: %+v", what, st)
		}
		time.Sleep(250 * time.Millisecond)
	}
	dumpOutbox(t, u)
	t.Fatalf("%s: did not settle: %+v", what, st)
}

type e2eSt struct {
	State        string
	PendingCount int
	FailedCount  int
	Err          string
}

func e2eState(t *testing.T, ctx context.Context, u *UserSession) e2eSt {
	t.Helper()
	s, err := u.Sync.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := e2eSt{State: s.State, PendingCount: s.PendingCount, FailedCount: s.FailedCount}
	if s.LastErrorCode != nil {
		out.Err = *s.LastErrorCode
	}
	return out
}

func dumpOutbox(t *testing.T, u *UserSession) {
	rows, err := u.DB.Reader().Query(`SELECT resource_type, op, status, COALESCE(error_code,''), COALESCE(result,'') FROM outbox WHERE status NOT IN ('applied','cancelled') ORDER BY seq LIMIT 20`)
	if err != nil {
		t.Logf("outbox: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var a, b, c, d, e sql.NullString
		_ = rows.Scan(&a, &b, &c, &d, &e)
		t.Logf("outbox: %s %s %s %s %s", a.String, b.String, c.String, d.String, e.String)
	}
}

func count(t *testing.T, u *UserSession, table string) int {
	var n int
	if err := u.DB.Reader().QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func checkSection(t *testing.T, ctx context.Context, k *Kernel, path string, rows int, field string, sum int) {
	t.Helper()
	got, err := k.API.GetSection(ctx, path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	if len(got) != rows {
		t.Fatalf("GET %s: %d rows, want %d: %s", path, len(got), rows, js(got))
	}
	if field == "" {
		return
	}
	total := 0
	for _, r := range got {
		if v, ok := r[field].(float64); ok {
			total += int(v)
		}
	}
	if total != sum {
		t.Fatalf("GET %s: sum(%s) = %d, want %d", path, field, total, sum)
	}
	t.Logf("server %s: %d rows, %s = %d", path, rows, field, sum)
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

// setMaidens rewrites an innings' bowling card from the local rows with one
// bowler's maidens changed (ids kept, so it is an edit, not a re-entry).
func setMaidens(t *testing.T, ctx context.Context, u *UserSession, inningsID string, order, maidens int) {
	t.Helper()
	rows, err := u.DB.Reader().QueryContext(ctx, `SELECT id, bowling_order, player_id, bowling_type_id, legal_balls, maidens, runs_conceded, wickets, wides, no_balls
		FROM bowling_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY bowling_order`, inningsID)
	if err != nil {
		t.Fatal(err)
	}
	var in []core.BowlingEntryInput
	for rows.Next() {
		var x core.BowlingEntryInput
		var bt sql.NullString
		var balls int
		if err := rows.Scan(&x.ID, &x.BowlingOrder, &x.PlayerID, &bt, &balls, &x.Maidens, &x.RunsConceded, &x.Wickets, &x.Wides, &x.NoBalls); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		x.Overs = overs.MustNotation(balls)
		if bt.Valid {
			s := bt.String
			x.BowlingTypeID = &s
		}
		if x.BowlingOrder == order {
			x.Maidens = maidens
		}
		in = append(in, x)
	}
	rows.Close()
	if err := u.Env.ReplaceBowling(ctx, inningsID, in); err != nil {
		t.Fatalf("edit bowling: %v", err)
	}
}
