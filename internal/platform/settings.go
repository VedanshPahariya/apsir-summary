package platform

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// SettingsSchemaVersion is the current settings.json schema.
const SettingsSchemaVersion = 1

// WindowPlacement is the remembered window geometry.
type WindowPlacement struct {
	X, Y, Width, Height int
	Maximised           bool
}

// GlobalSettings are the non-secret, not-per-user settings (Section 4.5).
type GlobalSettings struct {
	SchemaVersion int    `json:"schema_version"`
	LastUserID    string `json:"last_user_id,omitempty"`
	WipePending   string `json:"wipe_pending,omitempty"`
	APIBaseURL    string `json:"api_base_url,omitempty"` // server chosen on the sign-in screen
	// APIBaseURLOver is the built-in address APIBaseURL was chosen instead of.
	// Once a build has another built-in address, the old choice is ignored.
	APIBaseURLOver string           `json:"api_base_url_over,omitempty"`
	LogLevel       string           `json:"log_level,omitempty"`
	Window         *WindowPlacement `json:"window,omitempty"`
	Theme          string           `json:"theme,omitempty"` // "light" | "dark" | "system"
}

// SettingsStore loads and atomically saves settings.json.
type SettingsStore struct {
	path string
	mu   sync.Mutex
	cur  GlobalSettings
	// Recovered is set when a corrupt file was moved aside at Load.
	Recovered string
}

// LoadSettings reads path. A missing file yields defaults; a corrupt file is
// moved aside (never deleted) and defaults are used, with Recovered set so
// the app can show a notice.
func LoadSettings(path string) (*SettingsStore, error) {
	s := &SettingsStore{path: path, cur: GlobalSettings{SchemaVersion: SettingsSchemaVersion}}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var g GlobalSettings
	if jerr := json.Unmarshal(b, &g); jerr != nil || g.SchemaVersion < 1 {
		aside := fmt.Sprintf("%s.corrupt-%s", path, time.Now().UTC().Format("20060102T150405Z"))
		if rerr := os.Rename(path, aside); rerr != nil {
			return nil, rerr
		}
		s.Recovered = aside
		return s, nil
	}
	s.cur = g
	return s, nil
}

// Get returns a copy of the current settings.
func (s *SettingsStore) Get() GlobalSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.cur
	if g.Window != nil {
		w := *g.Window
		g.Window = &w
	}
	return g
}

// Update applies f and saves atomically; on failure the in-memory value is
// unchanged.
func (s *SettingsStore) Update(f func(*GlobalSettings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cur
	if next.Window != nil {
		w := *next.Window
		next.Window = &w
	}
	f(&next)
	next.SchemaVersion = SettingsSchemaVersion
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(s.path, b); err != nil {
		return err
	}
	s.cur = next
	return nil
}

// WriteFileAtomic writes data to a temp file in the same folder, fsyncs it,
// then replaces path (MoveFileEx with write-through on Windows). A kill at
// any moment leaves either the old or the new complete file.
func WriteFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmp)
		}
	}()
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
	if err := replaceFile(tmp, path); err != nil {
		return err
	}
	ok = true
	return nil
}
