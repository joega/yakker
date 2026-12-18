//go:build gio && !yakker_portable

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"syscall"

	"gioui.org/app"
	"github.com/godbus/dbus/v5"
)

var splitPlayer = flag.Bool("split", false, "keep the Linux playback owner available over MPRIS after closing the player")
var backgroundStart = flag.Bool("background", false, "start the Linux playback owner without a window")

type hostWindow struct {
	split, hidden, quitting bool
	wake                    chan struct{}
}

func configureChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
func watchGUIOwner(pid uint32) {
	if uint32(os.Getppid()) != pid {
		os.Exit(1)
	}
}
func (*panel) applyTheme(preferences) {}
func (p *panel) inTray() bool         { return p.hidden }
func (*panel) engineOnly() bool       { return false }
func (*panel) awaitWindow() bool      { return true }
func (*panel) backgroundControls(C)   {}
func (p *panel) recorderOwner() string {
	if p.remote != nil {
		return "Closing keeps the player running. Reopen Yakker to show the window."
	}
	return "Window owns the recorder. Keep it open for schedules."
}

type mediaRoot struct{ m *mediaBus }

func (r mediaRoot) Raise() *dbus.Error {
	return r.m.dispatch(func(p *panel) {
		if p.hidden && !p.quitting {
			p.hidden = false
			p.wakeOwner()
		}
	})
}
func (r mediaRoot) Quit() *dbus.Error {
	p := r.m.panel
	p.ui.Lock()
	defer p.ui.Unlock()
	if !p.hidden {
		return dbus.MakeFailedError(errors.New("close the player window before quitting the engine"))
	}
	if p.r.manager != nil && p.r.manager.NoticeSnapshot(nil).ActiveCount > 0 {
		return dbus.MakeFailedError(errors.New("stop active recordings before quitting"))
	}
	p.quitting = true
	p.wakeOwner()
	return nil
}
func (p *panel) wakeOwner() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}
func (p *panel) hostEvent(event any) {
	if p.remote == nil {
		return
	}
	if _, ok := event.(app.DestroyEvent); ok {
		p.ui.Lock()
		p.check(p.control("closing", fmt.Sprint(p.expanded)))
		p.ui.Unlock()
	}
}
func (p *panel) hostCommand(q guiRequest, _ uint32) error {
	switch q.Op {
	case "closing":
		p.expanded = len(q.Args) > 0 && q.Args[0] == "true"
		p.hidden = true
	default:
		return errors.New("unknown window command")
	}
	return nil
}

func (p *panel) superviseGUI() bool {
	if !p.split {
		return false
	}
	for {
		p.ui.Lock()
		hidden, quit := p.hidden, p.quitting
		p.ui.Unlock()
		if quit {
			return true
		}
		if hidden {
			<-p.wake
			continue
		}
		err := p.launchGUI()
		p.ui.Lock()
		p.l.preview.set(nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Yakker GUI:", err)
			p.hidden = true
		}
		p.ui.Unlock()
		debug.FreeOSMemory()
	}
}
