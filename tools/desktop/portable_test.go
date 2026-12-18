//go:build gio && (windows || yakker_portable)

package main

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

func TestPlaybackWithoutDesktopServices(t *testing.T) {
	base := t.TempDir()
	list := []station{{"fixture", "Test", "http://127.0.0.1:1/test"}}
	r, managed, err := desktopRecorder(t.Context(), base, list, list[0])
	if err != nil || managed || r.manager != nil {
		t.Fatal("opened a recorder", err)
	}
	s := &session{ctx: t.Context(), r: r, dataDir: filepath.Join(base, "yakker-go"), null: true}
	s.l.backend = r.backend
	defer s.close()
	if err = s.refresh(); err != nil {
		t.Fatal(err)
	}
	p := panel{session: s}
	if nativeFiles || recordingAlerts || watchNotices != nil || startMedia(&p) != nil || flag.Lookup("launcher") != nil {
		t.Fatal("Linux integration leaked into portable build")
	}
	p.skin.source = platformTheme()
	p.skin.update(time.Now())
	if p.name() != "Dark" {
		t.Fatal(p.name())
	}
	p.cycle()
	p.skin.update(time.Now())
	if p.name() != "Light" {
		t.Fatal(p.name())
	}
	if err = p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	p.toggleFavorite("fixture")
	if !p.Favorites["fixture"] {
		t.Fatal("session favorite lost")
	}
	if err = s.start(false); err != nil {
		t.Fatal(err)
	}
	if err = s.toggle(); err != nil {
		t.Fatal(err)
	}
	if err = s.p.Append(make([]int16, 2*sampleRate)); err != nil {
		t.Fatal(err)
	}
	if err = s.seek(.5); err != nil || s.read().fraction != .5 {
		t.Fatal(s.read(), err)
	}
	if err = p.prepareCut(); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err = r.backend.Request(recording.Request{Action: "startRecording"}); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(base); err != nil || len(files) > 0 {
		t.Fatal(files, err)
	}
}
