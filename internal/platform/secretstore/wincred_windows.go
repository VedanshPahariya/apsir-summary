//go:build windows

package secretstore

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/danieljoos/wincred"
)

// Windows stores secrets as generic credentials in the current user's
// Credential Manager (DPAPI-protected, per user, not roaming).
type Windows struct{}

// NewWindows returns the Credential Manager store.
func NewWindows() *Windows { return &Windows{} }

// Get implements Store.
func (Windows) Get(key string) ([]byte, error) {
	if !ValidKey(key) {
		return nil, ErrBadKey
	}
	c, err := wincred.GetGenericCredential(Prefix + key)
	if err != nil {
		if errors.Is(err, wincred.ErrElementNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return c.CredentialBlob, nil
}

// Put implements Store.
func (Windows) Put(key string, value []byte) error {
	if !ValidKey(key) {
		return ErrBadKey
	}
	if len(value) > MaxBlob {
		return ErrTooLarge
	}
	c := wincred.NewGenericCredential(Prefix + key)
	c.CredentialBlob = value
	c.Persist = wincred.PersistLocalMachine // this user, this machine; never roams
	c.UserName = "upca"
	if err := c.Write(); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

// Delete implements Store.
func (Windows) Delete(key string) error {
	if !ValidKey(key) {
		return ErrBadKey
	}
	c, err := wincred.GetGenericCredential(Prefix + key)
	if err != nil {
		if errors.Is(err, wincred.ErrElementNotFound) {
			return nil
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if err := c.Delete(); err != nil && !errors.Is(err, wincred.ErrElementNotFound) {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

// List implements Store.
func (Windows) List(prefix string) ([]string, error) {
	creds, err := wincred.FilteredList(Prefix + prefix + "*")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	var out []string
	for _, c := range creds {
		if k, ok := strings.CutPrefix(c.TargetName, Prefix); ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, nil
}
