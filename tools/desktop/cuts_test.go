//go:build gio

package main

import (
	"github.com/joega/yakker/internal/recording"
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

func TestClipListActions(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	path := filepath.Join(t.TempDir(), "test.opus")
	if err := os.WriteFile(path, []byte("my clip"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.l.backend.Request(recording.Request{Action: "addClip", Clip: &recording.Clip{Title: "Original", Path: path, DurationSeconds: 5}}); err != nil {
		t.Fatal(err)
	}
	if err := p.refresh(); err != nil {
		t.Fatal(err)
	}
	c := p.snapshot.Clips[0]
	if c.Path != "" {
		t.Fatal("unexpected public clip path")
	}
	if resolved, err := p.l.path(c.ID, true); err != nil || resolved != path {
		t.Fatal("Show must resolve a real export path", resolved, err)
	}
	row := p.clipRow(c)
	if nativeFiles && (len(row.actions) != 4 || row.actions[0].label != "Play" || row.actions[1].label != "Edit" || row.actions[2].label != "Show" || row.actions[3].label != "Remove") {
		t.Fatal("unexpected clip list actions")
	}
	row.actions[1].run()
	if p.locate != c.ID || p.clipTitle.Text() != c.Title {
		t.Fatal("editor not initialized")
	}
	p.clipTitle.SetText(" ")
	if p.saveClipEdit() == nil || p.locate == "" {
		t.Fatal("invalid title dismissed editor")
	}
	p.clipTitle.SetText("New name")
	if err := p.saveClipEdit(); err != nil || p.locate != "" || p.snapshot.Clips[0].Title != "New name" {
		t.Fatal("rename failed", err)
	}
	moved := filepath.Join(filepath.Dir(path), "moved.opus")
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	if err := p.refresh(); err != nil {
		t.Fatal(err)
	}
	missing := p.clipRow(p.snapshot.Clips[0])
	if len(missing.actions) != 2 || missing.actions[0].label != "Edit" || missing.actions[1].label != "Remove" {
		t.Fatal("unexpected missing clip actions")
	}
	missing.actions[0].run()
	p.clipPath.SetText(moved)
	if err := p.saveClipEdit(); err != nil || !p.snapshot.Clips[0].Playable {
		t.Fatal("relink failed", err)
	}
	row = p.clipRow(p.snapshot.Clips[0])
	remove := row.actions[len(row.actions)-1]
	remove.run()
	confirm := p.clipRow(c)
	if len(p.snapshot.Clips) != 1 || len(confirm.actions) != 2 || confirm.actions[1].label != "Cancel" {
		t.Fatal("expected confirmation")
	}
	confirm.actions[1].run()
	if p.confirm != "" || len(p.snapshot.Clips) != 1 {
		t.Fatal("cancel lost clip")
	}
	remove.run()
	p.clipRow(c).actions[0].run()
	if len(p.snapshot.Clips) != 0 {
		t.Fatal("removal failed", p.status)
	}
	if _, err := os.Stat(moved); err != nil {
		t.Fatal("export removed", err)
	}
}
