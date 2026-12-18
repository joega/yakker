//go:build gio

package main

import (
	"testing"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// Keep unneeded commands nil so accidental local playback or unrelated
// controller requests fail this focused editor test.
type cutTransport struct {
	remotePlayer
	source  *engine.Player
	samples int
	loop    bool
}

func (r *cutTransport) Freeze(start, end int64) (*engine.FrozenAudio, error) {
	a, err := r.source.Freeze(start, end)
	if err != nil {
		return nil, err
	}
	data, err := a.MarshalLive()
	if err != nil {
		return nil, err
	}
	return engine.UnmarshalLive(data)
}

func (r *cutTransport) Preview(samples []int16, loop bool) error {
	r.samples, r.loop = len(samples), loop
	return nil
}

func TestRemoteCutPlayback(t *testing.T) {
	source, err := engine.New(5)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if err := source.Append(make([]int16, 4*sampleRate*2)); err != nil {
		t.Fatal(err)
	}
	r := &cutTransport{source: source}
	p := &panel{session: &session{ctx: t.Context(), r: &recorder{}, p: new(player), remote: r,
		snapshot: &recording.Snapshot{}, state: transportState{Active: true, End: 4 * sampleRate, Cursor: 4 * sampleRate}}}
	if err := p.prepareCut(); err != nil {
		t.Fatal(err)
	}
	if p.cut == nil || p.cut.length() != 4*sampleRate {
		t.Fatal("missing live snapshot")
	}
	p.previewCut("Loop")
	if !r.loop || r.samples != 4*sampleRate*2 {
		t.Fatal("loop did not reach owner")
	}
	p.moveCut(sampleRate)
	if r.loop || r.samples != 0 {
		t.Fatal("marker move did not stop preview")
	}
	p.previewCut("Start")
	if r.loop || r.samples != 3*sampleRate*2 {
		t.Fatal("one-shot preview did not reach owner")
	}
	p.closeCut()
	if r.samples != 0 || p.cut != nil {
		t.Fatal("preview outlived editor")
	}
}
