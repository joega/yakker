//go:build gio

package main

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/joega/yakker/internal/recording"
)

// Measure CPU-side layout for the same viewport regardless of library size.
// No GL, player, filesystem or recorder round trip is involved.
func BenchmarkRecordingRows(b *testing.B) {
	for _, n := range []int{0, 100, 1000, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s := &session{snapshot: &recording.Snapshot{}}
			for i := 0; i < n; i++ {
				id := fmt.Sprintf("rec-%06d", i)
				s.snapshot.Recordings = append(s.snapshot.Recordings, recording.Recording{ID: id, ShowID: id, Label: "Daily news", StationName: "Radio", StationID: "radio", Status: "complete", DurationSeconds: 600, Playable: true, StartedAt: time.Unix(1700000000+int64(i)*3600, 0).UTC().Format(time.RFC3339)})
			}
			p := &panel{session: s, th: material.NewTheme(), buttons: make(map[string]*widget.Clickable), icons: make(map[iconKey]*widget.Icon)}
			p.list.Axis = layout.Vertical
			var ops op.Ops
			g := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(658, 671))}
			p.recordings(g, 409)
			b.ReportAllocs()
			for b.Loop() {
				ops.Reset()
				g.Now = time.Now()
				p.recordings(g, 409)
			}
		})
	}
}

func TestRecordingIndex(t *testing.T) {
	s := &recording.Snapshot{Recordings: []recording.Recording{{ID: "b", ShowID: "s", Label: "News"}, {ID: "a", ShowID: "s", Label: "News"}, {ID: "c", Label: "Sports"}}}
	var idx recordingIndex
	idx.filter(s, "", "", "")
	if len(idx.rows) != 2 || idx.groups[0].parts[0].ID != "a" || s.Recordings[0].ID != "b" {
		t.Fatal(idx)
	}
	idx.filter(s, "news", "s", "")
	if len(idx.rows) != 3 || idx.rows[0].part != -1 || idx.rows[2].part != 1 {
		t.Fatal(idx)
	}
	idx.filter(&recording.Snapshot{}, "news", "s", "")
	if len(idx.rows) != 0 {
		t.Fatal("stale rows")
	}
}

type blockedRecorder struct{ gate chan struct{} }

func (b blockedRecorder) Request(recording.Request) (recording.Reply, error) {
	<-b.gate
	return recording.Reply{Snapshot: &recording.Snapshot{Revision: 1}}, nil
}

func TestDelayedRefresh(t *testing.T) {
	b := blockedRecorder{make(chan struct{})}
	p := panel{session: &session{r: &recorder{}, snapshot: &recording.Snapshot{Revision: 2}}}
	p.l.backend = b
	pending := p.requestRefresh()
	p.lastRead = time.Now()
	close(b.gate)
	p.applyRefresh(<-pending)
	if p.snapshot.Revision != 2 {
		t.Fatal("stale refresh replaced a user change")
	}
	result := <-p.requestRefresh()
	p.r = &recorder{runtimeDir: "new"}
	p.applyRefresh(result)
	if p.snapshot.Revision != 2 {
		t.Fatal("previous owner replaced current state")
	}
	p.applyRefresh(<-p.requestRefresh())
	if p.snapshot.Revision != 1 {
		t.Fatal("current owner ignored")
	}
}

func TestReclaimDue(t *testing.T) {
	now := time.Now()
	p := panel{lastFrame: now, reclaimAfter: now.Add(time.Second)}
	if p.reclaimDue(now) {
		t.Fatal("trimmed during resize")
	}
	p.reclaimAfter = now.Add(2 * time.Second)
	if p.reclaimDue(now.Add(time.Second)) || !p.reclaimDue(now.Add(2*time.Second)) || p.reclaimDue(now.Add(3*time.Second)) {
		t.Fatal("resize did not coalesce")
	}
	if !p.reclaimDue(now.Add(5*time.Second)) || p.reclaimDue(now.Add(10*time.Second)) {
		t.Fatal("expected one hidden trim")
	}
}

func TestRecordingStatusFilter(t *testing.T) {
	s := &recording.Snapshot{Recordings: []recording.Recording{
		{ID: "a", ShowID: "show", Label: "News", Status: "partial"},
		{ID: "b", ShowID: "show", Label: "News", Status: "complete"},
		{ID: "c", Label: "Sports", Status: "missed"},
	}}
	var idx recordingIndex
	for _, tc := range []struct {
		query, status string
		count         int
	}{
		{"news", "complete", 3}, {"news", "partial", 3}, {"news", "missed", 0}, {"", "missed", 1}, {"", "missing", 0}, {"", "", 4},
	} {
		idx.filter(s, tc.query, "show", tc.status)
		if len(idx.rows) != tc.count {
			t.Fatal(tc, idx.rows)
		}
	}
}
