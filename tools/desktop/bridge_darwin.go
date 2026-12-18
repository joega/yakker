//go:build gio && !ios && !yakker_portable

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"strconv"
)

func configureChild(*exec.Cmd) {}

func watchGUIOwner(pid uint32) {
	if pid != uint32(os.Getppid()) {
		os.Exit(1)
	}
}

// Only the owner holds the write end. EOF also handles a killed owner when
// the renderer is minimized and no longer requesting transport snapshots.
func (p *panel) readOwner() {
	f := os.NewFile(3, "window control")
	if f == nil {
		os.Exit(1)
	}
	defer f.Close()
	var b [1]byte
	for {
		if _, err := f.Read(b[:]); err != nil {
			os.Exit(1)
		}
		switch b[0] {
		case 'C':
			macCloseWindow()
		case 'S':
			macShowWindow()
		}
	}
}

func (p *panel) applyTheme(next preferences) {
	if next.Listening != nil {
		p.mode = next.Listening.Theme
	}
}
func (p *panel) hostCommand(q guiRequest, pid uint32) error {
	switch q.Op {
	case "hidden", "unhidden":
		p.appHidden = q.Op == "hidden"
	case "attached":
		p.guiPID = pid
	case "cancelClose":
		p.pendingClose = false
		p.quitting = false
	case "closing":
		fromMenu := p.pendingClose
		p.pendingClose = false
		p.guiClosed = true
		if len(q.Args) > 0 {
			p.expanded = q.Args[0] == "true"
		}
		explicitQuit := len(q.Args) > 1 && q.Args[1] == "true"
		if p.quitting || explicitQuit || !p.menuReady || (*bench && !p.qaStarted) ||
			!(fromMenu || p.CloseToTray || p.active() || macKeepOpen(p.r.manager.Snapshot())) {
			p.quitting = true
		}
		p.hidden = true
	case "editor":
		p.editingCut = len(q.Args) > 0 && q.Args[0] == "true"
	default:
		return errors.New("unknown Mac window command")
	}
	return nil
}

func (p *panel) wakeOwner() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// A close request is outstanding until Gio acknowledges it or cancels it
// to protect an unsaved edit. Never signal a process by a recycled PID.
func (p *panel) requestClose(quit bool) {
	if quit {
		p.quitting = true
	}
	if p.windowPipe == nil || p.guiClosed {
		p.wakeOwner()
		return
	}
	if p.pendingClose {
		return
	}
	if _, err := p.windowPipe.Write([]byte{'C'}); err == nil {
		p.pendingClose = true
	}
}
func (p *panel) showWindow() {
	if p.quitting {
		return
	}
	p.hidden = false
	if p.windowPipe != nil && !p.guiClosed {
		if !p.pendingClose && p.appHidden {
			_, _ = p.windowPipe.Write([]byte{'S'})
		}
	} else {
		p.wakeOwner()
	}
}

func (p *panel) superviseGUI() bool {
	if p.remote != nil {
		return false
	}
	ready := <-macReady
	p.ui.Lock()
	p.menuReady = ready
	p.qaStarted = *bench && os.Getenv("YAKKER_MAC_BACKGROUND_QA") == "1"
	if p.qaStarted {
		go p.exerciseBackground()
	}
	p.ui.Unlock()
	for {
		p.ui.Lock()
		if p.quitting {
			p.ui.Unlock()
			return true
		}
		if p.hidden {
			p.ui.Unlock()
			<-p.wake
			continue
		}
		read, write, err := os.Pipe()
		if err != nil {
			p.ui.Unlock()
			fmt.Fprintln(os.Stderr, err)
			return true
		}
		p.windowPipe = write
		p.guiClosed = false
		p.ui.Unlock()
		err = p.launchGUI(read)
		read.Close()
		p.ui.Lock()
		write.Close()
		p.windowPipe = nil
		p.guiPID = 0
		p.pendingClose = false
		p.editingCut = false
		p.appHidden = false
		p.l.preview.set(nil)
		if !p.guiClosed && !p.quitting {
			p.hidden = true
			if !p.menuReady || (*bench && !p.qaStarted) {
				p.quitting = true
			}
			fmt.Fprintln(os.Stderr, "Yakker window exited unexpectedly:", err)
		}
		p.ui.Unlock()
		debug.FreeOSMemory()
	}
}

func (p *panel) reportClose() {
	p.check(p.control("closing", strconv.FormatBool(p.expanded), strconv.FormatBool(p.quitting)))
}
