package store

import (
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Kind classifies SQLite failures into product states (CLAUDE.md: disk-full,
// I/O, read-only, lock and corruption are real states, not generic errors).
type Kind string

// Error kinds.
const (
	KindBusy       Kind = "busy"
	KindCorrupt    Kind = "corrupt"
	KindFull       Kind = "full"
	KindIO         Kind = "io"
	KindReadOnly   Kind = "read_only"
	KindConstraint Kind = "constraint"
	KindOther      Kind = "other"
)

// Error wraps a SQLite error with its kind. Messages never reach the UI; the
// bindings map Kind to an AppError code.
type Error struct {
	Kind Kind
	Code int
	Err  error
}

func (e *Error) Error() string { return fmt.Sprintf("sqlite %s (%d): %v", e.Kind, e.Code, e.Err) }
func (e *Error) Unwrap() error { return e.Err }

// KindOf returns the kind of err, or "" when it is not a SQLite error.
func KindOf(err error) Kind {
	var se *Error
	if errors.As(err, &se) {
		return se.Kind
	}
	return ""
}

// IsCorrupt reports SQLITE_CORRUPT / SQLITE_NOTADB.
func IsCorrupt(err error) bool { return KindOf(err) == KindCorrupt }

// IsBusy reports SQLITE_BUSY / SQLITE_LOCKED or a timed-out transaction.
func IsBusy(err error) bool { return KindOf(err) == KindBusy }

// classify wraps driver errors with a Kind; other errors pass through.
func classify(err error) error {
	if err == nil {
		return nil
	}
	var already *Error
	if errors.As(err, &already) {
		return err
	}
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return err
	}
	code := se.Code()
	k := KindOther
	switch code & 0xff {
	case sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED:
		k = KindBusy
	case sqlite3.SQLITE_CORRUPT, sqlite3.SQLITE_NOTADB:
		k = KindCorrupt
	case sqlite3.SQLITE_FULL:
		k = KindFull
	case sqlite3.SQLITE_IOERR, sqlite3.SQLITE_CANTOPEN:
		k = KindIO
	case sqlite3.SQLITE_READONLY:
		k = KindReadOnly
	case sqlite3.SQLITE_CONSTRAINT:
		k = KindConstraint
	}
	return &Error{Kind: k, Code: code, Err: err}
}
