package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

func TestResumeSelection(t *testing.T) {
	rows := []recording.Recording{
		{ID: "third", ShowID: "show", Playable: true, StartedAt: "2026-01-01T02:00:00Z", ResumePosition: 5, DurationSeconds: 20},
		{ID: "first", ShowID: "show", Playable: true, StartedAt: "2026-01-01T00:00:00Z", LastPlayedAt: "2026-01-02T00:00:00Z", ResumePosition: 1.25, DurationSeconds: 20},
		{ID: "missing", ShowID: "show", StartedAt: "2026-01-01T01:00:00Z"},
		{ID: "other", ShowID: "other-show", Playable: true, StartedAt: "2026-01-01T01:10:00Z"},
	}
	parts, pos, err := selectedParts(rows, "show", false)
	if err != nil || len(parts) != 2 || parts[0].ID != "first" || parts[1].ID != "third" || pos != frames(1.25) {
		t.Fatal(parts, pos, err)
	}
	rows[1].PlaybackCompleted = true
	parts, pos, err = selectedParts(rows, "show", false)
	if err != nil || len(parts) != 1 || parts[0].ID != "third" || pos != 0 {
		t.Fatal(parts, pos, err)
	}
	parts, pos, err = selectedParts(rows, "show", true)
	if err != nil || parts[0].ID != "first" || pos != 0 {
		t.Fatal(parts, pos, err)
	}
	if _, _, err = selectedParts(rows, "missing", false); err == nil {
		t.Fatal("opened missing part")
	}
}

type testLibrary struct {
	rows   []recording.Recording
	writes []recording.Request
	path   string
}

func (b *testLibrary) Request(q recording.Request) (recording.Reply, error) {
	switch q.Action {
	case "snapshot":
		return recording.Reply{Snapshot: &recording.Snapshot{Recordings: b.rows}}, nil
	case "recordingPath":
		return recording.Reply{Path: b.path}, nil
	case "playbackProgress":
		b.writes = append(b.writes, q)
		return recording.Reply{}, nil
	}
	return recording.Reply{}, errors.New("unexpected action")
}
func TestProgressUsesHeardPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.opus")
	if err := engine.SaveClip(path, make([]int16, 4*sampleRate), sampleRate); err != nil {
		t.Fatal(err)
	}
	b := &testLibrary{path: path, rows: []recording.Recording{{ID: "r", Playable: true, DurationSeconds: 2, ResumePosition: .25}}}
	l := listener{backend: b}
	if err := l.play("r", false, false); err != nil {
		t.Fatal(err)
	}
	defer l.stop()
	if err := l.adjust("speed", "2"); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(2 * time.Second)
	for l.deck.Head().Frame == frames(.25) && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
		l.deck.Render(make([]byte, 4*480), 100)
	}
	l.deck.Pause(true)
	if err := l.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	last := b.writes[len(b.writes)-1]
	if last.Completed || last.Position != .27 {
		t.Fatal(last)
	}
	if err := l.adjust("seek", "1.75"); err != nil {
		t.Fatal(err)
	}
	if h := l.deck.Head(); !h.Paused || h.Frame != frames(1.75) || h.Speed != 2 {
		t.Fatal(h)
	}
	if err := l.adjust("speed", "NaN"); err == nil {
		t.Fatal("accepted NaN")
	}
	if err := l.stop(); err != nil {
		t.Fatal(err)
	}
	if last = b.writes[len(b.writes)-1]; last.Position != 1.75 || last.Completed {
		t.Fatal(last)
	}
}

func TestClipBounds(t *testing.T) {
	h := engine.Playhead{Frame: frames(122), Length: frames(150)}
	for _, tc := range []struct {
		args []string
		ok   bool
	}{
		{[]string{"clip", "120", "long.opus"}, true},
		{[]string{"extract", "149.5", "150", "tail.opus"}, true},
		{[]string{"extract", "-1", "1", "x.opus"}, false},
		{[]string{"extract", "0", "120.1", "x.opus"}, false},
		{[]string{"extract", "0", "NaN", "x.opus"}, false},
		{[]string{"preview-clip", "149", "151"}, false},
		{[]string{"clip", "0.49", "x.opus"}, false},
	} {
		if _, _, _, err := selection(tc.args, h); (err == nil) != tc.ok {
			t.Fatal(tc, err)
		}
	}
}

func TestAsyncCompletionOrdering(t *testing.T) {
	b := &testLibrary{}
	l := listener{backend: b, asyncProgress: true, pending: []string{"first", "second"}}
	if err := l.checkpoint(false); err != nil || l.writing == nil {
		t.Fatal(err)
	}
	if err := l.stop(); err != nil {
		t.Fatal(err)
	}
	if len(b.writes) != 2 || b.writes[0].ID != "first" || b.writes[1].ID != "second" || !b.writes[1].Completed {
		t.Fatal(b.writes)
	}
}
