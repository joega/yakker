//go:build gio && !yakker_portable

package main

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	keyUser32     = windows.NewLazySystemDLL("user32.dll")
	keyRegister   = keyUser32.NewProc("RegisterHotKey")
	keyUnregister = keyUser32.NewProc("UnregisterHotKey")
	keyPeek       = keyUser32.NewProc("PeekMessageW")
	keyGet        = keyUser32.NewProc("GetMessageW")
	keyPost       = keyUser32.NewProc("PostThreadMessageW")
)

const (
	keyFirst    = 0xb0 // VK_MEDIA_NEXT_TRACK through VK_MEDIA_PLAY_PAUSE
	keyNoRepeat = 0x4000
	keyHotkey   = 0x312
)

var keyActions = [...]string{"next", "prev", "stop", "play"}

// Windows sends WM_APPCOMMAND to the focused window even on devices
// that don't emit virtual keys. Strip the source and key-state flags.
// System volume, mute and unrelated commands stay with Windows.
func windowsAppCommand(lparam uintptr) string {
	switch command := (lparam >> 16) & 0xfff; {
	case command >= 11 && command <= 14:
		return keyActions[command-11]
	case command == 46:
		return "resume"
	case command == 47:
		return "pause"
	}
	return ""
}

type windowsKeys struct {
	action  func(string)
	queue   *keyQueue // owned by the serialized desktop loop
	mu      sync.Mutex
	last    string
	focused bool
	when    time.Time
}

func newWindowsKeys(action func(string)) *windowsKeys {
	return &windowsKeys{action: action}
}

func (k *windowsKeys) appCommand(lparam uintptr) bool {
	command := windowsAppCommand(lparam)
	if command == "" {
		return false
	}
	k.deliver(command, true, time.Now())
	return true
}

// A headset can send both WM_HOTKEY and WM_APPCOMMAND for one press.
// Pair only across sources, preserving rapid repeated presses on one device.
func (k *windowsKeys) deliver(command string, focused bool, now time.Time) {
	k.mu.Lock()
	if k.last == command && k.focused != focused && now.Sub(k.when) < 100*time.Millisecond {
		k.last = ""
		k.mu.Unlock()
		return
	}
	k.last, k.focused, k.when = command, focused, now
	k.mu.Unlock()
	k.action(command)
}

// RegisterHotKey with a null HWND binds to the calling thread. Give it
// its own blocking queue only while there is a playback session. This
// leaves the Gio event loop and another player's registrations untouched.
type keyQueue struct {
	thread     uint32
	registered [len(keyActions)]bool
	done       chan struct{}
	stopping   atomic.Bool
}

func (k *windowsKeys) update(active bool) {
	if !active {
		k.close()
		return
	}
	if k.queue != nil {
		return
	}
	q := &keyQueue{done: make(chan struct{})}
	ready := make(chan struct{})
	go q.run(k, ready)
	<-ready
	k.queue = q
}

func (k *windowsKeys) close() {
	q := k.queue
	if q == nil {
		return
	}
	k.queue = nil
	select {
	case <-q.done:
		return
	default:
	}
	// WM_NULL wakes GetMessage. If the queue is full, a pending message
	// will wake it instead. Never dispatch a queued key after shutdown.
	q.stopping.Store(true)
	keyPost.Call(uintptr(q.thread), 0, 0, 0)
	<-q.done
}

func (q *keyQueue) run(k *windowsKeys, ready chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(q.done)
	// MSG on both Windows amd64 and arm64.
	var msg struct {
		window         uintptr
		message        uint32
		wparam, lparam uintptr
		timestamp      uint32
		x, y           int32
		private        uint32
	}
	q.thread = windows.GetCurrentThreadId()
	keyPeek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	for i := range keyActions {
		vk := uintptr(keyFirst + i)
		ok, _, _ := keyRegister.Call(0, vk, keyNoRepeat, vk)
		q.registered[i] = ok != 0
	}
	defer func() {
		for i, ok := range q.registered {
			if ok {
				keyUnregister.Call(0, uintptr(keyFirst+i))
			}
		}
	}()
	close(ready)
	for {
		r, _, _ := keyGet.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 || q.stopping.Load() {
			return
		}
		if msg.message != keyHotkey || msg.wparam != msg.lparam>>16 {
			continue
		}
		i := msg.wparam - keyFirst
		if i < uintptr(len(keyActions)) && q.registered[i] {
			k.deliver(keyActions[i], false, time.Now())
		}
	}
}
