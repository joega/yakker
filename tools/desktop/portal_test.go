//go:build gio && linux && !yakker_portable

package main

import (
	"context"
	"github.com/godbus/dbus/v5"
	"os"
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
