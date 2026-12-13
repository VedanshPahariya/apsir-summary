package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/goleak"

	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/devseed"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
	"github.com/upca/cricketsummary/internal/store"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestD0T2S3_SupervisorStopsRestartsAndDoesNotLeak(t *testing.T) {
	defer goleak.VerifyNone(t)
	s := NewSupervisor(quietLog())
	s.MinBackoff, s.MaxBackoff = 5*time.Millisecond, 20*time.Millisecond
	var ticks, panics atomic.Int32
	s.Start(context.Background(),
		Worker{Name: "ticker", Run: Every(2*time.Millisecond, func(context.Context) error { ticks.Add(1); return nil })},
		Worker{Name: "panicky", Run: func(ctx context.Context) error {
			if panics.Add(1) <= 2 {
				panic("boom")
			}
			<-ctx.Done()
			return nil
		}},
	)
	deadline := time.Now().Add(2 * time.Second)
	for (ticks.Load() < 5 || s.Restarts("panicky") < 2) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if s.Restarts("panicky") < 2 {
		t.Fatalf("panicking worker restarted %d times", s.Restarts("panicky"))
	}
	start := time.Now()
	if !s.Stop(5 * time.Second) {
		t.Fatal("workers did not stop")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("shutdown took longer than 5 s")
	}
}

type recorder struct {
	mu     sync.Mutex
	events []struct {
		name string
		data any
		at   time.Time
	}
}

func (r *recorder) Emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, struct {
		name string
		data any
		at   time.Time
	}{name, data, time.Now()})
}

func (r *recorder) count(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.events {
		if e.name == name {
			n++
		}
	}
	return n
}

func TestD10T2S3_DataChangedIsCoalesced(t *testing.T) {
	rec := &recorder{}
	c := NewCoalescer(rec, 100*time.Millisecond)
	start := time.Now()
	for i := 0; i < 1000; i++ {
		c.Add([]core.Change{{ResourceType: "batting_entries", IDs: []string{"id" + string(rune('a'+i%26))}, RootID: "m1"}})
		time.Sleep(time.Millisecond / 2)
	}
	time.Sleep(150 * time.Millisecond)
	elapsed := time.Since(start).Seconds()
	n := rec.count(EvDataChanged)
	if n == 0 {
		t.Fatal("no data:changed emitted")
	}
	if rate := float64(n) / elapsed; rate > 20 {
		t.Fatalf("%d events in %.2fs (%.1f/s) exceeds 20/s", n, elapsed, rate)
	}
	ev := rec.events[0].data.(core.Change)
	if ev.ResourceType != "batting_entries" || ev.RootID != "m1" || len(ev.IDs) == 0 {
		t.Fatalf("event payload %+v", ev)
	}
	c.Close()
}

func newKernel(t *testing.T) (*Kernel, *recorder) {
	t.Helper()
	root := t.TempDir()
	paths := platform.Paths{Root: root}
	settings, err := platform.LoadSettings(paths.Settings())
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	k := NewKernel(paths, settings, secretstore.NewMemory(), quietLog(), rec)
	t.Cleanup(k.Shutdown)
	return k, rec
}

func TestD2T4S1_HealthCheckBranches(t *testing.T) {
	ctx := context.Background()
	k, _ := newKernel(t)
	id, err := openDev(t, k, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if k.AuthState().State != StateReadyOffline || k.DBHealth().State != "ok" {
		t.Fatalf("state %+v %+v", k.AuthState(), k.DBHealth())
	}
	u, _ := k.User()
	if _, err := u.Env.CreateMaster(ctx, "ground", core.MasterInput{Name: "Green Park"}); err != nil {
		t.Fatal(err)
	}
	backups, _ := k.Paths.Backups(id)
	if _, err := u.DB.Backup(ctx, backups, store.BackupOptions{Kind: store.BackupManual, AppVersion: "t", Now: time.Now()}); err != nil {
		t.Fatal(err)
	}
	k.CloseUser()

	// Restart: opens normally, full check skipped after a clean close... and
	// reopening as a fresh kernel finds the profile from settings.
	k2 := NewKernel(k.Paths, k.Settings, secretstore.NewMemory(), quietLog(), nil)
	if err := k2.OpenUser(ctx, id, core.Session{UserID: id, Roles: []string{"user"}}); err != nil || k2.DBHealth().State != "ok" {
		t.Fatalf("reopen %v %+v", err, k2.DBHealth())
	}
	k2.CloseUser()

	// Missing database with backups → recovery, nothing created.
	dbPath, _ := k.Paths.UserDB(id)
	if err := os.Rename(dbPath, dbPath+".moved"); err != nil {
		t.Fatal(err)
	}
	k3 := NewKernel(k.Paths, k.Settings, secretstore.NewMemory(), quietLog(), nil)
	_ = k3.OpenUser(ctx, id, core.Session{UserID: id, Roles: []string{"user"}})
	if k3.AuthState().State != StateRecovery || k3.DBHealth().State != "corrupt" {
		t.Fatalf("missing-db state %+v %+v", k3.AuthState(), k3.DBHealth())
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatal("an empty database was created silently")
	}
	// Recovery: restore the latest backup.
	m, err := k3.RestoreLatestBackup(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != store.BackupManual || k3.AuthState().State != StateReadyOffline {
		t.Fatalf("restore %+v %+v", m, k3.AuthState())
	}
	u3, _ := k3.User()
	var n int
	_ = u3.DB.Reader().QueryRow("SELECT count(*) FROM grounds").Scan(&n)
	if n != 1 {
		t.Fatalf("restored grounds = %d", n)
	}
	k3.Shutdown()
}

func TestD2T4S2_CorruptionStopsWritesAndQuarantines(t *testing.T) {
	ctx := context.Background()
	k, _ := newKernel(t)
	id, err := openDev(t, k, ctx)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := k.User()
	for i := 0; i < 50; i++ {
		if _, err := u.Env.CreateMaster(ctx, "umpire", core.MasterInput{Name: "Umpire " + string(rune('A'+i%26)) + string(rune('a'+i/26))}); err != nil {
			t.Fatal(err)
		}
	}
	k.CloseUser()
	dbPath, _ := k.Paths.UserDB(id)
	// Flip bytes inside a b-tree page of the closed database.
	b, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for i := 4096 * 3; i < 4096*3+512 && i < len(b); i++ {
		b[i] ^= 0xA5
	}
	if err := os.WriteFile(dbPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	before, _, _ := store.HashFile(dbPath)
	k2 := NewKernel(k.Paths, k.Settings, secretstore.NewMemory(), quietLog(), nil)
	_ = k2.OpenUser(ctx, id, core.Session{UserID: id, Roles: []string{"user"}})
	if k2.AuthState().State != StateRecovery || k2.DBHealth().State != "corrupt" {
		t.Fatalf("corrupt db state %+v %+v", k2.AuthState(), k2.DBHealth())
	}
	if _, err := k2.User(); err == nil {
		t.Fatal("a corrupt database was left open for writes")
	}
	after, _, _ := store.HashFile(dbPath)
	if before != after {
		t.Fatal("the corrupt database was modified")
	}
	qdir, _ := k.Paths.Quarantine(id)
	q, err := Quarantine(dbPath, qdir, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if q.Files["upca.db"] != before {
		t.Fatal("quarantine copy is not byte-identical")
	}
	log, _ := k.Paths.RecoveryLog(id)
	if st, err := os.Stat(log); err != nil || st.Size() == 0 {
		t.Fatal("recovery.log not written")
	}
	_ = filepath.Join
}

func TestLogoutShowsLoginAndStaysSignedOut(t *testing.T) {
	ctx := context.Background()
	k, _ := newKernel(t)
	if _, err := openDev(t, k, ctx); err != nil {
		t.Fatal(err)
	}
	k.Logout(ctx)
	if k.AuthState().State != StateLoginRequired {
		t.Fatalf("after sign-out: %+v", k.AuthState())
	}
	if _, err := k.User(); err == nil {
		t.Fatal("data still open after sign-out")
	}
	k2 := NewKernel(k.Paths, k.Settings, secretstore.NewMemory(), quietLog(), nil)
	k2.Start(ctx)
	defer k2.Shutdown()
	if k2.AuthState().State != StateLoginRequired {
		t.Fatalf("restart after sign-out auto-signed in: %+v", k2.AuthState())
	}
	if _, err := k2.User(); err == nil {
		t.Fatal("a database opened without a session")
	}
}

// openDev opens a seeded user database directly, as if sign-in succeeded
// (tests only; the app opens data only after a verified session).
func openDev(t *testing.T, k *Kernel, ctx context.Context) (string, error) {
	t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	if err := k.OpenUser(ctx, id, core.Session{UserID: id, Roles: []string{"user"}}); err != nil {
		return "", err
	}
	u, _ := k.User()
	if err := devseed.Seed(ctx, u.DB, devseed.Options{UserID: id, UserName: "Dev"}); err != nil {
		return "", err
	}
	k.publishReady()
	return id, nil
}
