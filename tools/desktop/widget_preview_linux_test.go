//go:build gio && !yakker_portable

package main

import (
	"context"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

type delayedPreview struct {
	remotePlayer
	audio   *engine.Player
	started chan int64
	release chan struct{}
	played  []int
}

func (d *delayedPreview) Freeze(a, b int64, _ uint64) (*engine.FrozenAudio, error) {
	d.started <- b - a
	<-d.release
	return d.audio.Freeze(a, b)
}

func (d *delayedPreview) Preview(pcm []int16, loop bool) error {
	if len(pcm) != 0 {
		d.played = append(d.played, len(pcm))
	}
	return nil
}

func TestWidgetPreviewCoalesces(t *testing.T) {
	audio, err := engine.New(5)
	if err != nil {
		t.Fatal(err)
	}
	defer audio.Close()
	if err := audio.Append(make([]int16, 8*sampleRate)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	d := &delayedPreview{audio: audio, started: make(chan int64, 128), release: make(chan struct{}, 1)}
	p := &panel{events: make(chan func(), 128), session: &session{ctx: ctx, remote: d, r: &recorder{}, snapshot: &recording.Snapshot{}, state: transportState{Active: true, End: 4 * sampleRate}}}
	defer func() { cancel(); close(d.release); p.handoff.Wait() }()
	request := func(action string) {
		p.widgetCut(action, map[string]any{"source": float64(p.widgetSource()), "start": 0.0, "end": 1.0, "position": 2.0}, nil)
	}
	started := func(seconds int64) {
		t.Helper()
		select {
		case got := <-d.started:
			if got != seconds*sampleRate {
				t.Fatalf("preview length %d", got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("preview did not start")
		}
	}
	finish := func() {
		t.Helper()
		d.release <- struct{}{}
		select {
		case fn := <-p.events:
			fn()
		case <-time.After(2 * time.Second):
			t.Fatal("preview did not finish")
		}
	}
	request("previewClip")
	started(1)
	for range 40 {
		request("previewClip")
		request("previewClipEdge")
	}
	finish()
	started(4)
	finish()
	if len(d.played) != 1 || d.played[0] != 8*sampleRate || len(d.started) != 0 {
		t.Fatal("unexpected previews", d.played, len(d.started))
	}
	request("previewClip")
	started(1)
	request("previewClipEdge")
	request("stopClipPreview")
	finish()
	if len(d.played) != 1 || p.widgetLib.previewCancel != nil || p.widgetLib.previewNext != nil || p.widgetLib.previewError != "" {
		t.Fatal("stopped preview restarted")
	}
	request("previewClip")
	started(1)
	request("previewClipEdge")
	cancel()
	d.release <- struct{}{}
	p.handoff.Wait()
	for len(p.events) > 0 {
		(<-p.events)()
	}
	if len(d.started) != 0 || len(d.played) != 1 {
		t.Fatal("preview survived shutdown")
	}
}
