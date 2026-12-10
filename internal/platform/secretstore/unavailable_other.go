//go:build !windows

package secretstore

// Windows is unavailable off Windows: every call reports ErrUnavailable, so
// the app shows SECURE_STORAGE_UNAVAILABLE and never falls back to a file.
type Windows struct{}

// NewWindows returns the unavailable store on non-Windows platforms.
func NewWindows() *Windows { return &Windows{} }

// Get implements Store.
func (Windows) Get(string) ([]byte, error) { return nil, ErrUnavailable }

// Put implements Store.
func (Windows) Put(string, []byte) error { return ErrUnavailable }

// Delete implements Store.
func (Windows) Delete(string) error { return ErrUnavailable }

// List implements Store.
func (Windows) List(string) ([]string, error) { return nil, ErrUnavailable }
