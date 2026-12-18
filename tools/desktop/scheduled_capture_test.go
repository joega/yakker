//go:build gio && !yakker_portable && (darwin || linux)

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

// Exercise the desktop editor, scheduler, encoder and saved queue on a real
// clock. One occurrence loses its stream, the other loses its owner.
func TestDesktopScheduledRecovery(t *testing.T) {
	if os.Getenv("YAKKER_MP3") == "" {
		t.Skip("requires local MP3 fixture")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	audio, err := os.ReadFile(os.Getenv("YAKKER_MP3"))
	must(err)
	if len(audio) < 16000 {
		t.Fatal("expected at least one second of 128 kb/s MP3")
	}
	var weekly, once atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var drop bool
		switch r.URL.Path {
		case "/weekly.mp3":
			drop = weekly.Add(1) == 1
		case "/once.mp3":
			once.Add(1)
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		for {
			for i := 0; i < len(audio); i += 1600 {
				chunk := audio[i:min(i+1600, len(audio))]
				if _, err := w.Write(chunk); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
					return
				case <-time.After(time.Duration(len(chunk)) * time.Second / 16000):
				}
			}
			if drop {
				return
			}
		}
	}))
	defer server.Close()

	base := filepath.Join(t.TempDir(), "Émissions 音声")
	list := []station{{"once", "One time", server.URL + "/once.mp3"}, {"weekly", "Weekly", server.URL + "/weekly.mp3"}}
	var p *panel
	defer func() {
		if p != nil {
			p.close()
		}
	}()
	reopen := func() {
		t.Helper()
		if p != nil {
			must(p.r.close())
			p = nil
		}
		r, _, err := desktopRecorder(t.Context(), base, list, list[0])
		must(err)
		p = &panel{session: &session{ctx: t.Context(), r: r, dataDir: filepath.Join(base, "yakker-go"), null: true, volume: 70}}
		p.l.backend = r.backend
		must(p.refresh())
	}
	reopen()
	// Choose a precise imminent pre-roll even when crossing UTC midnight.
	at := time.Now().UTC().Truncate(time.Second).Add(4 * time.Second)
	start := at.Truncate(time.Minute).Add(time.Minute)
	for _, st := range list {
		p.editRule(recording.Schedule{})
		f := p.rule
		f.station = st
		f.label.SetText(st.Name + " café")
		f.enabled = true
		f.weekly = st.ID == "weekly"
		f.days[start.Weekday()] = true
		f.date.SetText(start.Format(time.DateOnly))
		f.zone.SetText("UTC")
		f.start.SetText(start.Format("15:04"))
		f.end.SetText(start.Add(time.Minute).Format("15:04"))
		f.early.SetText(strconv.Itoa(int(start.Sub(at) / time.Second)))
		f.late.SetText("0")
		must(p.reviewRule())
		must(p.reviewRule())
	}
	reopen()
	if len(p.snapshot.Schedules) != 2 {
		t.Fatal("lost schedules on restart")
	}
	for _, s := range p.snapshot.Schedules {
		capture, err := time.Parse(time.RFC3339, s.NextCaptureStart)
		must(err)
		if s.Kind == "weekly" && (len(s.Weekdays) != 1 || s.Weekdays[0] != int(start.Weekday())) {
			t.Fatal("wrong weekday", s)
		}
		if !capture.Equal(at) || !s.Enabled || s.Kind != s.StationID || s.Label != s.StationName+" café" {
			t.Fatal("unexpected schedule", s)
		}
	}
	deadline := time.Now().Add(25 * time.Second)
	wait := func(check func() bool) {
		t.Helper()
		for time.Now().Before(deadline) {
			must(p.refresh())
			if check() {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("schedule timed out: weekly=%d once=%d recordings=%+v", weekly.Load(), once.Load(), p.snapshot.Recordings)
	}
	stopRemainder := func(stationID string) {
		t.Helper()
		var id string
		wait(func() bool {
			for _, r := range p.snapshot.Recordings {
				if r.StationID == stationID && r.ParentID != "" && r.Status == "recording" && r.Bytes > 3000 {
					id = r.ID
					return true
				}
			}
			return false
		})
		must(p.r.manager.StopRecording(p.snapshot.Revision, id))
		wait(func() bool {
			for _, r := range p.snapshot.Recordings {
				if r.ID == id {
					return r.Playable
				}
			}
			return false
		})
	}
	stopRemainder("weekly")
	if p.snapshot.ActiveCount != 1 || once.Load() != 1 {
		t.Fatal("one-time capture did not survive weekly stream interruption")
	}
	reopen()
	stopRemainder("once")
	reopen()
	rows := p.snapshot.Recordings
	if len(rows) != 4 || p.snapshot.ActiveCount != 0 {
		t.Fatalf("expected four finalized parts: %+v", rows)
	}
	roots := map[string]string{}
	for _, r := range rows {
		if !r.Playable || r.DurationSeconds <= 0 {
			t.Fatal("unplayable part", r)
		}
		if r.ParentID != "" {
			continue
		}
		roots[r.StationID] = r.ShowID
		next := recording.PlayablePartsAfter(rows, r.ID)
		if len(next) != 1 || next[0].ParentID != r.ID || next[0].ScheduleID != r.ScheduleID || next[0].CaptureEnd != r.CaptureEnd {
			t.Fatal("unlinked recovery", r, next)
		}
		if r.StationID == "weekly" {
			must(p.play(r.ID))
			wait(func() bool { h := p.head(); return h.ID == next[0].ID && h.Frame > 0 })
		}
	}
	if roots["weekly"] == "" || roots["once"] == "" || roots["weekly"] == roots["once"] {
		t.Fatal("missing or merged occurrences", roots)
	}
	if weekly.Load() != 2 || once.Load() != 2 || p.snapshot.ActiveCount != 0 {
		t.Fatal("duplicate capture after user stop", weekly.Load(), once.Load())
	}
}
