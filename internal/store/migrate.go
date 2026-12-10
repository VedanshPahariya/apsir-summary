package store

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Migration is one embedded, numbered .sql file.
type Migration struct {
	Version  int
	Name     string
	SQL      string
	Checksum string
}

var (
	// ErrChecksumMismatch means an applied migration file changed: a developer
	// error that must stop startup.
	ErrChecksumMismatch = errors.New("an applied migration was modified")
	// ErrNewerSchema means the database was written by a newer app version.
	ErrNewerSchema = errors.New("this data was saved by a newer version of the app")
	// ErrBackupRequired means the pre-migration backup failed, so no migration ran.
	ErrBackupRequired = errors.New("pre-migration backup failed; migration not run")
)

// Migrations returns the embedded migrations in order.
func Migrations() ([]Migration, error) { return loadMigrations(migrationFS) }

func loadMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.Glob(fsys, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	var out []Migration
	for _, p := range entries {
		base := p[strings.LastIndex(p, "/")+1:]
		num, name, ok := strings.Cut(strings.TrimSuffix(base, ".sql"), "_")
		if !ok {
			return nil, fmt.Errorf("migration %s: name must be NNNN_name.sql", base)
		}
		v, err := strconv.Atoi(num)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("migration %s: bad number", base)
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil, err
		}
		// Hash with LF line endings so a CRLF checkout never looks like an
		// edited migration (which would stop startup).
		text := strings.ReplaceAll(string(b), "\r\n", "\n")
		sum := sha256.Sum256([]byte(text))
		out = append(out, Migration{Version: v, Name: name, SQL: text, Checksum: hex.EncodeToString(sum[:])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	for i, m := range out {
		if m.Version != i+1 {
			return nil, fmt.Errorf("migrations must be numbered 1..n without gaps; found %d at position %d", m.Version, i+1)
		}
	}
	return out, nil
}

// LatestVersion is the newest embedded migration number.
func LatestVersion() int {
	ms, err := Migrations()
	if err != nil || len(ms) == 0 {
		return 0
	}
	return ms[len(ms)-1].Version
}

// MigrateOptions configure Migrate.
type MigrateOptions struct {
	AppVersion string
	// BeforeMigrate runs when migrations are pending on a database that
	// already has a schema (from > 0). It must take and verify a
	// pre-migration backup; an error stops migration (Section 5.3).
	BeforeMigrate func(ctx context.Context, from, to int) error
	// Now is injectable for tests.
	Now func() time.Time
}

// SchemaVersion returns PRAGMA user_version.
func (db *DB) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := db.reader.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, classify(err)
}

// Migrate applies pending embedded migrations.
func (db *DB) Migrate(ctx context.Context, opts MigrateOptions) error {
	ms, err := Migrations()
	if err != nil {
		return err
	}
	return db.migrate(ctx, ms, opts)
}

func (db *DB) migrate(ctx context.Context, ms []Migration, opts MigrateOptions) error {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if db.writer == nil {
		return ErrReadOnly
	}
	if _, err := db.writer.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, name TEXT NOT NULL, checksum TEXT NOT NULL,
		applied_at TEXT NOT NULL, app_version TEXT NOT NULL) STRICT`); err != nil {
		return classify(fmt.Errorf("create schema_migrations: %w", err))
	}
	applied := map[int]string{}
	rows, err := db.writer.QueryContext(ctx, "SELECT version, checksum FROM schema_migrations")
	if err != nil {
		return classify(err)
	}
	maxApplied := 0
	for rows.Next() {
		var v int
		var c string
		if err := rows.Scan(&v, &c); err != nil {
			_ = rows.Close()
			return classify(err)
		}
		applied[v] = c
		if v > maxApplied {
			maxApplied = v
		}
	}
	if err := rows.Close(); err != nil {
		return classify(err)
	}
	if err := rows.Err(); err != nil {
		return classify(err)
	}
	latest := 0
	if len(ms) > 0 {
		latest = ms[len(ms)-1].Version
	}
	var userVersion int
	if err := db.writer.QueryRowContext(ctx, "PRAGMA user_version").Scan(&userVersion); err != nil {
		return classify(err)
	}
	if maxApplied > latest || userVersion > latest {
		db.SetReadOnly(ErrNewerSchema)
		return ErrNewerSchema
	}
	for _, m := range ms {
		if c, ok := applied[m.Version]; ok && c != m.Checksum {
			return fmt.Errorf("%w: %04d_%s", ErrChecksumMismatch, m.Version, m.Name)
		}
	}
	var pending []Migration
	for _, m := range ms {
		if _, ok := applied[m.Version]; !ok {
			pending = append(pending, m)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	if maxApplied > 0 && opts.BeforeMigrate != nil {
		if err := opts.BeforeMigrate(ctx, maxApplied, latest); err != nil {
			return fmt.Errorf("%w: %v", ErrBackupRequired, err)
		}
	}
	for _, m := range pending {
		if err := db.applyOne(ctx, m, opts); err != nil {
			return fmt.Errorf("migration %04d_%s: %w", m.Version, m.Name, err)
		}
	}
	return nil
}

func (db *DB) applyOne(ctx context.Context, m Migration, opts MigrateOptions) error {
	return db.WriteTimeout(ctx, 2*time.Minute, func(tx Tx) error {
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
		if err != nil {
			return err
		}
		bad := rows.Next()
		if err := rows.Close(); err != nil {
			return err
		}
		if bad {
			return errors.New("foreign_key_check failed after migration")
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, name, checksum, applied_at, app_version) VALUES (?, ?, ?, ?, ?)",
			m.Version, m.Name, m.Checksum, opts.Now().UTC().Format(time.RFC3339Nano), opts.AppVersion); err != nil {
			return err
		}
		// PRAGMA cannot take bound parameters; Version is an int from our own file name.
		_, err = tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(m.Version))
		return err
	})
}
