//go:build unix || windows

package engine

import (
	"bytes"
	"os"
	"runtime"
	"testing"
)

func TestPrivateRewindFile(t *testing.T) {
	dir := t.TempDir()
	f, err := createRewindFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	samples := []byte("temporary rewind")
	if _, err := f.WriteAt(samples, 128); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(samples))
	if _, err := f.ReadAt(buf, 128); err != nil || !bytes.Equal(buf, samples) {
		t.Fatal(buf, err)
	}
	if other, err := os.Open(f.Name()); err == nil {
		other.Close()
		t.Fatal("another reader opened the active ring")
	}
	if runtime.GOOS != "windows" {
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatal("named rewind file", files, err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("rewind file left behind", files, err)
	}
}
