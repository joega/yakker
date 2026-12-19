//go:build gio

package main

import (
	"encoding/json"
	"image"
	"testing"
	"time"

	gioinput "gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/joega/yakker/internal/recording"
)

// BenchmarkLiveLayout measures Gio layout and input routing for a warm
// window. A local snapshot excludes decoding, IPC, GL and compositor time.
// Keep the caption case separate to isolate the controls below the waveform.
func BenchmarkLiveLayout(b *testing.B) {
	for _, tc := range []struct {
		name              string
		size              image.Point
		expanded, caption bool
	}{
		{"Compact", image.Pt(510, 268), false, false},
		{"Expanded", image.Pt(988, 726), true, false},
		{"ExpandedCaption", image.Pt(643, 110), true, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			var stations []station
			if err := json.Unmarshal(catalog, &stations); err != nil {
				b.Fatal(err)
			}
			s := &session{
				r:      &recorder{stations: stations, current: stations[0]},
				remote: struct{ remotePlayer }{}, desktopPolling: true,
				snapshot: &recording.Snapshot{}, volume: 75, bufferMinutes: 30,
				state: transportState{Active: true, Peaks: make([]uint16, 256)},
			}
			for i := range s.state.Peaks {
				s.state.Peaks[i] = uint16(i * 131 % 16000)
			}
			p := &panel{
				session: s, expanded: tc.expanded, ids: identities(),
				th: material.NewTheme(), buttons: make(map[string]*widget.Clickable),
				icons: make(map[iconKey]*widget.Icon),
			}
			p.palette = night
			p.releases.loaded = true
			p.list.Axis, p.stations.Axis = layout.Vertical, layout.Vertical
			p.search.SingleLine, p.filter.SingleLine = true, true
			p.fonts.init(p.th)
			var router gioinput.Router
			var ops op.Ops
			g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(tc.size), Now: time.Unix(1700000000, 0)}
			var seconds int64
			frame := func() {
				ops.Reset()
				g.Now = g.Now.Add(time.Second)
				// Advance the buffer label and keep expanded playback behind
				// live as in the desktop benchmark's midpoint seek.
				seconds = seconds%120 + 1
				s.state.End = (60 + seconds) * sampleRate
				s.state.Cursor = s.state.End
				if tc.expanded {
					s.state.Cursor -= 18 * sampleRate
				}
				s.state.Played = s.state.Cursor
				if tc.caption {
					p.waveCaption(g, s.read(), s.head(), 83, s.state.End, s.state.End-s.state.Cursor)
				} else {
					p.frame(g)
				}
				router.Frame(&ops)
			}
			frame()
			if p.buttons["live"] == nil {
				b.Fatal("live controls missing")
			}
			b.ReportAllocs()
			for b.Loop() {
				frame()
			}
		})
	}
}
