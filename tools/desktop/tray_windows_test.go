//go:build gio && !yakker_portable

package main

import (
	"os"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsTrayText(t *testing.T) {
	for _, tc := range []struct {
		input string
		size  int
		want  string
	}{
		{"Radio\x00news", 64, "Radio news"},
		{"AB🎙X", 4, "AB"},
		{"AB🎙X", 5, "AB🎙"},
		{strings.Repeat("月", 300), 256, strings.Repeat("月", 255)},
	} {
		got := windows.UTF16PtrToString((*uint16)(unsafe.Pointer(trayText(tc.input, tc.size))))
		if got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
	if got := (trayState{playing: true, recordings: 2, hidden: true}).tip(); got != "Yakker · Playing · Recording (2)" {
		t.Fatal(got)
	}
	if got := (trayState{}).tip(); got != "Yakker" {
		t.Fatal(got)
	}
}

// Exercise the real shell on an interactive desktop. A headless test run
// without Explorer can still run every non-shell test in this package.
func TestWindowsTrayShell(t *testing.T) {
	actions := make(chan string, 16)
	tray := newWindowsTray(func(action string) { actions <- action })
	if tray == nil {
		if os.Getenv("YAKKER_TEST_TRAY") == "1" {
			t.Fatal("Shell_NotifyIconW registration failed")
		}
		t.Skip("no notification area")
	}
	defer tray.close()
	expect := func(msg uint32, w, l uintptr, want string) {
		t.Helper()
		if !tray.post(msg, w, l) {
			t.Fatal("PostMessage failed")
		}
		select {
		case got := <-actions:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		case <-time.After(4 * time.Second):
			t.Fatalf("no %q action", want)
		}
	}
	const command = 0x111 // WM_COMMAND
	const callback = 0x8000 + 0x351
	tray.update(true, 2, true, true)
	for i, action := range []string{"show", "hide", "play", "prev", "next", "quit", "record"} {
		expect(command, uintptr(i+1), 0, action)
	}
	expect(callback, 1, 0x202, "show") // WM_LBUTTONUP
	expect(callback, 1, 0x405, "show") // NIN_BALLOONUSERCLICK
	if os.Getenv("YAKKER_TEST_TRAY") == "1" {
		if !tray.balloon(trayNoticeText{"Yakker test", "Recording complete"}) {
			t.Fatal("Shell_NotifyIconW rejected balloon")
		}
	}
	if tray.taskbar == 0 || !tray.icon(2) || !tray.post(tray.taskbar, 0, 0) {
		t.Fatal("could not simulate Explorer restart")
	}
	expect(command, 3, 0, "play") // ordering barrier for the shell message
	if !tray.icon(1) {
		t.Fatal("icon was not restored after TaskbarCreated")
	}
	if os.Getenv("YAKKER_TEST_TRAY") == "1" {
		// Open a real native popup, then close the owner while it is active.
		// No synthetic input is sent outside the test window.
		if !tray.post(callback, 1, 0x205) {
			t.Fatal("could not open popup")
		}
		time.Sleep(100 * time.Millisecond)
	}
	tray.close()
	if tray.post(command, 1, 0) {
		t.Fatal("message accepted after close")
	}
}
