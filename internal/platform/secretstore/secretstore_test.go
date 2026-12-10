package secretstore

import (
	"bytes"
	"errors"
	"testing"
)

// contract runs the same checks against every implementation (D1.T2.S1).
func contract(t *testing.T, s Store, ns string) {
	t.Helper()
	k1, k2 := ns+"/a", ns+"/b"
	t.Cleanup(func() { _ = s.Delete(k1); _ = s.Delete(k2) })

	if _, err := s.Get(k1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing key: %v", err)
	}
	if err := s.Put(k1, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(k2, []byte("two")); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get(k1); err != nil || !bytes.Equal(v, []byte("one")) {
		t.Fatalf("get: %q %v", v, err)
	}
	if err := s.Put(k1, []byte("uno")); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Get(k1); string(v) != "uno" {
		t.Fatalf("overwrite: %q", v)
	}
	keys, err := s.List(ns + "/")
	if err != nil || len(keys) != 2 || keys[0] != k1 || keys[1] != k2 {
		t.Fatalf("list: %v %v", keys, err)
	}
	if err := s.Put(k1, make([]byte, MaxBlob+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversize: %v", err)
	}
	if err := s.Put(k1, make([]byte, MaxBlob)); err != nil {
		t.Fatalf("exactly 2560 bytes refused: %v", err)
	}
	if err := s.Put("../escape", []byte("x")); !errors.Is(err, ErrBadKey) {
		t.Fatalf("bad key: %v", err)
	}
	if err := s.Delete(k1); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(k1); err != nil {
		t.Fatalf("deleting a missing key: %v", err)
	}
	if _, err := s.Get(k1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}

func TestD1T2S1_MemoryContract(t *testing.T) {
	contract(t, NewMemory(), "test")
	m := NewMemory()
	m.FailAll = true
	if err := m.Put("x", nil); !errors.Is(err, ErrUnavailable) {
		t.Fatal("FailAll not honoured")
	}
}
