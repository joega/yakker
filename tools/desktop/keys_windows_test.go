//go:build gio && !yakker_portable

package main

import (
	"os"
	"slices"
	"testing"
	"time"
)

func TestWindowsMediaCommands(t *testing.T) {
	var got []string
	k := newWindowsKeys(func(s string) { got = append(got, s) })
	if k.appCommand(10<<16) || k.appCommand(48<<16) {
		t.Fatal("volume or record command swallowed")
	}
	for _, n := range []uintptr{11, 12, 13, 14, 46, 47} {
		if !k.appCommand((n|0x8000)<<16 | 0x10) {
			t.Fatal("missed mouse transport command", n)
		}
	}
	if !slices.Equal(got, []string{"next", "prev", "stop", "play", "resume", "pause"}) {
		t.Fatal(got)
	}
	got = nil
	now := time.Now()
	k.deliver("play", false, now)
	k.deliver("play", true, now.Add(10*time.Millisecond))
	k.deliver("play", true, now.Add(20*time.Millisecond))
	k.deliver("play", false, now.Add(30*time.Millisecond))
	k.deliver("play", false, now.Add(40*time.Millisecond))
	k.deliver("play", false, now.Add(50*time.Millisecond))
	k.deliver("play", true, now.Add(time.Second))
	if len(got) != 5 {
		t.Fatal("duplicate or missing action", got)
	}
}

// Use actual system registrations and the thread's Win32 message queue.
// Posting directly avoids sending synthetic input to unrelated applications.
func TestWindowsMediaKeys(t *testing.T) {
	events := make(chan string, 8)
	k := newWindowsKeys(func(action string) { events <- action })
	defer k.close()
	k.update(false)
	if k.queue != nil {
		t.Fatal("registered while idle")
	}
	k.update(true)
	q := k.queue
	k.update(true)
	if k.queue != q {
		t.Fatal("recreated active bindings")
	}
	if !slices.Contains(q.registered[:], true) {
		t.Skip("all media keys unavailable")
	}
	other := newWindowsKeys(func(string) {})
	defer other.close()
	other.update(true)
	t.Logf("registered next/prev/stop/toggle: %v", q.registered)
	for i, ok := range q.registered {
		if !ok {
			continue
		}
		if other.queue.registered[i] {
			t.Fatal("stole registered key", i)
		}
		vk := uintptr(keyFirst + i)
		if posted, _, err := keyPost.Call(uintptr(q.thread), keyHotkey, vk, vk<<16); posted == 0 {
			t.Fatal(err)
		}
		select {
		case got := <-events:
			if got != keyActions[i] {
				t.Fatal(got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("missed WM_HOTKEY", i)
		}
	}
	other.close()
	k.update(false)
	if k.queue != nil {
		t.Fatal("bindings remained after playback")
	}
	other.update(true)
	for i, ok := range q.registered {
		if ok && !other.queue.registered[i] {
			t.Fatal("key remained reserved", i)
		}
	}
}

// Only opt in on an isolated display. This generates real virtual-key
// input, which must never be sent to the user's desktop by default.
func TestWindowsMediaInput(t *testing.T) {
	if os.Getenv("YAKKER_TEST_KEY_INPUT") != "1" {
		t.Skip("requires an isolated desktop")
	}
	events := make(chan string, 16)
	k := newWindowsKeys(func(action string) { events <- action })
	defer k.close()
	k.update(true)
	if slices.Contains(k.queue.registered[:], false) {
		t.Fatal("need ownership of all transport keys before sending input")
	}
	send := keyUser32.NewProc("keybd_event")
	for i, want := range keyActions {
		vk := uintptr(keyFirst + i)
		send.Call(vk, 0, 1, 0) // KEYEVENTF_EXTENDEDKEY
		send.Call(vk, 0, 3, 0) // KEYEVENTF_EXTENDEDKEY | KEYEVENTF_KEYUP
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("key %#x got %q, want %q", vk, got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no event", want)
		}
	}
}
