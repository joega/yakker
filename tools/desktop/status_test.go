//go:build gio && linux && !yakker_portable

package main

import (
	"os"
	"strconv"
	"testing"
	"time"
)

func TestCaptureMarkers(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	var a, b captureMarker
	start := time.Unix(2000, 0)
	a.publish(false, start)
	if a.path != "" {
		t.Fatal("idle marker")
	}
	a.publish(true, start)
	b.publish(true, start)
	path := a.path
	if path == b.path {
		t.Fatal("owners collided")
	}
	check := func(at time.Time) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal(info, err)
		}
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != strconv.FormatInt(at.Add(15*time.Second).UnixMilli(), 10) {
			t.Fatal(string(raw), err)
		}
	}
	check(start)
	a.publish(true, start.Add(3*time.Second))
	b.publish(false, start)
	check(start.Add(3 * time.Second))
	a.publish(false, start)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", "relative")
	a.publish(true, start)
	if a.path != "" {
		t.Fatal("published outside runtime directory")
	}
}
