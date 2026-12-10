package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestD2T3S1_BackupWhileWriting(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()
	_ = db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, "CREATE TABLE commits (n INTEGER PRIMARY KEY) STRICT")
		return err
	})
	var stop atomic.Bool
	done := make(chan error, 1)
	go func() {
		n := 0
		for !stop.Load() {
			n++
			if err := db.Write(ctx, func(tx Tx) error {
				_, err := tx.ExecContext(ctx, "INSERT INTO commits (n) VALUES (?)", n)
				return err
			}); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	time.Sleep(100 * time.Millisecond)
	dir := filepath.Join(t.TempDir(), "backups")
	m, err := db.Backup(ctx, dir, BackupOptions{Kind: BackupManual, AppVersion: "t", Now: time.Now()})
	stop.Store(true)
	if werr := <-done; werr != nil {
		t.Fatal(werr)
	}
	if err != nil {
		t.Fatal(err)
	}
	sum, size, _ := HashFile(m.Path(dir))
	if sum != m.SHA256 || size != m.SizeBytes || m.VerifyResult != "ok" {
		t.Fatalf("manifest does not match file: %+v", m)
	}
	// Unbroken prefix: rows 1..max with no gap.
	b, _ := sql.Open(driverName, "file:"+filepath.ToSlash(m.Path(dir))+"?mode=ro")
	defer b.Close()
	var cnt, max int
	if err := b.QueryRow("SELECT count(*), coalesce(max(n),0) FROM commits").Scan(&cnt, &max); err != nil {
		t.Fatal(err)
	}
	if cnt != max || cnt == 0 {
		t.Fatalf("backup is not a prefix: count %d max %d", cnt, max)
	}
	// The manifest on disk lists it.
	list, _ := ListBackups(dir)
	if len(list) != 1 || list[0].ID != m.ID {
		t.Fatalf("list = %+v", list)
	}
	if _, err := os.Stat(m.Path(dir) + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("temp file left behind")
	}
}

func fakeBackup(t *testing.T, dir string, kind BackupKind, at time.Time, verify string) {
	t.Helper()
	name := fmt.Sprintf("upca-%s-%s.db", kind, at.UTC().Format("20060102T150405Z"))
	_ = os.MkdirAll(dir, 0o700)
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(Manifest{ID: name, Kind: kind, File: name, CreatedAt: at, VerifyResult: verify})
	_ = os.WriteFile(filepath.Join(dir, name+".json"), b, 0o600)
}

func TestD2T3S2_RetentionAndSchedule(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for h := 0; h < 30; h++ {
		fakeBackup(t, dir, BackupHourly, start.Add(time.Duration(h)*time.Hour), "ok")
	}
	for d := 0; d < 20; d++ {
		fakeBackup(t, dir, BackupDaily, start.Add(time.Duration(d)*24*time.Hour+time.Minute), "ok")
	}
	for i := 0; i < 8; i++ {
		fakeBackup(t, dir, BackupPreMigration, start.Add(time.Duration(i)*time.Minute+2*time.Second), "ok")
	}
	for i := 0; i < 3; i++ {
		fakeBackup(t, dir, BackupManual, start.Add(time.Duration(i)*time.Second+3*time.Millisecond*1000), "ok")
	}
	if _, err := Prune(dir); err != nil {
		t.Fatal(err)
	}
	list, _ := ListBackups(dir)
	got := map[BackupKind]int{}
	for _, m := range list {
		got[m.Kind]++
	}
	want := map[BackupKind]int{BackupHourly: 24, BackupDaily: 14, BackupPreMigration: 5, BackupManual: 3}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%s kept %d, want %d", k, got[k], n)
		}
	}
	// The newest good backup is never deleted, even when newer ones failed verification.
	dir2 := t.TempDir()
	fakeBackup(t, dir2, BackupPreMigration, start, "ok")
	for i := 1; i <= 7; i++ {
		fakeBackup(t, dir2, BackupPreMigration, start.Add(time.Duration(i)*time.Hour), "failed")
	}
	_, _ = Prune(dir2)
	list, _ = ListBackups(dir2)
	foundGood := false
	for _, m := range list {
		if m.VerifyResult == "ok" {
			foundGood = true
		}
	}
	if !foundGood {
		t.Fatal("the only good backup was pruned")
	}
	// Schedule.
	now := start.Add(100 * time.Hour)
	recent := []Manifest{{Kind: BackupHourly, CreatedAt: now.Add(-30 * time.Minute)}, {Kind: BackupDaily, CreatedAt: now.Add(-2 * time.Hour)}}
	if d := Due(now, recent, true); len(d) != 0 {
		t.Fatalf("due too early: %v", d)
	}
	old := []Manifest{{Kind: BackupHourly, CreatedAt: now.Add(-61 * time.Minute)}, {Kind: BackupDaily, CreatedAt: now.Add(-25 * time.Hour)}}
	if d := Due(now, old, true); len(d) != 2 {
		t.Fatalf("due = %v", d)
	}
	if d := Due(now, old, false); len(d) != 1 || d[0] != BackupDaily {
		t.Fatalf("hourly must wait for changes: %v", d)
	}
}

func TestD2T3S2_LowDiskSkipsBackup(t *testing.T) {
	db := openMigrated(t)
	_, err := db.Backup(context.Background(), t.TempDir(), BackupOptions{Kind: BackupHourly, Now: time.Now(),
		FreeSpace: func(string) (uint64, error) { return 10, nil }})
	if !errors.Is(err, ErrLowDisk) {
		t.Fatalf("want low disk, got %v", err)
	}
}

func TestD2T3S3_ExportAndRestore(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	live := filepath.Join(root, "upca.db")
	db, err := Open(ctx, live, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, MigrateOptions{AppVersion: "t"}); err != nil {
		t.Fatal(err)
	}
	seedFixture(t, db)
	backups := filepath.Join(root, "backups")
	want := logicalHash(t, db) // state at backup time (Backup then adds its own catalog row)
	m, err := db.Backup(ctx, backups, BackupOptions{Kind: BackupManual, AppVersion: "t", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}

	exported, err := ExportBackup(backups, m, filepath.Join(root, "usb"))
	if err != nil {
		t.Fatal(err)
	}
	if s, _, _ := HashFile(exported); s != m.SHA256 {
		t.Fatal("export differs")
	}

	// "Damage" the live data after the backup.
	_ = db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM matches")
		return err
	})
	if logicalHash(t, db) == want {
		t.Fatal("damage had no effect")
	}
	// pre_restore backup of the current state, then prepare, close, swap.
	if _, err := db.Backup(ctx, backups, BackupOptions{Kind: BackupPreRestore, AppVersion: "t", Now: time.Now().Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	prepared, err := PrepareRestore(ctx, backups, m, live)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	park := filepath.Join(root, "quarantine", "pre-restore")
	if err := SwapIn(prepared, live, park); err != nil {
		t.Fatal(err)
	}
	db2, err := Open(ctx, live, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	if err := db2.Migrate(ctx, MigrateOptions{AppVersion: "t"}); err != nil {
		t.Fatal(err)
	}
	if logicalHash(t, db2) != want {
		t.Fatal("restored content differs from the backup")
	}
	if _, err := os.Stat(filepath.Join(park, "upca.db")); err != nil {
		t.Fatal("old database was not kept")
	}
	list, _ := ListBackups(backups)
	kinds := map[BackupKind]bool{}
	for _, b := range list {
		kinds[b.Kind] = true
	}
	if !kinds[BackupPreRestore] {
		t.Fatal("no pre_restore backup")
	}
	// A tampered backup is refused.
	_ = os.WriteFile(m.Path(backups), []byte("tampered"), 0o600)
	if _, err := PrepareRestore(ctx, backups, m, live); !errors.Is(err, ErrBackupMismatch) {
		t.Fatalf("tampered backup: %v", err)
	}
}
