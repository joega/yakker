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
			p := &panel{session: s, th: material.NewTheme(), buttons: make(map[string]*widget.Clickable), icons: make(map[*byte]*widget.Icon)}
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
