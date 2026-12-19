//go:build gio

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// Capture both output streams without replacing global descriptors during
// a parallel test. The GUI child redirects its regular output to stderr.
func TestDesktopLibraryPrivacy(t *testing.T) {
	requireRecorder(t)
	const secret = "yakker-private-sentinel"
	if os.Getenv("YAKKER_PRIVACY_CHILD") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestDesktopLibraryPrivacy$")
		cmd.Env = append(os.Environ(), "YAKKER_PRIVACY_CHILD=1")
		out, err := cmd.CombinedOutput()
		if err != nil || bytes.Contains(out, []byte(secret)) {
			t.Fatalf("desktop child failed or disclosed private library data (%v, %d bytes)", err, len(out))
		}
		return
	}
	p := testPanel(t)
	p.r.current.StreamURL = "https://radio.example/" + secret
	if err := p.schedule(time.Now().Add(48*time.Hour).Format(time.DateOnly), "09:00", "10:00"); err != nil {
		t.Fatal(err)
	}
	if p.snapshot.Schedules[0].StreamURL != p.r.current.StreamURL {
		t.Fatal("URL fixture missing")
	}
	bookmarks := listener{backend: privateBookmarks{secret}}
	if _, err := bookmarks.command([]string{"bookmarks", "recording"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), secret+".opus")
	if err := p.l.publishClip(path, sampleRate, recording.Clip{}, func(path string) error { return engine.SaveClip(path, make([]int16, 2*sampleRate), sampleRate) }); err != nil {
		t.Fatal(err)
	}
}

type privateBookmarks struct{ name string }

func (b privateBookmarks) Request(q recording.Request) (recording.Reply, error) {
	return recording.Reply{Snapshot: &recording.Snapshot{Recordings: []recording.Recording{{ID: "recording", Bookmarks: []recording.Bookmark{{Name: b.name}}}}}}, nil
}
