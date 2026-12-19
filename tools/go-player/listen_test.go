package main

import (
	"errors"
	"path/filepath"
	"slices"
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
	rows          []recording.Recording
	writes        []recording.Request
	path          string
	progressError func(recording.Request) error
}

func (b *testLibrary) Request(q recording.Request) (recording.Reply, error) {
	switch q.Action {
	case "snapshot":
		return recording.Reply{Snapshot: &recording.Snapshot{Recordings: b.rows}}, nil
	case "recordingPath":
		return recording.Reply{Path: b.path}, nil
	case "playbackProgress":
		b.writes = append(b.writes, q)
		if b.progressError != nil {
			return recording.Reply{}, b.progressError(q)
		}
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

func multipartLibrary(t *testing.T) *testLibrary {
	t.Helper()
	path := filepath.Join(t.TempDir(), "part.opus")
	if err := engine.SaveClip(path, make([]int16, 4*sampleRate), sampleRate); err != nil {
		t.Fatal(err)
	}
	return &testLibrary{path: path, rows: []recording.Recording{
		{ID: "a", ShowID: "show", Playable: true, DurationSeconds: 2},
		{ID: "b", ShowID: "show", Playable: true, DurationSeconds: 2},
	}}
}

func TestFailedInitialCheckpoint(t *testing.T) {
	b := multipartLibrary(t)
	failure := errors.New("write failed")
	b.progressError = func(q recording.Request) error {
		if q.ID == "b" {
			return failure
		}
		return nil
	}
	l := listener{backend: b}
	defer l.stop()
	if err := l.play("b", false, false); !errors.Is(err, failure) || l.deck.Head().ID != "" || len(l.items) != 0 || l.deck.Render(nil, 100) {
		t.Fatal(err, l.deck.Head(), l.items)
	}
	if err := l.play("a", false, false); err != nil {
		t.Fatal(err)
	}
	before := l.deck.Head()
	if err := l.play("b", false, false); !errors.Is(err, failure) || l.deck.Head() != before || l.items[0].ID != "a" {
		t.Fatal(err, l.deck.Head(), l.items)
	}
	renderUntilPart(t, &l, "a")
}

func renderUntilPart(t *testing.T, l *listener, id string) {
	t.Helper()
	out := make([]byte, 480*4)
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		l.deck.Render(out, 100)
		if h := l.deck.Head(); h.ID == id && h.Frame > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("did not hear", id, l.deck.Head())
}

func TestDeletedCompletion(t *testing.T) {
	b := multipartLibrary(t)
	l := listener{backend: b}
	defer l.stop()
	if err := l.play("a", false, false); err != nil {
		t.Fatal(err)
	}
	renderUntilPart(t, &l, "b")
	b.rows = b.rows[1:]
	b.progressError = func(q recording.Request) error {
		if q.ID == "a" {
			return errors.New("recording not found")
		}
		return nil
	}
	if err := l.checkpoint(true); err != nil || len(l.pending) != 0 {
		t.Fatal(err, l.pending)
	}
	if len(b.writes) != 3 || !b.writes[1].Completed || b.writes[1].ID != "a" || b.writes[2].ID != "b" || b.writes[2].Position <= 0 {
		t.Fatal(b.writes)
	}
	if handled, err := l.command([]string{"live"}); err != nil || handled || l.deck.Render(nil, 100) {
		t.Fatal(handled, err, l.deck.Head())
	}
}

func TestCompletionRetry(t *testing.T) {
	failure := errors.New("temporarily unavailable")
	b := &testLibrary{progressError: func(q recording.Request) error {
		if q.ID == "deleted" {
			return errors.New("recording not found")
		}
		return failure
	}}
	l := listener{backend: b, pending: []string{"deleted", "a", "b"}}
	if err := l.checkpoint(true); !errors.Is(err, failure) || !slices.Equal(l.pending, []string{"a", "b"}) {
		t.Fatal(err, l.pending)
	}
	b.progressError = nil
	if err := l.stop(); err != nil || len(b.writes) != 4 || b.writes[2].ID != "a" || b.writes[3].ID != "b" {
		t.Fatal(err, b.writes)
	}
}

type pathObserver struct {
	*testLibrary
	secondPart chan struct{}
}

func (b pathObserver) Request(q recording.Request) (recording.Reply, error) {
	if q.Action == "recordingPath" && q.ID == "b" {
		b.secondPart <- struct{}{}
	}
	return b.testLibrary.Request(q)
}

func TestReadAheadFollowsOwner(t *testing.T) {
	b := multipartLibrary(t)
	first := pathObserver{b, make(chan struct{}, 2)}
	second := pathObserver{b, make(chan struct{}, 2)}
	l := listener{backend: first}
	defer l.stop()
	for _, next := range []pathObserver{second, first} {
		if err := l.play("a", false, false); err != nil {
			t.Fatal(err)
		}
		// The two-second first part exceeds the deck's read-ahead buffer.
		// Switch owners before rendering frees space to prepare part B.
		l.replaceBackend(next)
		renderUntilPart(t, &l, "b")
		select {
		case <-next.secondPart:
		default:
			t.Fatal("second lookup missed new owner")
		}
	}
}
