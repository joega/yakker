//go:build gio && (linux || windows || (darwin && !ios)) && !yakker_portable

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
	"slices"
	"strconv"
	"sync"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// The GUI child only uses inherited anonymous pipes. The optional Linux
// shell adapter has its own authenticated local transport.
var guiChild = flag.Bool("gui-child", false, "internal presentation process")

type guiRequest struct {
	Op         string
	Args       []string
	Library    *recording.Request
	Start, End int64
	Generation uint64
	Samples    []int16
	Loop       bool
}
type guiReply struct {
	Error                    string
	State                    transportState
	Library                  recording.Reply
	Frozen                   []byte
	Stations                 []station
	Bench, Expanded, Managed bool
	Owner                    uint32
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
func (c *guiClient) Freeze(a, b int64, generation uint64) (*engine.FrozenAudio, error) {
	r, err := c.call(guiRequest{Op: "freeze", Start: a, End: b, Generation: generation})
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
	watchGUIOwner(hello.Owner)
	*bench, *expanded = hello.Bench, hello.Expanded
	r := &recorder{backend: c, stations: hello.Stations, current: hello.Stations[0]}
	s := &session{ctx: ctx, r: r, dataDir: filepath.Join(base, "yakker-go"), remote: c, managed: hello.Managed}
	s.l.backend = c
	if err := s.refresh(); err != nil {
		if !s.managed {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		s.snapshot = &recording.Snapshot{}
		s.check(err)
	}
	runUI(s)
	return true
}

func (p *panel) transportSnapshot() transportState {
	s := transportState{Marks: slices.Clone(p.liveMarks()), Quick: p.quick, WidgetRevision: p.widgetRevision, Managed: p.managed, Active: p.p != nil, Index: p.index, Volume: p.volume, Muted: p.muted, Paused: p.paused,
		LiveOnly: p.liveOnly, Buffer: p.bufferMinutes, History: p.historyFloor, Retry: p.retry.Load(),
		Deadline: p.sleepDeadline.Load(), Head: p.head(), Clip: p.l.clip, Generation: p.generation}
	if t := p.program.Load(); t != nil {
		s.Program = *t
	}
	if p.p != nil {
		s.End, s.Cursor, s.Played = p.stats()
		s.Floor = p.p.HistoryFloor()
		s.Expired = p.historyExpired()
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
	// A child may have read a different file. Its Listening field cannot
	// authorize a write after the owner failed to load preferences.
	if p.Listening == nil {
		return errUnreadablePreferences
	}
	var next preferences
	if len(raw) >= maxPreferencesBytes {
		return errors.New("oversized preferences")
	}
	if err := json.Unmarshal([]byte(raw), &next); err != nil {
		return err
	}
	old, mode := p.preferences, p.mode
	p.preferences = next
	p.applyTheme(next)
	if err := p.saveCatalog(len(old.Custom)); err != nil {
		p.preferences, p.mode = old, mode
		return err
	}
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
		r.Bench, r.Expanded, r.Managed = *bench, p.expanded, p.managed
	case "state":
	case "liveAction":
		if arg(2) != strconv.FormatUint(p.generation, 10) {
			return errors.New("Station changed, try again")
		}
		value, err := strconv.ParseInt(arg(1), 10, 64)
		if err != nil {
			return err
		}
		if arg(0) == "renameLive" {
			return p.renameLive(value, arg(3))
		}
		return p.liveAction(arg(0), value)
	case "select", "tune":
		if n < 0 || n >= len(p.r.stations) {
			return errors.New("unknown station")
		}
		if q.Op == "tune" {
			return p.tune(n)
		}
		p.selectStation(n)
	case "retry":
		return p.retryStream()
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
		// A delayed GUI event must not undo a newer edit from the bar.
		if arg(1) != strconv.FormatUint(p.widgetRevision, 10) {
			return errors.New("settings changed from the bar, retry your edit")
		}
		return p.acceptPreferences(arg(0))
	case "freeze":
		// The owner may have retuned since the child marked its range.
		// Identical frame offsets on the new station are unrelated audio.
		if q.Generation != p.generation || p.liveOnly || p.head().ID != "" {
			return errors.New("Audio changed, reopen Clip")
		}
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
		return p.hostCommand(q, pid)
	}
	return nil
}

// Both transports must check the owner's current playhead under p.ui.
// A GUI snapshot can predate a tray or widget action.
func (p *panel) ownerLibrary(q recording.Request) (recording.Reply, error) {
	if p.changing || p.r == nil || p.r.backend == nil {
		return recording.Reply{}, errors.New("recorder unavailable")
	}
	switch q.Action {
	case "startRetro":
		if q.Generation != p.generation {
			return recording.Reply{}, errors.New("Station changed, try again")
		}
		return p.startRetro(q, q.RetroSeconds, q.MarkID)
	case "metadataPreview", "metadataRestore":
		if p.active() {
			return recording.Reply{}, errors.New("stop listening before restoring recording metadata")
		}
	case "deleteRecording", "removeClip":
		if p.active() && p.head().ID == q.ID {
			return recording.Reply{}, errors.New("stop playback before removing this item")
		}
	}
	return p.r.backend.Request(q)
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
		p.ui.Lock()
		if q.Op == "library" && q.Library != nil {
			r.Library, err = p.ownerLibrary(*q.Library)
		} else {
			err = p.guiCommand(q, pid, &r)
			if err == nil && q.Op != "hello" && q.Op != "preview" && q.Op != "freeze" {
				r.State = p.transportSnapshot()
				if q.Op == "liveAction" {
					r.State.LiveFeedback = p.status
				}
			}
		}
		p.ui.Unlock()
		if err != nil {
			r.Error = err.Error()
		}
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
}

func (p *panel) launchGUI(extra ...*os.File) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "-gui-child", "-data", filepath.Dir(p.dataDir))
	configureChild(cmd)
	cmd.ExtraFiles = extra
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
