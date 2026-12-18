//go:build gio && !yakker_portable

package main

import (
	"path/filepath"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func TestLinuxGUITransport(t *testing.T) { testGUITransport(t) }

func TestLinuxClosePolicy(t *testing.T) {
	for _, tt := range []struct {
		mode                               string
		playback, recording, enabled, want bool
	}{
		{"", true, false, true, false},
		{"other", true, false, false, false},
		{"", false, true, false, true},
		{backgroundBusy, false, false, false, false},
		{backgroundBusy, true, false, false, true},
		{backgroundBusy, false, true, false, true},
		{backgroundBusy, false, false, true, true},
		{backgroundAlways, false, false, false, true},
	} {
		local := recording.Snapshot{Schedules: []recording.Schedule{{Enabled: tt.enabled}}}
		if tt.recording {
			local.ActiveCount = 1
		}
		if keepLinuxOwner(tt.mode, tt.playback, local) != tt.want {
			t.Errorf("wrong close behavior for %+v", tt)
		}
	}
}

func TestLinuxBackgroundPreferences(t *testing.T) {
	base := t.TempDir()
	st := station{"fixture", "Test stream", "http://127.0.0.1:1/radio.mp3"}
	r, _, err := desktopRecorder(t.Context(), base, []station{st}, st)
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	p := &panel{session: &session{ctx: t.Context(), r: r, dataDir: filepath.Join(base, "yakker-go")}}
	if err = p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	if p.wantsBackground() {
		t.Fatal("unrequested background startup")
	}
	for _, mode := range []string{backgroundBusy, backgroundAlways, ""} {
		p.setBackground(mode)
		p.preferences = preferences{}
		if err = p.loadPreferences(); err != nil {
			t.Fatal(err)
		}
		if p.Background != mode || p.wantsBackground() != (mode != "") {
			t.Fatalf("mode %q failed to roundtrip: %q", mode, p.Background)
		}
	}
	p.dataDir = filepath.Join(base, "yakker-go", "desktop.json")
	p.setBackground(backgroundAlways)
	if p.Background != "" || p.status == "" {
		t.Fatal("save failure must preserve previous policy and report error")
	}
}
