package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func openTemp(t *testing.T) *DB {
	t.Helper()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "upca.db"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func openMigrated(t *testing.T) *DB {
	t.Helper()
	db := openTemp(t)
	if err := db.Migrate(context.Background(), MigrateOptions{AppVersion: "test"}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestD2T1S2_PragmasReadBack(t *testing.T) {
	db := openTemp(t)
	ctx := context.Background()
	// Every reader connection was verified in Open; check the writer here too.
	var jm string
	var syncMode, fk int
	if err := db.writer.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&jm); err != nil || jm != "wal" {
		t.Fatalf("journal_mode %q %v", jm, err)
	}
	if err := db.writer.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&syncMode); err != nil || syncMode != 2 {
		t.Fatalf("synchronous %d %v", syncMode, err)
	}
	if err := db.writer.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys %d %v", fk, err)
	}
	// Readers are query_only.
	if _, err := db.Reader().ExecContext(ctx, "CREATE TABLE nope (x)"); err == nil {
		t.Fatal("reader accepted a write")
	}
}

func TestD2T1S2_ConcurrentReadersAndWriter(t *testing.T) {
	db := openTemp(t)
	ctx := context.Background()
	if err := db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, "CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT) STRICT")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const total = 10000
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < total/10; i++ {
			if err := db.Write(ctx, func(tx Tx) error {
				for j := 0; j < 10; j++ {
					if _, err := tx.ExecContext(ctx, "INSERT INTO t (v) VALUES (?)", "x"); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				errs <- err
				return
			}
		}
	}()
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				if err := db.Read(ctx, func(q *sql.DB) error {
					var n int
					return q.QueryRowContext(ctx, "SELECT count(*) FROM t").Scan(&n)
				}); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("operation failed: %v", err)
	}
	var n int
	_ = db.Reader().QueryRowContext(ctx, "SELECT count(*) FROM t").Scan(&n)
	if n != total {
		t.Fatalf("rows = %d, want %d", n, total)
	}
}

func TestD2T1S2_TimedOutTransactionRollsBack(t *testing.T) {
	db := openTemp(t)
	ctx := context.Background()
	_ = db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, "CREATE TABLE t (v INTEGER) STRICT")
		return err
	})
	err := db.WriteTimeout(ctx, 50*time.Millisecond, func(tx Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)"); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		_, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (2)")
		return err
	})
	if !IsBusy(err) || !errors.Is(err, ErrTxTimeout) {
		t.Fatalf("want busy timeout, got %v", err)
	}
	var n int
	_ = db.Reader().QueryRowContext(ctx, "SELECT count(*) FROM t").Scan(&n)
	if n != 0 {
		t.Fatalf("timed-out transaction left %d rows", n)
	}
	// The writer is usable afterwards.
	if err := db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (3)")
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestD2T1S2_RunningLockMarksUncleanExit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "upca.db")
	db, err := Open(context.Background(), path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if db.UncleanExit() {
		t.Fatal("fresh open flagged unclean")
	}
	_ = db.CloseAbruptly() // simulate a crash: running.lock stays
	db2, err := Open(context.Background(), path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !db2.UncleanExit() {
		t.Fatal("unclean exit not detected")
	}
	if err := db2.Close(); err != nil {
		t.Fatal(err)
	}
	db3, _ := Open(context.Background(), path, Options{})
	defer db3.Close()
	if db3.UncleanExit() {
		t.Fatal("clean close still flagged")
	}
}

// logicalHash hashes schema and every row, like comparing .dump output.
func logicalHash(t *testing.T, db *DB) string {
	t.Helper()
	ctx := context.Background()
	h := sha256.New()
	rows, err := db.Reader().QueryContext(ctx, "SELECT type, name, coalesce(sql,'') FROM sqlite_master ORDER BY type, name")
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var typ, name, s string
		_ = rows.Scan(&typ, &name, &s)
		fmt.Fprintln(h, typ, name, s)
		if typ == "table" && !strings.HasPrefix(name, "sqlite_") {
			tables = append(tables, name)
		}
	}
	_ = rows.Close()
	for _, tb := range tables {
		r, err := db.Reader().QueryContext(ctx, "SELECT * FROM \""+tb+"\" ORDER BY rowid")
		if err != nil {
			// WITHOUT ROWID or no rowid: fall back to unordered
			r, err = db.Reader().QueryContext(ctx, "SELECT * FROM \""+tb+"\"")
			if err != nil {
				t.Fatal(err)
			}
		}
		cols, _ := r.Columns()
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		for r.Next() {
			_ = r.Scan(ptrs...)
			fmt.Fprintln(h, tb, vals)
		}
		_ = r.Close()
	}
	var uv int
	_ = db.Reader().QueryRowContext(ctx, "PRAGMA user_version").Scan(&uv)
	fmt.Fprintln(h, "user_version", uv)
	return hex.EncodeToString(h.Sum(nil))
}

func TestD2T2S1_MigrationRunner(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	ms, err := Migrations()
	if err != nil {
		t.Fatal(err)
	}
	// Fresh apply.
	if err := db.migrate(ctx, ms, MigrateOptions{AppVersion: "t"}); err != nil {
		t.Fatal(err)
	}
	if v, _ := db.SchemaVersion(ctx); v != len(ms) {
		t.Fatalf("user_version %d, want %d", v, len(ms))
	}
	before := logicalHash(t, db)
	// Re-run is a no-op.
	called := false
	if err := db.migrate(ctx, ms, MigrateOptions{AppVersion: "t", BeforeMigrate: func(context.Context, int, int) error { called = true; return nil }}); err != nil {
		t.Fatal(err)
	}
	if called || logicalHash(t, db) != before {
		t.Fatal("re-run changed something")
	}
	// Changed checksum refuses.
	changed := append([]Migration(nil), ms...)
	changed[0].Checksum = "deadbeef"
	if err := db.migrate(ctx, changed, MigrateOptions{}); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want checksum mismatch, got %v", err)
	}
	// A failing migration leaves the database identical, and the backup hook ran first.
	bad := append(append([]Migration(nil), ms...), Migration{Version: len(ms) + 1, Name: "bad", SQL: "CREATE TABLE ok_part (x INTEGER) STRICT; INSERT INTO nope VALUES (1);", Checksum: "x"})
	hookRan := false
	err = db.migrate(ctx, bad, MigrateOptions{BeforeMigrate: func(_ context.Context, from, to int) error {
		hookRan = from == len(ms) && to == len(ms)+1
		return nil
	}})
	if err == nil || !hookRan {
		t.Fatalf("bad migration: err=%v hookRan=%v", err, hookRan)
	}
	if logicalHash(t, db) != before {
		t.Fatal("failed migration changed the database")
	}
	// No verified backup, no migration.
	err = db.migrate(ctx, bad, MigrateOptions{BeforeMigrate: func(context.Context, int, int) error { return errors.New("disk full") }})
	if !errors.Is(err, ErrBackupRequired) || logicalHash(t, db) != before {
		t.Fatalf("migration ran without backup: %v", err)
	}
	// Newer schema opens read-only.
	if err := db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, "PRAGMA user_version = 99")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.migrate(ctx, ms, MigrateOptions{}); !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("want newer schema, got %v", err)
	}
	if err := db.Write(ctx, func(Tx) error { return nil }); !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("writes not refused: %v", err)
	}
}

func TestD2T2S3_LocalRevisionsAppendOnly(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()
	if err := db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO local_revisions (match_id, entity_type, entity_id, operation, changed_fields, user_id, created_at)
			VALUES ('m', 'matches', 'm', 'update', '["x"]', 'u', 'now')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"UPDATE local_revisions SET user_id = 'x'", "DELETE FROM local_revisions"} {
		err := db.Write(ctx, func(tx Tx) error { _, err := tx.ExecContext(ctx, q); return err })
		if err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Fatalf("%s: want append-only abort, got %v", q, err)
		}
	}
}

func TestD2T2S3_DashboardQueriesUseIndexes(t *testing.T) {
	db := openMigrated(t)
	ctx := context.Background()
	cases := map[string]string{
		"SELECT id FROM matches WHERE deleted_at IS NULL ORDER BY match_date DESC LIMIT 50":             "matches_date",
		"SELECT id FROM matches WHERE status = 'draft' ORDER BY match_date DESC LIMIT 50":               "matches_status_date",
		"SELECT id FROM matches WHERE tournament_id = 'x' ORDER BY match_date DESC":                     "matches_tournament_date",
		"SELECT id FROM players WHERE display_name LIKE 'ab%' COLLATE NOCASE ORDER BY display_name LIMIT 50": "players_display_name",
		"SELECT mutation_id FROM outbox WHERE status = 'pending' ORDER BY seq":                          "outbox_status_seq",
	}
	for q, idx := range cases {
		rows, err := db.Reader().QueryContext(ctx, "EXPLAIN QUERY PLAN "+q)
		if err != nil {
			t.Fatal(err)
		}
		var plan strings.Builder
		for rows.Next() {
			var id, parent, notused int
			var detail string
			_ = rows.Scan(&id, &parent, &notused, &detail)
			plan.WriteString(detail + "\n")
		}
		_ = rows.Close()
		if !strings.Contains(plan.String(), idx) {
			t.Errorf("%s\nplan does not use %s:\n%s", q, idx, plan.String())
		}
	}
}
