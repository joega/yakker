//go:build gio

package main

import (
	"github.com/joega/yakker/tools/go-player/engine"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestCutRoundTrip(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	audio, err := engine.New(5)
	if err != nil {
		t.Fatal(err)
	}
	defer audio.Close()
	p.p = audio
	pcm := make([]int16, 4*sampleRate*2)
	for i := range pcm {
		pcm[i] = int16(12000 * math.Sin(440*math.Pi*float64(i)/sampleRate))
	}
	if err = audio.Append(pcm); err != nil {
		t.Fatal(err)
	}
	audio.SeekFrames(3 * sampleRate)
	if err = p.prepareCut(); err != nil {
		t.Fatal(err)
	}
	c := p.cut
	p.moveCut(4 * sampleRate)
	if c.out-c.in != sampleRate/2 {
		t.Fatal("minimum cut")
	}
	p.moveCut(sampleRate)
	c.end = true
	p.moveCut(3 * sampleRate)
	p.previewCut("Loop")
	if !p.l.preview.render(make([]byte, 4096), 100) {
		t.Fatal("missing loop audio")
	}
	p.previewCut("Start")
	p.l.preview.render(make([]byte, 10*sampleRate), 100)
	if p.l.preview.render(make([]byte, 64), 100) {
		t.Fatal("one-shot kept looping")
	}
	path := filepath.Join(t.TempDir(), "first.opus")
	c.path.SetText(path)
	if err = p.saveCut(); err != nil {
		t.Fatal(err)
	}
	if _, pos, _ := audio.Stats(); pos != 3*sampleRate {
		t.Fatal("clip moved playhead")
	}
	if len(p.snapshot.Clips) != 1 || p.snapshot.Clips[0].DurationSeconds != 2 {
		t.Fatal(p.snapshot.Clips)
	}
	id := p.snapshot.Clips[0].ID
	if err = p.l.play(id, true, true); err != nil {
		t.Fatal(err)
	}
	p.l.deck.Pause(true)
	if err = p.l.adjust("speed", "1.75"); err != nil {
		t.Fatal(err)
	}
	if err = p.seek(.75); err != nil {
		t.Fatal(err)
	}
	if h := p.l.deck.Head(); h.Speed != 1.75 || h.Frame != sampleRate*3/2 {
		t.Fatal(h)
	}
	if err = p.prepareCut(); err != nil {
		t.Fatal(err)
	}
	p.cut.path.SetText(path)
	if err = p.saveCut(); err == nil {
		t.Fatal("overwrote existing clip")
	}
	p.cut.path.SetText(filepath.Join(filepath.Dir(path), "second.opus"))
	if err = p.saveCut(); err != nil {
		t.Fatal(err)
	}
	if err = p.l.stop(); err != nil {
		t.Fatal(err)
	}
	if err = p.libraryAction("remove-clip", id); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal("unlisting deleted audio")
	}
}

func TestCancelledCutDoesNotReopen(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	player, err := engine.New(3)
	if err != nil {
		t.Fatal(err)
	}
	defer player.Close()
	p.p = player
	p.events = make(chan func(), 2)
	if err = player.Append(make([]int16, 2*sampleRate)); err != nil {
		t.Fatal(err)
	}
	if err = p.prepareCut(); err != nil {
		t.Fatal(err)
	}
	p.closeCut()
	p.handoff.Wait()
	(<-p.events)()
	if p.cut != nil {
		t.Fatal("stale cut opened")
	}
}
