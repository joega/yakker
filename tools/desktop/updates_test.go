//go:build gio

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

func TestDesktopChannels(t *testing.T) {
	versions := []string{"2.0.0-beta.4", "2.0.0-beta.10", "2.0.0-rc.1", "2.0.0-rc.2", "2.0.0", "2.0.1", "2.1.0-beta.1", "2.1.0-beta.10", "2.1.0-rc.1", "2.1.0-rc.2", "2.1.0", "2.1.1", "3.0.0"}
	for i, v := range versions {
		for j, old := range versions {
			for _, preview := range []bool{false, true} {
				if newerRelease(v, old, preview) != (i > j && (preview || !strings.Contains(v, "-"))) {
					t.Fatalf("%s vs %s preview=%t", v, old, preview)
				}
			}
		}
	}
	for _, v := range []string{"v2.0.0", "2.0.1-rc.0", "2.0.1-beta.01", "2.00.1", "2.0.1+dev", "2.0.1/../../", "2.0.1000000000"} {
		if _, ok := versionKey(v); ok {
			t.Error(v)
		}
	}
}
func TestDesktopFeed(t *testing.T) {
	for _, tc := range []struct {
		preview    bool
		body, want string
	}{
		{true, `{"schemaVersion":1,"version":"2.0.0-rc.3","linuxAMD64":{}}`, "2.0.0-rc.3"},
		{true, `{"schemaVersion":1,"version":"2.1.0-beta.1"}`, "2.1.0-beta.1"},
		{true, `{"schemaVersion":1,"version":"2.1.0-rc.1"}`, "2.1.0-rc.1"},
		{false, `{"schemaVersion":1,"version":"2.1.0-rc.1"}`, "error"},
		{false, `{"schemaVersion":1,"version":"2.1.0"}`, "2.1.0"},
		{false, `{"schemaVersion":1,"version":"2.0.0"}`, "2.0.0"},
		{false, `{"schemaVersion":1,"version":""}`, ""},
		{false, `{"schemaVersion":1,"version":"2.0.0-beta.8"}`, "error"},
		{true, `{"schemaVersion":1,"version":"1.11.4"}`, "error"},
		{true, `{"schemaVersion":2,"version":"2.0.0"}`, "error"},
		{true, `{"schemaVersion":1,"version":"2.0.0"}` + strings.Repeat(" ", 4096), "error"},
		{true, "redirect", "error"}, {false, "404", "error"}, {true, "{}", "error"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := "/desktop-stable.json"
			if tc.preview {
				path = "/desktop-preview.json"
			}
			if r.URL.String() != path {
				t.Errorf("unexpected URL %v", r.URL)
			}
			switch tc.body {
			case "redirect":
				http.Redirect(w, r, "/wrong", 302)
			case "404":
				http.NotFound(w, r)
			default:
				w.Write([]byte(tc.body))
			}
		}))
		got, err := fetchRelease(context.Background(), srv.URL+"/", tc.preview)
		srv.Close()
		if err != nil {
			got = "error"
		}
		if got != tc.want {
			t.Fatalf("got %q want %q", got, tc.want)
		}
	}
}
func TestDesktopUpdatePolicy(t *testing.T) {
	dir := t.TempDir()
	var r releaseChecks
	r.load(dir, "Yakker")
	now := time.Now()
	if r.due(now) || r.path == "" || r.Preview != strings.Contains(desktopVersion, "-") {
		t.Fatal(r)
	}
	if !r.save(updatePrefs{Daily: true, Attempt: now, Available: "999.0.0"}) {
		t.Fatal(r)
	}
	var again releaseChecks
	again.load(dir, "Yakker")
	if again.due(now.Add(23*time.Hour)) || !again.due(now.Add(24*time.Hour)) || !again.alert() {
		t.Fatal(again)
	}
	again.Dismissed = again.Available
	if again.alert() {
		t.Fatal("dismissal ignored")
	}
	again.Available = "999.0.1"
	if !again.alert() {
		t.Fatal("missed subsequent release")
	}
	if runtime.GOOS == "linux" {
		var managed releaseChecks
		managed.load(dir, "/plugin/yakker-controller")
		if !managed.managed || managed.due(now.Add(25*time.Hour)) {
			t.Fatal(managed)
		}
	}
	if err := os.WriteFile(r.path, []byte("null"), 0600); err != nil {
		t.Fatal(err)
	}
	var broken releaseChecks
	broken.load(dir, "Yakker")
	if broken.path != "" || broken.message == "" {
		t.Fatal("corrupt preferences accepted")
	}
}

func TestDesktopAsyncCheck(t *testing.T) {
	p := &panel{session: &session{ctx: t.Context()}, events: make(chan func(), 2)}
	r := &p.releases
	dir := t.TempDir()
	r.load(dir, "Yakker")
	now := time.Now()
	if !r.save(updatePrefs{Daily: true, Preview: true}) {
		t.Fatal(r.message)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/desktop-preview.json" {
			t.Errorf("unexpected URL %s", req.URL)
		}
		w.Write([]byte(`{"schemaVersion":1,"version":"999.0.0-rc.1"}`))
	}))
	defer srv.Close()
	p.requestRelease(now, srv.URL+"/")
	if !r.busy || r.due(now.Add(25*time.Hour)) {
		t.Fatal("overlapping checks allowed")
	}
	var next releaseChecks
	next.load(dir, "Yakker")
	if next.due(now) {
		t.Fatal("attempt was not persisted before request")
	}
	select {
	case fn := <-p.events:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("no update result")
	}
	next.load(dir, "Yakker")
	if r.busy || !next.alert() || next.due(now) {
		t.Fatalf("unexpected state %+v", next)
	}
}

// Existing Preview users may have dismissed the last 2.0 patch. Moving the
// feed must preserve their preferences and still announce a later 2.1 build.
func TestDesktopPreviewTransition(t *testing.T) {
	dir := t.TempDir()
	old := []byte(`{"Daily":true,"Preview":true,"Available":"2.0.1","Dismissed":"2.0.1"}`)
	// Keep the old on-disk schema but use the same private permissions as
	// the shipped updater. A Unix mode alone cannot set the Windows ACL.
	if err := recording.ReplacePrivateFile(filepath.Join(dir, "desktop-updates.json"), old); err != nil {
		t.Fatal(err)
	}
	p := &panel{session: &session{ctx: t.Context()}, events: make(chan func(), 2)}
	p.releases.load(dir, "Yakker")
	if !p.releases.due(time.Now()) || p.releases.alert() {
		t.Fatal(p.releases)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/desktop-preview.json" {
			t.Errorf("wrong channel %s", req.URL.Path)
		}
		w.Write([]byte(`{"schemaVersion":1,"version":"2.1.0-beta.1"}`))
	}))
	defer srv.Close()
	p.requestRelease(time.Now(), srv.URL+"/")
	select {
	case fn := <-p.events:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("no update result")
	}
	var r releaseChecks
	r.load(dir, "Yakker")
	if !r.Daily || !r.Preview || r.Dismissed != "2.0.1" || r.Available != "2.1.0-beta.1" ||
		!newerRelease(r.Available, "2.0.1", r.Preview) || r.due(time.Now()) {
		t.Fatal(r)
	}
}
