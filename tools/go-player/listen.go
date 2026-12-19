package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

func (l *listener) output() io.Writer {
	if l.cliOutput != nil {
		return l.cliOutput
	}
	return io.Discard
}

type listener struct {
	cliOutput     io.Writer
	preview       previewLoop
	deck          engine.Deck
	pathMu        sync.RWMutex
	backend       recording.Backend
	items         []recording.Recording
	clip          bool
	last          engine.Playhead
	saved         time.Time
	pending       []string
	writing       chan error
	asyncProgress bool
}

func frames(s float64) int64  { return int64(math.Round(s * sampleRate)) }
func seconds(n int64) float64 { return float64(n) / sampleRate }
func parseSeconds(raw string) (int64, error) {
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || !(v >= 0 && v <= 86400) {
		return 0, errors.New("expected seconds between 0 and 86400")
	}
	return frames(v), nil
}
func (l *listener) snapshot() (*recording.Snapshot, error) {
	reply, err := l.backend.Request(recording.Request{Action: "snapshot"})
	if err != nil {
		return nil, err
	}
	if reply.Snapshot == nil {
		return nil, errors.New("missing recording snapshot")
	}
	return reply.Snapshot, nil
}
func saveProgress(backend recording.Backend, id string, pos int64, completed bool) error {
	_, err := backend.Request(recording.Request{Action: "playbackProgress", ID: id, Position: seconds(pos), Completed: completed})
	return err
}

// Called by the command loop, never the audio device. Keep failed completion
// writes for retry so a transient service failure cannot reorder the parts.
func (l *listener) checkpoint(force bool) error {
	if l.writing != nil {
		err := <-l.writing
		l.writing = nil
		if err != nil && !force {
			return err
		}
	}
	h, ids, warnings := l.deck.Drain()
	for _, err := range warnings {
		fmt.Fprintln(os.Stderr, err)
	}
	if l.clip {
		return nil
	}
	l.pending = append(l.pending, ids...)
	if !force && l.asyncProgress {
		if len(l.pending) == 0 && !l.progressDue(h, false) {
			return nil
		}
		// The next checkpoint joins this write before touching pending/last/saved.
		// Capture the backend so a service replacement cannot redirect this write.
		done := make(chan error, 1)
		l.writing = done
		backend := l.backend
		go func() { done <- l.flushProgress(backend, h, false) }()
		return nil
	}
	return l.flushProgress(l.backend, h, force)
}
func (l *listener) progressDue(h engine.Playhead, force bool) bool {
	if h.ID == "" || h.Completed {
		return false
	}
	if h.ID != l.last.ID {
		return true
	}
	return h.Frame != l.last.Frame && (force || time.Since(l.saved) >= 5*time.Second)
}
func (l *listener) flushProgress(backend recording.Backend, h engine.Playhead, force bool) error {
	for len(l.pending) > 0 {
		// The recorder protocol returns plain error text. Only the exact
		// missing-recording response is permanent. Keep all other failures
		// queued, including a temporarily unavailable or closing manager.
		if err := saveProgress(backend, l.pending[0], 0, true); err != nil && err.Error() != "recording not found" {
			return err
		}
		l.pending = l.pending[1:]
	}
	if !l.progressDue(h, force) {
		return nil
	}
	if err := saveProgress(backend, h.ID, h.Frame, false); err != nil {
		return err
	}
	l.last, l.saved = h, time.Now()
	return nil
}

func (l *listener) stop() error {
	l.preview.set(nil)
	l.deck.Pause(true)
	err := l.checkpoint(true)
	l.deck.Close()
	l.items = nil
	l.clip = false
	l.last = engine.Playhead{}
	return err
}

func sortParts(group []recording.Recording) {
	started := func(r recording.Recording) time.Time {
		raw := r.StartedAt
		if raw == "" {
			raw = r.PlannedStart
		}
		t, _ := time.Parse(time.RFC3339Nano, raw)
		return t
	}
	slices.SortFunc(group, func(a, b recording.Recording) int {
		if n := started(a).Compare(started(b)); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
}

func selectedParts(rows []recording.Recording, id string, restart bool) ([]recording.Recording, int64, error) {
	var target recording.Recording
	var group []recording.Recording
	for _, r := range rows {
		if r.ID == id {
			target = r
			break
		}
		if r.ShowID == id && id != "" {
			group = append(group, r)
		}
	}
	if len(group) > 0 {
		date := func(raw string) time.Time { t, _ := time.Parse(time.RFC3339Nano, raw); return t }
		sortParts(group)
		latest := -1
		for i, r := range group {
			if target.ID == "" && r.Playable {
				target = r
			}
			if restart {
				continue
			}
			if r.LastPlayedAt != "" && (latest < 0 || date(r.LastPlayedAt).After(date(group[latest].LastPlayedAt))) {
				latest = i
			} else if r.Playable && r.ResumePosition > 0 && (latest < 0 || group[latest].LastPlayedAt == "") {
				latest = i
			}
		}
		if latest >= 0 {
			r := group[latest]
			if r.Playable && !r.PlaybackCompleted {
				target = r
			} else {
				restart = true
				for _, next := range group[latest+1:] {
					if next.Playable {
						target = next
						break
					}
				}
			}
		}
	}
	if !target.Playable {
		return nil, 0, errors.New("recording or show is unavailable")
	}
	start := frames(target.ResumePosition)
	if restart || target.PlaybackCompleted || start >= frames(target.DurationSeconds) {
		start = 0
	}
	return append([]recording.Recording{target}, recording.PlayablePartsAfter(rows, target.ID)...), start, nil
}

// replaceBackend waits for in-flight read-ahead lookups. Later parts
// resolve against the new owner, even if the queue predates the handoff.
func (l *listener) replaceBackend(next recording.Backend) {
	l.pathMu.Lock()
	defer l.pathMu.Unlock()
	l.backend = next
}

func (l *listener) path(id string, clip bool) (string, error) {
	l.pathMu.RLock()
	defer l.pathMu.RUnlock()
	if clip {
		reply, err := l.backend.Request(recording.Request{Action: "clipPath", ID: id})
		return reply.Clip.Path, err
	}
	reply, err := l.backend.Request(recording.Request{Action: "recordingPath", ID: id})
	return reply.Path, err
}

func (l *listener) load(items []recording.Recording, start int64, speed float64, paused, clip bool) error {
	parts := make([]engine.Part, len(items))
	for i, r := range items {
		parts[i] = engine.Part{ID: r.ID, Frames: frames(r.DurationSeconds), Path: func() (string, error) { return l.path(r.ID, clip) }}
	}
	// A rejected initial checkpoint must not replace a running queue or
	// leave a read-ahead worker behind when the output hasn't started.
	check := func(h engine.Playhead) error {
		if clip {
			return nil
		}
		if err := saveProgress(l.backend, h.ID, h.Frame, false); err != nil {
			return err
		}
		l.last, l.saved = h, time.Now()
		return nil
	}
	if err := l.deck.PlayChecked(parts, start, speed, paused, check); err != nil {
		return err
	}
	l.items, l.clip = items, clip
	if clip {
		l.last = engine.Playhead{}
	}
	return nil
}

// Freeze at a rendered frame while replacing the queue. Failed commands
// leave the previous session playing at its original position.
func (l *listener) change(fn func(engine.Playhead) error) error {
	l.preview.set(nil)
	before := l.deck.Head()
	l.deck.Pause(true)
	h := l.deck.Head()
	h.Paused = before.Paused
	if err := l.checkpoint(true); err != nil {
		l.deck.Pause(before.Paused)
		return err
	}
	if err := fn(h); err != nil {
		l.deck.Pause(before.Paused)
		return err
	}
	return nil
}

func (l *listener) play(id string, restart, clip bool) error {
	return l.change(func(_ engine.Playhead) error {
		if clip {
			reply, err := l.backend.Request(recording.Request{Action: "clipPath", ID: id})
			if err != nil {
				return err
			}
			c := reply.Clip
			return l.load([]recording.Recording{{ID: c.ID, Label: c.Title, DurationSeconds: c.DurationSeconds}}, 0, 1, false, true)
		}
		s, err := l.snapshot()
		if err != nil {
			return err
		}
		parts, start, err := selectedParts(s.Recordings, id, restart)
		if err != nil {
			return err
		}
		return l.load(parts, start, 1, false, false)
	})
}

func (l *listener) adjust(name, value string) error {
	return l.change(func(h engine.Playhead) error {
		i := slices.IndexFunc(l.items, func(r recording.Recording) bool { return r.ID == h.ID })
		if i < 0 {
			return errors.New("no saved playback")
		}
		pos, speed := h.Frame, h.Speed
		if name == "speed" {
			v, err := strconv.ParseFloat(value, 64)
			if err != nil || !(v >= .75 && v <= 2) {
				return errors.New("speed must be 0.75 to 2")
			}
			if h.Completed {
				return errors.New("restart playback before changing speed")
			}
			speed = v
		} else {
			n, err := parseSeconds(value)
			if err != nil {
				return err
			}
			switch name {
			case "seek":
				pos = n
			case "back":
				pos -= n
			case "forward":
				pos += n
			}
			pos = max(0, min(pos, h.Length-1))
		}
		return l.load(l.items[i:], pos, speed, h.Paused, l.clip)
	})
}

func (l *listener) command(a []string) (bool, error) {
	if len(a) == 0 {
		return false, nil
	}
	name := a[0]
	h := l.deck.Head()
	switch name {
	case "play", "restart", "play-clip":
		if len(a) != 2 {
			return true, errors.New("specify a recording, show or clip ID")
		}
		return true, l.play(a[1], name == "restart", name == "play-clip")
	case "clips", "source", "shows", "parts", "locate-clip", "remove-clip":
		return true, l.browse(a)
	case "bookmark", "bookmarks", "jump", "unmark":
		return true, l.marks(a, h)
	case "stop-preview":
		l.preview.set(nil)
		return true, nil
	}
	if h.ID == "" {
		return false, nil
	}
	switch name {
	case "pause", "resume":
		l.preview.set(nil)
		if name == "resume" && h.Completed {
			return true, l.play(h.ID, true, l.clip)
		}
		l.deck.Pause(name == "pause")
		return true, l.checkpoint(true)
	case "status":
		return true, json.NewEncoder(l.output()).Encode(map[string]any{"id": h.ID, "position": seconds(h.Frame), "duration": seconds(h.Length), "speed": h.Speed, "paused": h.Paused, "completed": h.Completed, "clip": l.clip})
	case "back", "forward", "seek", "speed":
		if len(a) != 2 {
			return true, errors.New("specify one number")
		}
		return true, l.adjust(name, a[1])
	case "live", "stop-playback":
		return name == "stop-playback", l.stop()
	case "delete-recording":
		if len(a) > 1 && a[1] == h.ID {
			return true, errors.New("stop playback before deleting this part")
		}
	case "clip", "extract", "preview-clip":
		return true, l.extract(a, h)
	}
	return false, nil
}
