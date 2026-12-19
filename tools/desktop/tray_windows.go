//go:build gio && !yakker_portable

package main

/*
#cgo windows LDFLAGS: -luser32 -lshell32
#define UNICODE
#define _UNICODE
#include <windows.h>
#include <shellapi.h>
#include <stdint.h>
#include <stdbool.h>

enum {
    trayCallback = WM_APP + 0x351,
    // WM_APP + 0x352 restores the library owner, including Phase 5D.
    trayRefresh = WM_APP + 0x353, trayBalloon, trayShutdown,
    trayShow = 1, trayHide, trayPlay, trayPrev, trayNext, trayQuit, trayRecord
};

// A top-level tool window receives TaskbarCreated broadcasts. A message-only
// HWND would silently lose its icon on every Explorer restart.
static uintptr_t trayCreate(uintptr_t proc) {
    WNDCLASSW wc = {0};
    wc.lpfnWndProc = (WNDPROC)proc;
    wc.hInstance = GetModuleHandleW(NULL);
    wc.lpszClassName = L"YakkerTrayWindow";
    if (!RegisterClassW(&wc) && GetLastError() != ERROR_CLASS_ALREADY_EXISTS) return 0;
    return (uintptr_t)CreateWindowExW(WS_EX_TOOLWINDOW, wc.lpszClassName, L"Yakker tray",
        WS_POPUP, 0, 0, 0, 0, NULL, NULL, wc.hInstance, NULL);
}
static UINT trayTaskbarCreated(void) { return RegisterWindowMessageW(L"TaskbarCreated"); }
static void trayRun(void) {
    MSG msg;
    while (GetMessageW(&msg, NULL, 0, 0) > 0) {
        TranslateMessage(&msg);
        DispatchMessageW(&msg);
    }
}
static BOOL trayPost(uintptr_t hwnd, UINT msg, WPARAM w, LPARAM l) {
    return PostMessageW((HWND)hwnd, msg, w, l);
}
static uintptr_t trayDefault(uintptr_t hwnd, UINT msg, WPARAM w, LPARAM l) {
    return DefWindowProcW((HWND)hwnd, msg, w, l);
}
static void trayDispose(uintptr_t hwnd) {
    NOTIFYICONDATAW n = {0};
    n.cbSize = sizeof(n);
    n.hWnd = (HWND)hwnd;
    n.uID = 1;
    Shell_NotifyIconW(NIM_DELETE, &n);
    DestroyWindow(n.hWnd);
}
// LoadIcon returns a shared, system-sized icon from the multi-resolution
// executable resource. It stays valid when the player window closes.
static HICON yakkerWaveform(void) {
    return LoadIconW(GetModuleHandleW(NULL), MAKEINTRESOURCEW(32512));
}
static BOOL trayIcon(uintptr_t hwnd, DWORD op, const WCHAR *tip) {
    NOTIFYICONDATAW n = {0};
    n.cbSize = sizeof(n);
    n.hWnd = (HWND)hwnd;
    n.uID = 1;
    n.uFlags = NIF_TIP;
    lstrcpynW(n.szTip, tip, ARRAYSIZE(n.szTip));
    if (op == NIM_ADD) {
        n.uFlags |= NIF_MESSAGE | NIF_ICON;
        n.uCallbackMessage = trayCallback;
        n.hIcon = yakkerWaveform();
        if (!n.hIcon) n.hIcon = LoadIconW(NULL, IDI_APPLICATION);
    }
    return Shell_NotifyIconW(op, &n);
}
static BOOL trayNotice(uintptr_t hwnd, const WCHAR *title, const WCHAR *body) {
    NOTIFYICONDATAW n = {0};
    n.cbSize = sizeof(n);
    n.hWnd = (HWND)hwnd;
    n.uID = 1;
    n.uFlags = NIF_INFO;
    n.hBalloonIcon = yakkerWaveform();
    n.dwInfoFlags = NIIF_RESPECT_QUIET_TIME |
        (n.hBalloonIcon ? (NIIF_USER | NIIF_LARGE_ICON) : NIIF_INFO);
    lstrcpynW(n.szInfoTitle, title, ARRAYSIZE(n.szInfoTitle));
    lstrcpynW(n.szInfo, body, ARRAYSIZE(n.szInfo));
    return Shell_NotifyIconW(NIM_MODIFY, &n);
}
static void trayPopup(uintptr_t hwnd, bool playing, int recordings, bool hidden, bool recording) {
    POINT pt;
    if (!GetCursorPos(&pt)) return;
    HMENU menu = CreatePopupMenu();
    if (!menu) return;
    AppendMenuW(menu, MF_STRING, hidden ? trayShow : trayHide,
        hidden ? L"Show Yakker" : L"Hide to tray");
    AppendMenuW(menu, MF_SEPARATOR, 0, NULL);
    AppendMenuW(menu, MF_STRING, trayPlay, playing ? L"Pause" : L"Play");
    AppendMenuW(menu, MF_STRING, trayPrev, L"Previous station");
    AppendMenuW(menu, MF_STRING, trayNext, L"Next station");
    AppendMenuW(menu, MF_SEPARATOR, 0, NULL);
    AppendMenuW(menu, MF_STRING, trayRecord, recording ? L"Stop recording this station" : L"Record this station");
    AppendMenuW(menu, MF_STRING, trayQuit, recordings > 0 ? L"Quit and stop recording" : L"Quit Yakker");
    SetForegroundWindow((HWND)hwnd);
    TrackPopupMenu(menu, TPM_RIGHTBUTTON | TPM_BOTTOMALIGN, pt.x, pt.y, 0, (HWND)hwnd, NULL);
    PostMessageW((HWND)hwnd, WM_NULL, 0, 0);
    DestroyMenu(menu);
}
*/
import "C"

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type trayState struct {
	playing    bool
	recordings int
	hidden     bool
	recording  bool
}
type trayNoticeText struct{ title, body string }

type windowsTray struct {
	hwnd    uintptr
	taskbar uint32
	done    chan struct{}
	actions chan string
	notices chan trayNoticeText
	stop    sync.Once
	mu      sync.Mutex
	state   trayState
}

var (
	trayWindows sync.Map // HWND -> *windowsTray, only for the lifetime of the HWND
	trayProc    = windows.NewCallback(trayWindowProc)
)

func newWindowsTray(action func(string)) *windowsTray {
	t := &windowsTray{done: make(chan struct{}), actions: make(chan string, 16), notices: make(chan trayNoticeText, 16)}
	ready := make(chan bool, 1)
	go t.run(ready)
	if !<-ready {
		return nil
	}
	// Never block a Win32 callback on Gio layout, playback or a confirmation.
	go func() {
		for {
			select {
			case <-t.done:
				return
			case cmd := <-t.actions:
				action(cmd)
			}
		}
	}()
	return t
}

func (t *windowsTray) run(ready chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	t.taskbar = uint32(C.trayTaskbarCreated())
	t.hwnd = uintptr(C.trayCreate(C.uintptr_t(trayProc)))
	if t.hwnd == 0 {
		ready <- false
		return
	}
	trayWindows.Store(t.hwnd, t)
	defer trayWindows.Delete(t.hwnd)
	defer C.trayDispose(C.uintptr_t(t.hwnd))
	if !t.icon(C.NIM_ADD) {
		ready <- false
		return
	}
	ready <- true
	C.trayRun()
}

func (t *windowsTray) post(msg uint32, w, l uintptr) bool {
	select {
	case <-t.done:
		return false
	default:
	}
	return C.trayPost(C.uintptr_t(t.hwnd), C.UINT(msg), C.WPARAM(w), C.LPARAM(l)) != 0
}

func (t *windowsTray) close() {
	t.stop.Do(func() {
		// A modal popup may otherwise hold shutdown until the user clicks.
		t.post(C.WM_CANCELMODE, 0, 0)
		t.post(C.trayShutdown, 0, 0)
		<-t.done
	})
}

func (t *windowsTray) snapshot() trayState {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

func (t *windowsTray) update(playing bool, recordings int, hidden, recording bool) {
	next := trayState{playing, recordings, hidden, recording}
	t.mu.Lock()
	changed := next != t.state
	t.state = next
	t.mu.Unlock()
	if changed {
		t.post(C.trayRefresh, 0, 0)
	}
}

func (t *windowsTray) notify(title, body string) {
	select {
	case <-t.done:
	case t.notices <- trayNoticeText{title, body}:
		t.post(C.trayBalloon, 0, 0)
	default:
	}
}

func (s trayState) tip() string {
	label := "Yakker"
	if s.playing {
		label += " · Playing"
	}
	if s.recordings > 0 {
		label += fmt.Sprintf(" · Recording (%d)", s.recordings)
	}
	return label
}

// Win32 sizes include the terminating NUL. Never split a surrogate pair.
func trayText(s string, n int) *C.WCHAR {
	units := utf16.Encode([]rune(strings.ReplaceAll(s, "\x00", " ")))
	if len(units) >= n {
		units = units[:n-1]
		if len(units) > 0 && units[len(units)-1] >= 0xd800 && units[len(units)-1] <= 0xdbff {
			units = units[:len(units)-1]
		}
	}
	return (*C.WCHAR)(unsafe.Pointer(&append(units, 0)[0]))
}

func (t *windowsTray) icon(op C.DWORD) bool {
	return C.trayIcon(C.uintptr_t(t.hwnd), op, trayText(t.snapshot().tip(), 128)) != 0
}

func (t *windowsTray) balloon(text trayNoticeText) bool {
	return C.trayNotice(C.uintptr_t(t.hwnd), trayText(text.title, 64), trayText(text.body, 256)) != 0
}

func (t *windowsTray) send(cmd string) {
	select {
	case t.actions <- cmd:
	default:
	}
}

func trayWindowProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	v, ok := trayWindows.Load(hwnd)
	if !ok {
		return uintptr(C.trayDefault(C.uintptr_t(hwnd), C.UINT(msg), C.WPARAM(w), C.LPARAM(l)))
	}
	t := v.(*windowsTray)
	switch msg {
	case playerRestore:
		t.send("show")
	case C.trayShutdown:
		C.EndMenu()
		C.PostQuitMessage(0)
	case C.WM_CLOSE:
		t.send("quit")
	case C.trayRefresh:
		if !t.icon(C.NIM_MODIFY) && !t.icon(C.NIM_ADD) {
			t.send("show")
		}
	case C.trayBalloon:
		select {
		case text := <-t.notices:
			t.balloon(text)
		default:
		}
	case C.trayCallback:
		if w != 1 {
			return 0
		}
		switch l {
		case C.WM_LBUTTONUP, C.NIN_SELECT, C.NIN_KEYSELECT, C.NIN_BALLOONUSERCLICK:
			t.send("show")
		case C.WM_RBUTTONUP, C.WM_CONTEXTMENU:
			state := t.snapshot()
			C.trayPopup(C.uintptr_t(hwnd), C.bool(state.playing), C.int(state.recordings), C.bool(state.hidden), C.bool(state.recording))
		}
	case C.WM_COMMAND:
		switch uint16(w) {
		case C.trayShow:
			t.send("show")
		case C.trayHide:
			t.send("hide")
		case C.trayPlay:
			t.send("play")
		case C.trayPrev:
			t.send("prev")
		case C.trayNext:
			t.send("next")
		case C.trayRecord:
			t.send("record")
		case C.trayQuit:
			t.send("quit")
		}
	default:
		if msg != 0 && msg == t.taskbar {
			if !t.icon(C.NIM_ADD) && !t.icon(C.NIM_MODIFY) {
				t.send("show")
			}
			return 0
		}
		return uintptr(C.trayDefault(C.uintptr_t(hwnd), C.UINT(msg), C.WPARAM(w), C.LPARAM(l)))
	}
	return 0
}
