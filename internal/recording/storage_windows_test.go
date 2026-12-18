package recording

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsStorageBoundaries(t *testing.T) {
	if LocalStorageSupported() {
		t.Fatal("storage capability mismatch")
	}
	dir, err := DataDirectory("")
	if err != nil || !filepath.IsAbs(dir) || filepath.Base(dir) != "yakker" {
		t.Fatal(dir, err)
	}
	base := t.TempDir()
	if free, err := availableBytes(base); err != nil || free < 0 {
		t.Fatal(free, err)
	}
	path := filepath.Join(base, "private")
	if f, err := lockFile(path, "recordings.lock"); !errors.Is(err, errors.ErrUnsupported) || f != nil {
		t.Fatal("expected unsupported ownership", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created unverified state", err)
	}
}
