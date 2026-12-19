package recording

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Both recorder versions run this test against one private library. The
// byte fixtures exercise indexing and preservation, not audio decoding.
func TestLibraryRollback(t *testing.T) {
	base, step := os.Getenv("YAKKER_ROLLBACK_HOME"), os.Getenv("YAKKER_ROLLBACK_STEP")
	if !filepath.IsAbs(base) || step == "" {
		t.Fatal("run through check-library-rollback.sh")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	m, err := Open(Config{DataDir: filepath.Join(base, "data"), DefaultFolder: filepath.Join(base, "music"), PollInterval: time.Hour})
	must(err)
	defer func() { must(m.Close()) }()
	s := m.Snapshot()
	if step == "incompatible" {
		if s.LibraryError == "" || len(s.Clips) != 0 {
			t.Fatal("expected the original 2.0 reader to reject long clip metadata")
		}
		return
	}
	if s.LibraryError != "" {
		t.Fatal(s.LibraryError)
	}
	clipPath := func(name string) string { return filepath.Join(base, name+".opus") }
	add := func(name string, duration float64) {
		path := clipPath(name)
		must(os.WriteFile(path, []byte(name), 0600))
		must(m.AddClip(Clip{Path: path, Title: name, DurationSeconds: duration}))
	}
	checkOriginal := func() {
		if len(s.Clips) != 1 || s.Clips[0].Title != "short" || !s.Clips[0].Playable {
			t.Fatal("original entry lost", s.Clips)
		}
	}
	switch step {
	case "seed":
		add("short", 30)
	case "upgrade":
		checkOriginal()
		add("long", 1800)
	case "remove":
		if len(s.Clips) != 2 {
			t.Fatal("expected both entries after reopening with candidate", s.Clips)
		}
		for _, c := range s.Clips {
			if c.Title == "long" {
				must(m.RemoveClip(s.Revision, c.ID))
			}
		}
	case "restore":
		checkOriginal()
		for _, name := range []string{"short", "long"} {
			data, err := os.ReadFile(clipPath(name))
			must(err)
			if string(data) != name {
				t.Fatal("audio changed", name)
			}
		}
	default:
		t.Fatal("unknown rollback step", step)
	}
}
