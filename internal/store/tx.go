package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrTxTimeout means a transaction exceeded its deadline and was rolled back.
var ErrTxTimeout = errors.New("transaction timed out")

// Tx is the write transaction handed to commands. It is a plain *sql.Tx on the
// single writer connection, opened with BEGIN IMMEDIATE.
type Tx = *sql.Tx

// Write runs fn in one BEGIN IMMEDIATE transaction with a deadline (default
// 5 s). It returns nil only after COMMIT succeeded: callers may report the
// write as durable exactly when Write returns nil. Any error or panic rolls
// back. No network call may happen inside fn.
func (db *DB) Write(ctx context.Context, fn func(tx Tx) error) error {
	return db.WriteTimeout(ctx, DefaultTxTimeout, fn)
}

// WriteTimeout is Write with an explicit deadline (long jobs such as a
// snapshot page or migration pass a larger value).
func (db *DB) WriteTimeout(ctx context.Context, timeout time.Duration, fn func(tx Tx) error) (err error) {
	if reason := db.WriteRefusal(); reason != nil {
		return reason
	}
	if db.writer == nil {
		return ErrReadOnly
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	tx, err := db.writer.BeginTx(ctx, nil)
	if err != nil {
		return db.txErr(ctx, fmt.Errorf("begin: %w", err))
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return db.txErr(ctx, err)
	}
	if err := tx.Commit(); err != nil {
		return db.txErr(ctx, fmt.Errorf("commit: %w", err))
	}
	return nil
}

func (db *DB) txErr(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &Error{Kind: KindBusy, Err: fmt.Errorf("%w: %v", ErrTxTimeout, err)}
	}
	err = classify(err)
	if IsCorrupt(err) {
		db.markCorrupt(err)
	}
	return err
}

// Read runs fn on the query_only pool, retrying SQLITE_BUSY three times with
// backoff before returning a busy error (Section 5.1).
func (db *DB) Read(ctx context.Context, fn func(q *sql.DB) error) error {
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		err = classify(fn(db.reader))
		if !IsBusy(err) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(25<<attempt) * time.Millisecond):
		}
	}
	if IsCorrupt(err) {
		db.markCorrupt(err)
	}
	return err
}

// OnCorrupt is called once when SQLITE_CORRUPT / NOTADB is first seen. The
// app layer sets it to stop writes and emit db:health "corrupt".
func (db *DB) SetOnCorrupt(f func(error)) {
	db.mu.Lock()
	db.onCorrupt = f
	db.mu.Unlock()
}

func (db *DB) markCorrupt(err error) {
	db.mu.Lock()
	first := !db.corrupt
	db.corrupt = true
	db.readOnly = fmt.Errorf("%w: database is damaged", ErrReadOnly)
	f := db.onCorrupt
	db.mu.Unlock()
	if first && f != nil {
		f(err)
	}
}

// Corrupt reports whether corruption was detected in this session.
func (db *DB) Corrupt() bool {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.corrupt
}
