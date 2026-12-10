package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BackupKind is a backup category (Q-D8).
type BackupKind string

// Backup kinds.
const (
	BackupHourly       BackupKind = "hourly"
	BackupDaily        BackupKind = "daily"
	BackupPreMigration BackupKind = "pre_migration"
	BackupManual       BackupKind = "manual"
	BackupPreRestore   BackupKind = "pre_restore"
)

// Retention keeps this many newest backups per kind; 0 = keep all (Q-D8).
var Retention = map[BackupKind]int{
	BackupHourly:       24,
	BackupDaily:        14,
	BackupPreMigration: 5,
	BackupPreRestore:   5,
	BackupManual:       0,
}

// MainTables are counted in every manifest and verification.
var MainTables = []string{"tournaments", "players", "teams", "team_players", "matches", "innings",
	"batting_entries", "bowling_entries", "fall_of_wickets", "outbox", "local_revisions"}

// Manifest is the JSON file written next to each backup; it, not the
// database, is the source of truth for backups (Section 4.5).
type Manifest struct {
	ID            string         `json:"id"`
	Kind          BackupKind     `json:"kind"`
	File          string         `json:"file"`
	CreatedAt     time.Time      `json:"created_at"`
	SHA256        string         `json:"sha256"`
	SizeBytes     int64          `json:"size_bytes"`
	SchemaVersion int            `json:"schema_version"`
	AppVersion    string         `json:"app_version"`
	RowCounts     map[string]int `json:"row_counts"`
	VerifyResult  string         `json:"verify_result"`
}

// Path is the backup's full path given its folder.
func (m Manifest) Path(dir string) string { return filepath.Join(dir, m.File) }

// ErrLowDisk means free space is below twice the database size.
var ErrLowDisk = errors.New("not enough free disk space for a backup")

// BackupOptions configure one backup.
type BackupOptions struct {
	Kind       BackupKind
	AppVersion string
	Now        time.Time
	// FreeSpace returns free bytes on the volume holding dir; nil skips the check.
	FreeSpace func(dir string) (uint64, error)
}

// Backup takes a consistent online backup with VACUUM INTO on a dedicated
// read connection (it reads one snapshot, includes committed WAL content and
// never blocks the writer), fsyncs it, hashes it, verifies it read-only, then
// renames it into place and writes the manifest. A backup counts only when
// every step succeeded.
func (db *DB) Backup(ctx context.Context, dir string, opts BackupOptions) (Manifest, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Manifest{}, fmt.Errorf("create backup folder: %w", err)
	}
	if opts.FreeSpace != nil {
		size := fileSize(db.path) + fileSize(db.path+"-wal")
		free, err := opts.FreeSpace(dir)
		if err == nil && free < uint64(2*size) {
			return Manifest{}, ErrLowDisk
		}
	}
	ts := opts.Now.UTC()
	base := fmt.Sprintf("upca-%s-%s", opts.Kind, ts.Format("20060102T150405Z"))
	name := base + ".db"
	for i := 2; exists(filepath.Join(dir, name)); i++ {
		name = fmt.Sprintf("%s-%d.db", base, i) // same-second collision
	}
	final := filepath.Join(dir, name)
	tmp := final + ".tmp"
	_ = os.Remove(tmp) // a leftover temp from a killed backup is never a backup

	// Dedicated connection: query_only readers refuse VACUUM INTO (verified).
	q := url.Values{}
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", BusyTimeoutMS))
	q.Add("_pragma", "foreign_keys(1)")
	src, err := sql.Open(driverName, "file:"+filepath.ToSlash(db.path)+"?"+q.Encode())
	if err != nil {
		return Manifest{}, err
	}
	src.SetMaxOpenConns(1)
	_, err = src.ExecContext(ctx, "VACUUM INTO ?", tmp)
	if cerr := src.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return Manifest{}, classify(fmt.Errorf("vacuum into: %w", err))
	}
	if err := syncFile(tmp); err != nil {
		_ = os.Remove(tmp)
		return Manifest{}, fmt.Errorf("sync backup: %w", err)
	}
	sum, size, err := hashFile(tmp)
	if err != nil {
		_ = os.Remove(tmp)
		return Manifest{}, err
	}
	schema, counts, err := VerifyFile(ctx, tmp, opts.Kind == BackupHourly)
	if err != nil {
		_ = os.Remove(tmp)
		return Manifest{}, fmt.Errorf("verify backup: %w", err)
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return Manifest{}, err
	}
	m := Manifest{
		ID: name, Kind: opts.Kind, File: name, CreatedAt: ts, SHA256: sum, SizeBytes: size,
		SchemaVersion: schema, AppVersion: opts.AppVersion, RowCounts: counts, VerifyResult: "ok",
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := writeFileSync(final+".json", b); err != nil {
		return Manifest{}, fmt.Errorf("write manifest: %w", err)
	}
	// backup_catalog is a convenience copy; the manifest is the truth.
	_ = db.Write(ctx, func(tx Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO backup_catalog
			(id, path, kind, created_at, size_bytes, sha256, schema_version, app_version, verified_at, verify_result)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'ok')`,
			m.ID, final, string(m.Kind), ts.Format(time.RFC3339Nano), size, sum, schema, opts.AppVersion, ts.Format(time.RFC3339Nano))
		return err
	})
	return m, nil
}

// VerifyFile opens path read-only and runs integrity_check (quick_check when
// quick), foreign_key_check, the schema version check and main-table counts.
func VerifyFile(ctx context.Context, path string, quick bool) (schema int, counts map[string]int, err error) {
	q := url.Values{}
	q.Set("mode", "ro")
	v, err := sql.Open(driverName, "file:"+filepath.ToSlash(path)+"?"+q.Encode())
	if err != nil {
		return 0, nil, err
	}
	defer v.Close()
	v.SetMaxOpenConns(1)
	check := "PRAGMA integrity_check"
	if quick {
		check = "PRAGMA quick_check"
	}
	if err := expectOK(ctx, v, check); err != nil {
		return 0, nil, err
	}
	rows, err := v.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return 0, nil, classify(err)
	}
	bad := rows.Next()
	_ = rows.Close()
	if bad {
		return 0, nil, errors.New("foreign_key_check reported violations")
	}
	if err := v.QueryRowContext(ctx, "PRAGMA user_version").Scan(&schema); err != nil {
		return 0, nil, classify(err)
	}
	if schema > LatestVersion() {
		return schema, nil, ErrNewerSchema
	}
	counts = map[string]int{}
	if schema > 0 {
		for _, t := range MainTables {
			var n int
			if err := v.QueryRowContext(ctx, "SELECT count(*) FROM "+t).Scan(&n); err != nil {
				return 0, nil, classify(fmt.Errorf("count %s: %w", t, err))
			}
			counts[t] = n
		}
	}
	return schema, counts, nil
}

func expectOK(ctx context.Context, q *sql.DB, pragma string) error {
	rows, err := q.QueryContext(ctx, pragma)
	if err != nil {
		return classify(err)
	}
	defer rows.Close()
	var msgs []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return classify(err)
		}
		msgs = append(msgs, s)
	}
	if err := rows.Err(); err != nil {
		return classify(err)
	}
	if len(msgs) != 1 || msgs[0] != "ok" {
		return &Error{Kind: KindCorrupt, Err: fmt.Errorf("%s: %s", pragma, strings.Join(msgs, "; "))}
	}
	return nil
}

// ListBackups reads every manifest in dir, newest first. Backups without a
// manifest are ignored: they never completed verification.
func ListBackups(dir string) ([]Manifest, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Manifest
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db.json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var m Manifest
		if json.Unmarshal(b, &m) != nil || m.File == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, m.File)); err != nil {
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// Prune deletes verified backups beyond each kind's retention count. It never
// deletes manual backups or the newest good backup of a kind.
func Prune(dir string) (deleted []string, err error) {
	all, err := ListBackups(dir)
	if err != nil {
		return nil, err
	}
	byKind := map[BackupKind][]Manifest{}
	for _, m := range all {
		byKind[m.Kind] = append(byKind[m.Kind], m)
	}
	for kind, list := range byKind {
		keep := Retention[kind]
		if keep <= 0 {
			continue
		}
		newestGood := -1
		for i, m := range list {
			if m.VerifyResult == "ok" {
				newestGood = i
				break
			}
		}
		for i := keep; i < len(list); i++ {
			m := list[i]
			if i == newestGood || m.VerifyResult != "ok" {
				continue
			}
			p := m.Path(dir)
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				return deleted, err
			}
			_ = os.Remove(p + ".json")
			deleted = append(deleted, m.File)
		}
	}
	sort.Strings(deleted)
	return deleted, nil
}

// Due reports which scheduled kinds should run now: hourly when data changed
// since the last backup and an hour has passed; daily once per 24 hours.
func Due(now time.Time, list []Manifest, dataChangedSinceLast bool) []BackupKind {
	last := map[BackupKind]time.Time{}
	for _, m := range list {
		if m.CreatedAt.After(last[m.Kind]) {
			last[m.Kind] = m.CreatedAt
		}
	}
	var due []BackupKind
	if dataChangedSinceLast && now.Sub(last[BackupHourly]) >= time.Hour {
		due = append(due, BackupHourly)
	}
	if now.Sub(last[BackupDaily]) >= 24*time.Hour {
		due = append(due, BackupDaily)
	}
	return due
}

// ExportBackup copies a verified backup to another folder (a USB drive, for
// example) via a temp file, fsync and rename, then checks the copy's hash.
func ExportBackup(dir string, m Manifest, destDir string) (string, error) {
	dst := filepath.Join(destDir, m.File)
	if err := copyFileSync(m.Path(dir), dst); err != nil {
		return "", err
	}
	sum, _, err := hashFile(dst)
	if err != nil {
		return "", err
	}
	if sum != m.SHA256 {
		_ = os.Remove(dst)
		return "", errors.New("exported copy does not match the backup")
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := writeFileSync(dst+".json", b); err != nil {
		return "", err
	}
	return dst, nil
}

// ErrBackupMismatch means a backup file no longer matches its manifest.
var ErrBackupMismatch = errors.New("backup file does not match its manifest")

// PrepareRestore copies backup m into a temp file next to livePath, checks
// its SHA-256 against the manifest and runs integrity_check. The caller then
// closes the live database and calls SwapIn.
func PrepareRestore(ctx context.Context, dir string, m Manifest, livePath string) (tmp string, err error) {
	tmp = livePath + ".restore.tmp"
	_ = os.Remove(tmp)
	if err := copyFileSync(m.Path(dir), tmp); err != nil {
		return "", err
	}
	sum, _, err := hashFile(tmp)
	if err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if sum != m.SHA256 {
		_ = os.Remove(tmp)
		return "", ErrBackupMismatch
	}
	if _, _, err := VerifyFile(ctx, tmp, false); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}

// SwapIn moves the closed live database trio (db, -wal, -shm) into
// parkDir — never deleting them — and renames the prepared file into place.
// Moving the old -wal away is required: a foreign WAL next to the restored
// file would be replayed into it. The database must be closed.
func SwapIn(prepared, livePath, parkDir string) error {
	if err := os.MkdirAll(parkDir, 0o700); err != nil {
		return err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := livePath + suffix
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := os.Rename(src, filepath.Join(parkDir, filepath.Base(src))); err != nil {
			return fmt.Errorf("park %s: %w", filepath.Base(src), err)
		}
	}
	if err := os.Rename(prepared, livePath); err != nil {
		return err
	}
	return syncDir(filepath.Dir(livePath))
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func fileSize(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return st.Size()
}

func hashFile(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func syncFile(p string) error {
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// syncDir is best effort: Windows cannot fsync a directory handle.
func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	_ = f.Sync()
	return f.Close()
}

// copyFileSync copies src to dst via dst.tmp, fsync and rename.
func copyFileSync(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// CopyFileSync is exported for quarantine and support tooling.
func CopyFileSync(src, dst string) error { return copyFileSync(src, dst) }

// HashFile is exported for quarantine verification and tests.
func HashFile(p string) (string, int64, error) { return hashFile(p) }
