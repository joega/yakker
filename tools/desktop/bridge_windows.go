//go:build gio && !yakker_portable

package main

import (
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
	"golang.org/x/sys/windows"
)

// The only endpoints are inherited anonymous pipes. There is no listening
// port, shared connection file or independently discoverable command server.
var guiChild = flag.Bool("gui-child", false, "internal Windows presentation process")

type guiRequest struct {
	Op         string
	Args       []string
	Library    *recording.Request
	Start, End int64
	Samples    []int16
	Loop       bool
}
type guiReply struct {
	Error           string
	State           transportState
	Library         recording.Reply
	Frozen          []byte
	Stations        []station
	Bench, Expanded bool
	Owner           uint32
}
type guiClient struct {
	mu      sync.Mutex
	send    *gob.Encoder
	receive *gob.Decoder
}

func (c *guiClient) call(q guiRequest) (guiReply, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var r guiReply
	if err := c.send.Encode(q); err != nil {
		return r, err
	}
	if err := c.receive.Decode(&r); err != nil {
		return r, err
	}
	if r.Error != "" {
		return r, errors.New(r.Error)
	}
	return r, nil
}
func (c *guiClient) Control(op string, args ...string) (transportState, error) {
	r, err := c.call(guiRequest{Op: op, Args: args})
	return r.State, err
}
func (c *guiClient) Request(q recording.Request) (recording.Reply, error) {
	r, err := c.call(guiRequest{Op: "library", Library: &q})
	return r.Library, err
}
func (c *guiClient) Freeze(a, b int64) (*engine.FrozenAudio, error) {
	r, err := c.call(guiRequest{Op: "freeze", Start: a, End: b})
	if err != nil {
		return nil, err
	}
	return engine.UnmarshalLive(r.Frozen)
}
func (c *guiClient) Preview(samples []int16, loop bool) error {
	_, err := c.call(guiRequest{Op: "preview", Samples: samples, Loop: loop})
	return err
}

func init() { childSession = runGUIChild }
func runGUIChild(ctx context.Context, base string, _ []station) bool {
	if !*guiChild {
		return false
	}
	c := &guiClient{send: gob.NewEncoder(os.Stdout), receive: gob.NewDecoder(os.Stdin)}
	// Recording commands may log JSON to stdout. Keep the protocol private.
	os.Stdout = os.Stderr
	hello, err := c.call(guiRequest{Op: "hello"})
	if err != nil || len(hello.Stations) == 0 {
		fmt.Fprintln(os.Stderr, "GUI handshake failed", err)
		os.Exit(1)
	}
	// A crashed owner must not leave an orphaned window or stale controls.
	owner, err := windows.OpenProcess(windows.SYNCHRONIZE, false, hello.Owner)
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
	*bench, *expanded = hello.Bench, hello.Expanded
	r := &recorder{backend: c, stations: hello.Stations, current: hello.Stations[0]}
	s := &session{ctx: ctx, r: r, dataDir: filepath.Join(base, "yakker-go"), remote: c}
	s.l.backend = c
	if err := s.refresh(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	runUI(s)
	return true
}

func (p *panel) transportSnapshot() transportState {
	s := transportState{Active: p.p != nil, Index: p.index, Volume: p.volume, Muted: p.muted, Paused: p.paused,
		LiveOnly: p.liveOnly, Buffer: p.bufferMinutes, History: p.historyFloor, Retry: p.retryFrame.Load(),
		Deadline: p.sleepDeadline.Load(), Head: p.head(), Clip: p.l.clip, Generation: p.generation}
	if t := p.program.Load(); t != nil {
		s.Program = *t
	}
	if p.p != nil {
		s.End, s.Cursor, s.Played = p.stats()
		s.Floor = p.p.HistoryFloor()
		if s.Head.ID == "" && !s.LiveOnly {
			s.Peaks = make([]uint16, 256)
			p.p.WaveformFrom(s.Peaks, s.History)
		}
	}
	if s.Head.ID != "" {
		for _, item := range p.l.items {
			if item.ID == s.Head.ID {
				s.Items = []recording.Recording{{ID: item.ID, Label: item.Label, StationID: item.StationID, StationName: item.StationName}}
				break
			}
		}
	}
	return s
}

func (p *panel) acceptPreferences(raw string) error {
	var next preferences
	if len(raw) >= maxPreferencesBytes {
		return errors.New("oversized preferences")
	}
	if err := json.Unmarshal([]byte(raw), &next); err != nil {
		return err
	}
	old, mode := p.preferences, p.mode
	p.preferences = next
	if next.Listening != nil {
		p.mode = next.Listening.Theme
	}
	if err := p.savePreferences(); err != nil {
		p.preferences, p.mode = old, mode
		return err
	}
	p.nextBuffer, p.recordMinutes = next.Buffer, next.Minutes
	p.r.stations = append(p.r.stations[:len(p.r.stations)-len(old.Custom)], next.Custom...)
	p.index = max(0, slices.IndexFunc(p.r.stations, func(st station) bool { return st.ID == p.r.current.ID }))
	p.r.current = p.r.stations[p.index]
	return nil
}

// Commands are dispatched under the same lock as tray actions. Never hold
// that lock across pipe I/O, including a blocked or closing renderer.
func (p *panel) guiCommand(q guiRequest, pid uint32, r *guiReply) error {
	a := q.Args
	arg := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	n, _ := strconv.Atoi(arg(0))
	switch q.Op {
	case "hello":
		r.Owner = uint32(os.Getpid())
		r.Stations = slices.Clone(p.r.stations[:len(p.r.stations)-len(p.Custom)])
		r.Bench, r.Expanded = *bench, p.expanded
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
	case "state":
	case "select", "tune":
		if n < 0 || n >= len(p.r.stations) {
			return errors.New("unknown station")
		}
		if q.Op == "tune" {
			return p.tune(n)
		}
		p.selectStation(n)
	case "toggle":
		return p.toggle()
	case "stop":
		p.stopAudio()
	case "live":
		return p.live()
	case "mute":
		p.mute()
	case "gain":
		p.gain(max(0, min(n, 100)))
	case "timer":
		p.setTimer(n)
	case "skip":
		p.skip(arg(0))
	case "seek":
		v, e := strconv.ParseFloat(arg(0), 64)
		if e != nil {
			return e
		}
		return p.seek(v)
	case "play":
		return p.play(arg(0))
	case "restart":
		return p.restartSaved(arg(0), arg(1) == "true")
	case "jump":
		v, e := strconv.ParseFloat(arg(1), 64)
		if e != nil {
			return e
		}
		return p.jumpSaved(arg(0), v)
	case "adjust":
		return p.adjust(arg(0), arg(1))
	case "preferences":
		return p.acceptPreferences(arg(0))
	case "freeze":
		if p.p == nil {
			return errors.New("no active player")
		}
		audio, e := p.p.Freeze(q.Start, q.End)
		if e != nil {
			return e
		}
		r.Frozen, e = audio.MarshalLive()
		return e
	case "preview":
		return p.setPreview(q.Samples, q.Loop)
	default:
		return errors.New("unknown window command")
	}
	return nil
}
func (p *panel) serveGUI(in io.Reader, out io.Writer, pid uint32) error {
	dec, enc := gob.NewDecoder(in), gob.NewEncoder(out)
	for {
		var q guiRequest
		if err := dec.Decode(&q); err != nil {
			return err
		}
		var r guiReply
		var err error
		if q.Op == "library" && q.Library != nil {
			r.Library, err = p.r.backend.Request(*q.Library)
		} else {
			p.ui.Lock()
			err = p.guiCommand(q, pid, &r)
			if err == nil && q.Op != "hello" && q.Op != "preview" && q.Op != "freeze" {
				r.State = p.transportSnapshot()
			}
			p.ui.Unlock()
		}
		if err != nil {
			r.Error = err.Error()
		}
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
}

func (p *panel) launchGUI() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "-gui-child", "-data", filepath.Dir(p.dataDir))
	cmd.Stderr = os.Stderr
	out, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer out.Close()
	in, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer in.Close()
	if err = cmd.Start(); err != nil {
		return err
	}
	err = p.serveGUI(in, out, uint32(cmd.Process.Pid))
	out.Close()
	if !errors.Is(err, io.EOF) {
		_ = cmd.Process.Kill()
	}
	return cmd.Wait()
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
