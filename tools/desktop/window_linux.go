//go:build gio && !yakker_portable

package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"gioui.org/app"
	"github.com/godbus/dbus/v5"
)

var splitPlayer = flag.Bool("split", false, "keep the Linux playback owner available over MPRIS after closing the player")
var backgroundStart = flag.Bool("background", false, "start the Linux playback owner without a window")

var quitBackground = flag.Bool("quit-background", false, "quit this library's hidden Linux player")

func init() { existingSession = existingLinuxSession }

// Scope relaunches to the requested library even if another instance has
// the desktop-wide MPRIS name. No library paths are sent over the bus.
func ownerName(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	return fmt.Sprintf("io.github.joega.Yakker.Library_%x", sha256.Sum256([]byte(dir)))
}
func existingLinuxSession(ctx context.Context, dir string) (bool, error) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		if *quitBackground {
			return false, errors.New("no session bus")
		}
		return false, nil
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		if *quitBackground {
			return false, err
		}
		return false, nil
	}
	defer bus.Close()
	check, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	name := ownerName(dir)
	var owned bool
	err = bus.BusObject().CallWithContext(check, "org.freedesktop.DBus.NameHasOwner", 0, name).Store(&owned)
	if err != nil || !owned {
		if *quitBackground {
			return false, errors.New("no split player for this library")
		}
		return false, nil
	}
	method := "Raise"
	if *quitBackground {
		method = "Quit"
	} else if *backgroundStart {
		return true, nil
	}
	return true, bus.Object(name, mediaPath).CallWithContext(check, rootIF+"."+method, dbus.FlagNoAutoStart).Err
}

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
	case "service":
		if len(q.Args) != 1 {
			return errors.New("missing login recorder action")
		}
		err := p.manageService(q.Args[0])
		return errors.Join(err, p.reconnect())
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
		// Linux sends Pdeathsig when the creating thread exits. Keep it
		// attached until the GUI has exited, even across runtime thread churn.
		runtime.LockOSThread()
		err := p.launchGUI()
		runtime.UnlockOSThread()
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
