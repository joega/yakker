//go:build linux || darwin

package recording

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestMetadataRejectsFIFO(t *testing.T) {
	m, _, _ := metadataFixture(t)
	bad := filepath.Join(t.TempDir(), "pipe.json")
	if err := syscall.Mkfifo(bad, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(m.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.MetadataPreview(bad, ""); err == nil {
		t.Fatal("FIFO accepted")
	}
	after, err := os.ReadFile(m.path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("invalid preview changed index", err)
	}
}

func TestRecorderLockRejectsAliasesAndSharedWrites(t *testing.T) {
	if !LocalStorageSupported() {
		t.Fatal("storage capability mismatch")
	}
	dir := t.TempDir()
	name := "recordings.lock"
	path := filepath.Join(dir, name)
	f, err := lockFile(dir, name)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := lockFile(dir, name); !errors.Is(err, ErrRecorderOwned) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("expected busy lock, got %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	reject := func() {
		t.Helper()
		if other, err := lockFile(dir, name); err == nil {
			other.Close()
			t.Fatal("unsafe lock accepted")
		}
	}
	if err := os.Chmod(path, 0660); err != nil {
		t.Fatal(err)
	}
	reject()
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	reject()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(alias, path); err != nil {
		t.Fatal(err)
	}
	reject()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0770); err != nil {
		t.Fatal(err)
	}
	reject()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created a lock in a shared directory", err)
	}
}
