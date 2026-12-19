//go:build gio && linux && !yakker_portable

package main

import (
	"context"
	"github.com/godbus/dbus/v5"
	"github.com/joega/yakker/internal/recording"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPortalPaths(t *testing.T) {
	for raw, want := range map[string]string{"file:///tmp/a%20b%23.opus": "/tmp/a b#.opus", "file://localhost/tmp/m%C3%BAsica": "/tmp/música", "file://server/share": "", "https://example.org/file": "", "file:relative": "", "file:///a?query": ""} {
		got, err := localFile(raw)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q got %q %v", raw, got, err)
		}
	}
}

// Run only inside a disposable dbus-run-session.
func TestPrivatePortal(t *testing.T) {
	if os.Getenv("YAKKER_TEST_BUS") != "1" {
		t.Skip("needs isolated bus")
	}
	b, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	const path dbus.ObjectPath = "/org/freedesktop/portal/desktop/request/test/picker"
	respond := func(parent, title string, opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
		code := uint32(0)
		if title == "cancel" {
			code = 1
		}
		if err := b.Emit(path, "org.freedesktop.portal.Request.Response", code, map[string]dbus.Variant{"uris": dbus.MakeVariant([]string{"file:///tmp/test%20file"})}); err != nil {
			return "", dbus.MakeFailedError(err)
		}
		return path, nil
	}
	if err = b.ExportMethodTable(map[string]any{"OpenFile": respond, "SaveFile": respond}, "/org/freedesktop/portal/desktop", "org.freedesktop.portal.FileChooser"); err != nil {
		t.Fatal(err)
	}
	if reply, err := b.RequestName(portalName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(reply, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	for _, kind := range []string{"open", "folder", "save", "cancel"} {
		got, err := choose(ctx, kind, kind, "/tmp/example", false)
		want := "/tmp/test file"
		if kind == "cancel" {
			want = ""
		}
		if err != nil || got != want {
			t.Fatal(kind, got, err)
		}
	}
}

// Exercise the actual Clips → Show action, including the private path lookup.
// Never register a file manager on the user's desktop session.
func TestPrivateClipShow(t *testing.T) {
	if os.Getenv("YAKKER_TEST_BUS") != "1" {
		t.Skip("needs isolated bus")
	}
	b, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	const manager = "org.freedesktop.FileManager1"
	shown := make(chan []string, 1)
	show := func(uris []string, startup string) *dbus.Error {
		shown <- uris
		return nil
	}
	if err := b.ExportMethodTable(map[string]any{"ShowItems": show}, "/org/freedesktop/FileManager1", manager); err != nil {
		t.Fatal(err)
	}
	if reply, err := b.RequestName(manager, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(reply, err)
	}
	p := testPanel(t)
	path := filepath.Join(t.TempDir(), "show café #1.opus")
	if err := os.WriteFile(path, []byte("clip audio"), 0600); err != nil {
		t.Fatal(err)
	}
	clip := recording.Clip{Path: path, Title: "Clip", DurationSeconds: 2}
	if _, err := p.l.backend.Request(recording.Request{Action: "addClip", Clip: &clip}); err != nil {
		t.Fatal(err)
	}
	if err := p.refresh(); err != nil {
		t.Fatal(err)
	}
	for _, action := range p.clipRow(p.snapshot.Clips[0]).actions {
		if action.label == "Show" {
			action.run()
		}
	}
	select {
	case uris := <-shown:
		if len(uris) != 1 {
			t.Fatal(uris)
		}
		if got, err := localFile(uris[0]); err != nil || got != path {
			t.Fatalf("file manager got %q, expected %q (%v)", got, path, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Show did not reach the file manager", p.status)
	}
}
