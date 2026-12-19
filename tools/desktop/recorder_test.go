//go:build gio && linux && !yakker_portable

package main

import (
	"bytes"
	"github.com/joega/yakker/internal/recording"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The copied test executable also implements the installed unit entrypoint.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "--recording-service" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestLoginOwnership(t *testing.T) {
	if os.Getenv("YAKKER_TEST_BUS") != "1" {
		t.Skip("needs isolated runtime and local sockets")
	}
	root, err := os.MkdirTemp("", "yg-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	t.Setenv("HOME", root)
	t.Setenv("XDG_RUNTIME_DIR", root)
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	base := filepath.Join(root, "data % test")
	dir := filepath.Join(base, "yakker-go")
	t.Setenv("LIBRARY", dir)
	// Replace only systemctl. The installed binary, config, file locks,
	// same-user socket, requests and signal handling all run as shipped.
	script := `#!/bin/sh
set -eu
shift 2
case "$*" in
 *yakker-recording.service*) exit 99;;
esac
case "$1" in
 enable) test "$2" = --now || { test -f "$2"; exit 0; };;
 start) test -e "$HOME/fail" && exit 1;;
 disable|restart)
    if test "$1" = restart && test -e "$HOME/reject-once";then
        mv "$HOME/reject-once" "$HOME/rejected"
        exit 1
    fi
    if test -s "$HOME/pid";then
        kill -TERM "$(cat "$HOME/pid")"
        # The listener closes before the manager releases its library.
        # systemctl --now waits for shutdown, not just socket removal.
        flock -w 8 "$LIBRARY/recordings.lock" true
    fi
    test "$1" = restart || exit 0;;
 show) exit 0;;
 *) exit 3;;
esac
"$LIBRARY/background/yakker-controller" --recording-service "$LIBRARY" > "$HOME/log" 2>&1 &
echo $! > "$HOME/pid"
`
	if err = os.WriteFile(filepath.Join(root, "systemctl"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	list := []station{{"test", "Local", "http://127.0.0.1:1/test"}}
	r, managed, err := desktopRecorder(t.Context(), base, list, list[0])
	if err != nil || managed {
		t.Fatal(err)
	}
	p := &panel{session: &session{ctx: t.Context(), r: r, dataDir: dir}}
	p.l.backend = r.backend
	defer func() {
		if p.endNotices != nil {
			p.endNotices()
		}
		p.close()
	}()
	if err = p.refresh(); err != nil {
		t.Fatal(err)
	}
	if err = p.schedule(time.Now().Add(48*time.Hour).Format(time.DateOnly), "09:00", "10:00"); err != nil {
		t.Fatal(err)
	}
	if err := p.change("sleep", "on"); err != nil {
		t.Fatal(err)
	}
	b := recording.StandaloneBackground(dir)
	defer func() {
		if enabled, _ := b.Enabled(); enabled {
			_ = p.manageService("disable")
		}
	}()
	fail := filepath.Join(root, "fail")
	if err = os.WriteFile(fail, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if p.manageService("enable") == nil {
		t.Fatal("service failure hidden")
	}
	if p.reconnect() == nil || !p.managed || p.r.manager != nil {
		t.Fatal("failed start took local ownership")
	}
	if err = os.Remove(fail); err != nil {
		t.Fatal(err)
	}
	// Make the installed controller genuinely different. Without this,
	// Refresh returns before exercising replacement or rollback.
	installed := filepath.Join(dir, "background", "yakker-controller")
	previous := os.Getenv("YAKKER_PREVIOUS_RECORDER")
	var old []byte
	if previous != "" {
		old, err = os.ReadFile(previous)
	} else {
		old, err = os.ReadFile(installed)
		old = append(old, []byte("previous-test-build")...)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(installed, old, 0700); err != nil {
		t.Fatal(err)
	}
	if err = p.manageService("retry"); err != nil {
		log, _ := os.ReadFile(filepath.Join(root, "log"))
		t.Fatal(err, string(log))
	}
	if err = p.reconnect(); err != nil || len(p.snapshot.Schedules) != 1 {
		t.Fatal(err)
	}
	if p.snapshot.RecorderUpdate != "ready" {
		t.Fatal("missed outdated login recorder", p.snapshot.RecorderUpdate)
	}
	if !p.snapshot.SleepProtectionEnabled {
		t.Fatal("login recorder lost local protection")
	}
	if err := p.change("sleep", "off"); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "background", "*.service"))
	if len(files) != 1 || !strings.HasPrefix(filepath.Base(files[0]), "yakker-gio-") {
		t.Fatal(files)
	}
	unit, _ := os.ReadFile(files[0])
	if !strings.Contains(string(unit), "data %% test") {
		t.Fatal(string(unit))
	}
	if err = os.WriteFile(filepath.Join(root, "reject-once"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err = p.manageService("update"); err == nil {
		t.Fatal("failed restart was not reported")
	}
	verify := func(expected []byte) {
		t.Helper()
		raw, readErr := os.ReadFile(installed)
		if readErr != nil || !bytes.Equal(raw, expected) {
			t.Fatal("wrong controller after upgrade", readErr)
		}
		deadline := time.Now().Add(8 * time.Second)
		for {
			if e := p.refresh(); e == nil && p.snapshot.Available && len(p.snapshot.Schedules) == 1 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("recorder did not recover the schedule")
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	verify(old)
	if err = p.manageService("update"); err != nil {
		t.Fatal(err)
	}
	current, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	verify(current)
	if p.snapshot.RecorderUpdate != "" {
		t.Fatal("update notice survived successful refresh")
	}
	if err = p.manageService("update"); err != nil {
		t.Fatal("repeat update", err)
	}
	if err = p.manageService("disable"); err != nil {
		t.Fatal(err)
	}
	if err = p.reconnect(); err != nil || p.r.manager == nil || p.managed || p.snapshot.SleepProtectionEnabled || len(p.snapshot.Schedules) != 1 {
		t.Fatal("local handoff failed", err)
	}
}

// The no-library case is a compile-time platform capability. It must
// never mask a broken Linux library or take over an opted-in recorder.
func TestDesktopStorageFailureIsNotPlaybackOnly(t *testing.T) {
	base := t.TempDir()
	library := filepath.Join(base, "yakker-go")
	if err := os.WriteFile(library, []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	stations := []station{{ID: "local", Name: "Local"}}
	r, managed, err := desktopRecorder(t.Context(), base, stations, stations[0])
	if r != nil {
		defer r.close()
	}
	if err == nil || r != nil || managed {
		t.Fatalf("library failure lost: recorder=%v managed=%t err=%v", r, managed, err)
	}
	if data, err := os.ReadFile(library); err != nil || string(data) != "occupied" {
		t.Fatal("existing file changed", err)
	}
}

type serviceStatus struct{ recording.Reply }

func (s serviceStatus) Request(recording.Request) (recording.Reply, error) { return s.Reply, nil }

func TestRecorderUpdateAvailability(t *testing.T) {
	digest, err := playerDigest()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		digest, hold string
		active       int
		want         string
	}{
		{digest, "", 0, ""}, {"older", "", 1, "busy"}, {"older", "upcoming recording", 0, "busy"}, {"older", "", 0, "ready"},
	} {
		snap := &recording.Snapshot{ActiveCount: tc.active}
		snap.Metadata.Writable = true
		b := monitoredRecorder{serviceStatus{recording.Reply{ServiceDigest: tc.digest, Hold: tc.hold, Snapshot: snap}}}
		r, err := b.Request(recording.Request{Action: "snapshot"})
		if err != nil || r.Snapshot.RecorderUpdate != tc.want {
			t.Fatal(tc, r.Snapshot.RecorderUpdate, err)
		}
		p := testPanel(t)
		p.managed = true
		p.snapshot = r.Snapshot
		out := map[string]any{}
		p.widgetLibraryState(out)
		if out["backgroundRefresh"] != tc.want {
			t.Fatal(out)
		}
	}
}
