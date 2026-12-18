//go:build gio && !yakker_portable

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"strconv"
	"time"

	"golang.org/x/sys/windows"
)

func configureChild(*exec.Cmd) {}
func watchGUIOwner(pid uint32) {
	// A crashed owner must not leave an orphaned window or stale controls.
	owner, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	go func() {
		if state, e := windows.WaitForSingleObject(owner, windows.INFINITE); e == nil && state == windows.WAIT_OBJECT_0 {
			os.Exit(1)
		}
		windows.CloseHandle(owner)
	}()
}
func (p *panel) applyTheme(next preferences) {
	if next.Listening != nil {
		p.mode = next.Listening.Theme
	}
}
func (p *panel) hostCommand(q guiRequest, pid uint32) error {
	arg := func(i int) string {
		if i < len(q.Args) {
			return q.Args[i]
		}
		return ""
	}
	n, _ := strconv.Atoi(arg(0))
	switch q.Op {
	case "window":
		h := uintptr(n)
		var owner uint32
		windows.GetWindowThreadProcessId(windows.HWND(h), &owner)
		if h == 0 || owner != pid {
			return errors.New("unexpected GUI window")
		}
		playerHWND.Store(h)
		if p.quitting || p.winMedia.hidden {
			playerPost.Call(h, 0x10, 0, 0)
		}
	case "cancelClose":
		p.quitting = false
		p.winMedia.hidden = false
		p.hideRequested = false
	case "closing":
		p.expanded = arg(0) == "true"
		if !p.quitting && !p.hideRequested && !p.winMedia.hidden {
			if !*bench && (p.CloseToTray || p.p != nil || keepRecorder(p.r.manager.Snapshot())) {
				p.winMedia.hidden = true
			} else {
				p.quitting = true
			}
		}
		p.hideRequested = false
		playerHWND.Store(0)
	case "key":
		p.winMedia.keys.deliver(arg(0), true, time.Now())
	default:
		return errors.New("unknown window command")
	}
	return nil
}

// Only the tray owner starts a renderer. Its exit releases all driver memory
// without touching playback, scheduled jobs, the library lock or the ring.
func (p *panel) superviseGUI() bool {
	if p.remote != nil || p.winMedia.tray == nil {
		return false
	}
	for p.awaitWindow() {
		err := p.launchGUI()
		p.ui.Lock()
		playerHWND.Store(0)
		p.l.preview.set(nil)
		p.hideRequested = false
		if err != nil && !p.quitting {
			p.winMedia.hidden = true
			p.winMedia.tray.notify("Yakker window closed", "Select Show Yakker to reopen the player.")
			fmt.Fprintln(os.Stderr, err)
		}
		p.ui.Unlock()
		debug.FreeOSMemory()
	}
	return true
}
