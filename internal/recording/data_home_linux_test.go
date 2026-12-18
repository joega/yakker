package recording

import (
	"path/filepath"
	"testing"
)

func TestRecordingDataHomeXDG(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	xdg := filepath.Join(home, "custom")
	explicit := filepath.Join(home, "other")
	for _, test := range []struct{ env, override, want string }{
		{"", "", filepath.Join(home, ".local", "share", "yakker")},
		{"relative", "", filepath.Join(home, ".local", "share", "yakker")},
		{xdg, "", filepath.Join(xdg, "yakker")},
		{xdg, explicit, explicit},
	} {
		t.Setenv("XDG_DATA_HOME", test.env)
		if got, err := DataDirectory(test.override); err != nil || got != test.want {
			t.Errorf("data dir %q, error %v, want %q", got, err, test.want)
		}
	}
	if _, err := DataDirectory("relative"); err == nil {
		t.Fatal("relative override accepted")
	}
}
