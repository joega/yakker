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
	"gioui.org/io/system"
	"github.com/godbus/dbus/v5"
	"github.com/joega/yakker/internal/recording"
)

var splitPlayer = flag.Bool("split", false, "keep the Linux playback owner available over MPRIS after closing the player")
var backgroundStart = flag.Bool("background", false, "start the Linux playback owner without a window")

var quitBackground = flag.Bool("quit-background", false, "quit this library's hidden Linux player")

func init() {
	existingSession = existingLinuxSession
	listeningControls = (*panel).linuxListening
}

const (
	backgroundBusy   = "busy"
	backgroundAlways = "always"
)

func (p *panel) wantsBackground() bool {
	return *splitPlayer || *backgroundStart || p.Background == backgroundBusy || p.Background == backgroundAlways
}

func (p *panel) setBackground(mode string) {
	old := p.Background
	p.Background = mode
	if err := p.savePreferences(); err != nil {
		p.Background = old
		p.check(err)
		return
	}
	p.status = ""
	if p.remote == nil && mode != "" {
		p.status = "Restart Yakker to enable background playback."
	}
}

func (p *panel) linuxListening(g C) {
	text := "On close   ·   Busy includes playback, recordings and schedules"
	if p.remote == nil && p.Background != "" {
		text = "On close   ·   Restart to enable. A desktop session bus is required."
	}
	if p.remote != nil && *splitPlayer {
		text = "This launch stays in the background. Choices apply next launch."
	}
	p.label(g, 24, 480, width(g)-48, 26, 13, p.sub, false, text)
	for i, item := range []struct{ mode, label string }{{"", "Exit"}, {backgroundBusy, "Keep if busy"}, {backgroundAlways, "Always keep"}} {
		p.chip(g, "background"+item.mode, item.label, 24+i*126, 509, 118, p.Background == item.mode, func() { p.setBackground(item.mode) })
	}
	if p.remote != nil {
		action := p.destructive("quitBackground", "Quit now", func() {
			if err := p.control("quit"); err != nil {
				p.check(err)
				return
			}
			p.w.Perform(system.ActionClose)
		})
		p.chip(g, "quitBackground", action.label, 402, 509, 116, false, action.run)
	}
}

// A managed recorder has its own lifetime. Only locally owned work
// needs this process to remain available for the next capture.
func keepLinuxOwner(mode string, active bool, local recording.Snapshot) bool {
	if local.ActiveCount > 0 || mode == backgroundAlways {
		return true
	}
	if mode != backgroundBusy {
		return false
	}
	if active {
		return true
	}
	for _, s := range local.Schedules {
		if s.Enabled {
			return true
		}
	}
	return false
}

func (p *panel) keepOnClose() bool {
	if *splitPlayer || *backgroundStart {
		return true
	}
	var local recording.Snapshot
	if p.r.manager != nil {
		local = p.r.manager.Snapshot()
	}
	return keepLinuxOwner(p.Background, p.active() || p.head().ID != "", local)
}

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
	widgetLib               widgetLibrarySession
	split, hidden, quitting bool
	wake                    chan struct{}
}

func configureChild(cmd *exec.Cmd) {
	if *splitPlayer || *backgroundStart {
		// Tell the window about a one-launch override without changing saved preferences.
		cmd.Args = append(cmd.Args, "-split")
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
func watchGUIOwner(pid uint32) {
	if uint32(os.Getppid()) != pid {
		os.Exit(1)
	}
}
func (p *panel) applyTheme(next preferences) {
	if next.Listening != nil {
		p.mode = next.Listening.Theme
	}
}
func (p *panel) inTray() bool       { return p.hidden }
func (*panel) engineOnly() bool     { return false }
func (*panel) awaitWindow() bool    { return true }
func (*panel) backgroundControls(C) {}
func (p *panel) recorderOwner() string {
	if p.remote != nil {
		return "See Listening for background playback and close behavior."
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
		if p.quick.Busy {
			return errors.New("Wait for Quick Save to finish")
		}
		if p.changing {
			return errors.New("recorder handoff already in progress")
		}
		if len(q.Args) != 1 {
			return errors.New("missing login recorder action")
		}
		err := p.manageService(q.Args[0])
		return errors.Join(err, p.reconnect())
	case "quit":
		if p.r.manager != nil && p.r.manager.NoticeSnapshot(nil).ActiveCount > 0 {
			return errors.New("stop active recordings before quitting")
		}
		p.quitting = true
	case "closing":
		p.expanded = len(q.Args) > 0 && q.Args[0] == "true"
		p.hidden = !p.quitting && p.keepOnClose()
		p.quitting = !p.hidden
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
