package recording

import (
	"path/filepath"
	"testing"
)

func TestRecordingApplicationSupport(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "other"))
	if dir, err := DataDirectory(""); err != nil || dir != filepath.Join(home, "Library", "Application Support", "yakker") {
		t.Fatal(dir, err)
	}
}
