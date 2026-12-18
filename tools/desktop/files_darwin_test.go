//go:build gio && !ios && !yakker_portable

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/op"
)

func TestMacDialogPaths(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "音声 café")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ kind, path, folder, name string }{
		{"folder", dir, dir, ""},
		{"open", filepath.Join(dir, "音声.opus"), dir, ""},
		{"save", filepath.Join(dir, "missing", "édit.opus"), dir, "édit.opus"},
		{"save", "backup.json", "", "backup.json"},
		{"open", "", "", ""},
	} {
		folder, name, err := macPickerLocation(tc.kind, tc.path)
		if err != nil || folder != tc.folder || name != tc.name {
			t.Errorf("%+v: got %q %q %v", tc, folder, name, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := choose(ctx, "open", "Open", dir, false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := showInFolder(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := showInFolder(t.Context(), "relative"); err == nil {
		t.Fatal("relative path")
	}
	for _, tc := range []struct{ kind, title, path string }{{"other", "Open", dir}, {"open", "bad\x00title", dir}, {"save", "Save", "bad\x00.opus"}} {
		if _, err := choose(t.Context(), tc.kind, tc.title, tc.path, false); err == nil {
			t.Fatal("invalid picker", tc)
		}
	}
}

// Gio needs its process main thread for NSApplication. Keep the event loop
// in a disposable subprocess, leaving the ordinary test suite untouched.
func TestMain(m *testing.M) {
	media := os.Getenv("YAKKER_MAC_MEDIA_CHILD") == "1"
	if !media && os.Getenv("YAKKER_MAC_PICKER_CHILD") != "1" {
		os.Exit(m.Run())
	}
	go func() {
		window := new(app.Window)
		window.Option(app.Title("Yakker picker test"))
		var ops op.Ops
		started := false
		for {
			switch e := window.Event().(type) {
			case app.DestroyEvent:
				os.Exit(1)
			case app.FrameEvent:
				e.Frame(&ops)
				if !started {
					started = true
					if media {
						go func() { os.Exit(m.Run()) }()
					} else {
						go exerciseMacPickers()
					}
				}
			}
		}
	}()
	app.Main()
}

func exerciseMacPickers() {
	for _, kind := range []string{"folder", "open", "save"} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		path, err := choose(ctx, kind, "Yakker picker check", os.TempDir(), false)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || path != "" {
			fmt.Fprintf(os.Stderr, "%s: unexpected response %q, %v\n", kind, path, err)
			os.Exit(1)
		}
	}
	fmt.Println("Mac panels cancelled")
	os.Exit(0)
}

func TestMacDialogCancellation(t *testing.T) {
	if os.Getenv("YAKKER_MAC_DIALOG_QA") != "1" {
		t.Skip("requires a disposable GUI session")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^$")
	cmd.Env = append(os.Environ(), "YAKKER_MAC_PICKER_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Mac panels cancelled") {
		t.Fatalf("native picker check: %v, %v, %s", err, ctx.Err(), out)
	}
}
