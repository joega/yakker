package recording

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsStorageBoundaries(t *testing.T) {
	if !LocalStorageSupported() {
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
	f, err := lockFile(path, "recordings.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if other, err := lockFile(path, "recordings.lock"); !errors.Is(err, ErrRecorderOwned) || other != nil {
		t.Fatal("duplicate writer", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := lockFile(path, "recordings.lock")
	if err != nil {
		t.Fatal(err)
	}
	next.Close()
	if err := checkRecordingAccess(path); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(path, "index.json")
	for _, data := range []string{"one", "two"} {
		if err := replaceIndexFile(index, []byte(data)); err != nil {
			t.Fatal(err)
		}
		raw, err := ReadPrivateFile(index, 3)
		if err != nil || string(raw) != data {
			t.Fatal(string(raw), err)
		}
	}
	if _, err := ReadPrivateFile(index, 2); err == nil {
		t.Fatal("accepted oversized metadata")
	}
	if err := os.Link(index, index+".alias"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPrivateFile(index, 3); err == nil {
		t.Fatal("accepted aliased metadata")
	}

	lock := filepath.Join(path, "recordings.lock")
	if err := os.Link(lock, lock+".alias"); err != nil {
		t.Fatal(err)
	}
	if f, err := lockFile(path, "recordings.lock"); err == nil {
		f.Close()
		t.Fatal("accepted aliased lock")
	}
}

func TestWindowsRejectsPublicDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "public")
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		t.Fatal(err)
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	if err = windows.CreateDirectory(path, &sa); err != nil {
		t.Fatal(err)
	}
	if f, err := lockFile(dir, "recordings.lock"); err == nil {
		f.Close()
		t.Fatal("accepted public directory")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("modified public directory", files, err)
	}
}
