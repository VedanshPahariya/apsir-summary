// Package store owns the per-user SQLite database: open, pragmas, migrations,
// the transaction helper, backup, integrity and recovery (Sections 4–5).
//
// Durability policy (verified at open, never relaxed without owner approval):
// journal_mode=WAL, synchronous=FULL, foreign_keys=ON on every connection.
// One writer connection (MaxOpenConns=1, BEGIN IMMEDIATE via _txlock) does
// every write; a pool of 4 query_only readers serves reads. modernc.org/sqlite
// runs each DSN _pragma on every new connection; Open still reads them back on
// every pooled connection.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

const driverName = "sqlite"

// Tunables (Section 2.5).
const (
	BusyTimeoutMS     = 5000
	WALAutoCheckpoint = 1000
	ReaderPoolSize    = 4
	DefaultTxTimeout  = 5 * time.Second
)

// ErrConfigInvalid means a durability pragma did not read back as required.
var ErrConfigInvalid = errors.New("database configuration is not durable")

// ErrReadOnly means writes are refused (newer schema, corruption, config).
var ErrReadOnly = errors.New("database is read-only")

// DB is the handle to one user's database.
type DB struct {
	path   string
	writer *sql.DB
	reader *sql.DB

	mu          sync.RWMutex
	readOnly    error // non-nil: writes refused with this reason
	uncleanExit bool  // running.lock was present at open
	corrupt     bool
	onCorrupt   func(error)
}

// Options configure Open.
type Options struct {
	// ReadOnly opens without the writer (inspection, quarantine salvage).
	ReadOnly bool
}

func dsn(path string, writer bool) string {
	q := url.Values{}
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", BusyTimeoutMS))
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(FULL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", fmt.Sprintf("wal_autocheckpoint(%d)", WALAutoCheckpoint))
	q.Add("_pragma", "temp_store(MEMORY)")
	q.Add("_pragma", "cache_size(-20000)")
	q.Add("_pragma", "trusted_schema(OFF)")
	q.Add("_pragma", "cell_size_check(ON)")
	if writer {
		q.Set("_txlock", "immediate")
	} else {
		q.Add("_pragma", "query_only(1)")
	}
	// Forward slashes keep the file: URI valid on Windows.
	return "file:" + filepath.ToSlash(path) + "?" + q.Encode()
}

// Open opens (creating if needed) the database at path, verifies pragmas on
// every connection and writes running.lock. It does not migrate; callers run
// Migrate next so a pre-migration backup can be taken first.
func Open(ctx context.Context, path string, opts Options) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create database folder: %w", err)
	}
	db := &DB{path: path}

	reader, err := sql.Open(driverName, dsn(path, false))
	if err != nil {
		return nil, fmt.Errorf("open reader: %w", err)
	}
	reader.SetMaxOpenConns(ReaderPoolSize)
	reader.SetMaxIdleConns(ReaderPoolSize)
	reader.SetConnMaxLifetime(0)
	db.reader = reader

	if !opts.ReadOnly {
		w, err := sql.Open(driverName, dsn(path, true))
		if err != nil {
			_ = reader.Close()
			return nil, fmt.Errorf("open writer: %w", err)
		}
		w.SetMaxOpenConns(1)
		w.SetMaxIdleConns(1)
		w.SetConnMaxLifetime(0)
		db.writer = w
		// The writer must open first so a new file is created and put in WAL
		// mode before query_only readers touch it.
		if err := w.PingContext(ctx); err != nil {
			_ = db.closePools()
			return nil, classify(fmt.Errorf("open database: %w", err))
		}
	} else {
		db.readOnly = ErrReadOnly
	}

	if err := db.verifyPragmas(ctx); err != nil {
		_ = db.closePools()
		return nil, err
	}

	if !opts.ReadOnly {
		lock := db.lockPath()
		if _, err := os.Stat(lock); err == nil {
			db.uncleanExit = true
		}
		if err := writeFileSync(lock, []byte(time.Now().UTC().Format(time.RFC3339Nano))); err != nil {
			_ = db.closePools()
			return nil, fmt.Errorf("write running.lock: %w", err)
		}
	}
	return db, nil
}

func (db *DB) lockPath() string { return filepath.Join(filepath.Dir(db.path), "running.lock") }

// Path is the database file path.
func (db *DB) Path() string { return db.path }

// UncleanExit reports whether running.lock was found at open.
func (db *DB) UncleanExit() bool { return db.uncleanExit }

// Reader returns the query_only pool. Never use it for writes.
func (db *DB) Reader() *sql.DB { return db.reader }

// SetReadOnly refuses further writes with reason (nil re-enables writes).
func (db *DB) SetReadOnly(reason error) {
	db.mu.Lock()
	db.readOnly = reason
	db.mu.Unlock()
}

// WriteRefusal returns the reason writes are refused, or nil.
func (db *DB) WriteRefusal() error {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.readOnly
}

type pragmaRow struct {
	name string
	want string
}

var requiredPragmas = []pragmaRow{
	{"journal_mode", "wal"},
	{"synchronous", "2"}, // FULL
	{"foreign_keys", "1"},
	{"trusted_schema", "0"},
}

func (db *DB) verifyPragmas(ctx context.Context) error {
	check := func(label string, q interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}) error {
		for _, p := range requiredPragmas {
			var got string
			if err := q.QueryRowContext(ctx, "PRAGMA "+p.name).Scan(&got); err != nil {
				return classify(fmt.Errorf("%s: read pragma %s: %w", label, p.name, err))
			}
			if strings.ToLower(got) != p.want {
				return fmt.Errorf("%w: %s %s = %q, want %q", ErrConfigInvalid, label, p.name, got, p.want)
			}
		}
		var busy int
		if err := q.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busy); err != nil {
			return classify(err)
		}
		if busy < BusyTimeoutMS {
			return fmt.Errorf("%w: %s busy_timeout = %d", ErrConfigInvalid, label, busy)
		}
		return nil
	}
	if db.writer != nil {
		if err := check("writer", db.writer); err != nil {
			return err
		}
	}
	// Pin every reader connection at once so each pooled connection is checked.
	conns := make([]*sql.Conn, 0, ReaderPoolSize)
	defer func() {
		for _, c := range conns {
			_ = c.Close()
		}
	}()
	for i := 0; i < ReaderPoolSize; i++ {
		c, err := db.reader.Conn(ctx)
		if err != nil {
			return classify(fmt.Errorf("reader %d: %w", i, err))
		}
		conns = append(conns, c)
	}
	for i, c := range conns {
		if err := check(fmt.Sprintf("reader %d", i), c); err != nil {
			return err
		}
		var qo int
		if err := c.QueryRowContext(ctx, "PRAGMA query_only").Scan(&qo); err != nil || qo != 1 {
			return fmt.Errorf("%w: reader %d query_only = %d (%v)", ErrConfigInvalid, i, qo, err)
		}
	}
	return nil
}

// Checkpoint runs wal_checkpoint(mode) on the writer: PASSIVE periodically,
// TRUNCATE at clean shutdown.
func (db *DB) Checkpoint(ctx context.Context, mode string) error {
	if db.writer == nil {
		return nil
	}
	switch mode {
	case "PASSIVE", "FULL", "RESTART", "TRUNCATE":
	default:
		return fmt.Errorf("bad checkpoint mode %q", mode)
	}
	var busy, logFrames, checkpointed int
	err := db.writer.QueryRowContext(ctx, "PRAGMA wal_checkpoint("+mode+")").Scan(&busy, &logFrames, &checkpointed)
	return classify(err)
}

// Close checkpoints (TRUNCATE), closes both pools and removes running.lock.
// Committed transactions are already durable; the checkpoint is maintenance.
func (db *DB) Close() error {
	var errs []error
	if db.writer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := db.Checkpoint(ctx, "TRUNCATE"); err != nil {
			errs = append(errs, fmt.Errorf("checkpoint: %w", err))
		}
		cancel()
	}
	if err := db.closePools(); err != nil {
		errs = append(errs, err)
	}
	if db.writer != nil {
		if err := os.Remove(db.lockPath()); err != nil && !os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("remove running.lock: %w", err))
		}
	}
	return errors.Join(errs...)
}

// CloseAbruptly closes handles without checkpoint or removing running.lock.
// Used by recovery when the database is suspected broken, and by tests.
func (db *DB) CloseAbruptly() error { return db.closePools() }

func (db *DB) closePools() error {
	var errs []error
	if db.reader != nil {
		if err := db.reader.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close reader: %w", err))
		}
	}
	if db.writer != nil {
		if err := db.writer.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close writer: %w", err))
		}
	}
	return errors.Join(errs...)
}

// writeFileSync writes data to path via a temp file, fsync and rename.
func writeFileSync(path string, data []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
