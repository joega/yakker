package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestFrozenSavedCut(t *testing.T) {
	const length = Rate*6 + 187
	for _, stereo := range []bool{false, true} {
		path := savedTone(t, length, stereo)
		f, err := OpenSaved(path, length)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		const start = 3*Rate + 77
		a, err := f.Freeze(t.Context(), start, length)
		if err != nil {
			t.Fatal(err)
		}
		want := make([]int16, (length-start)*2)
		if err = f.SeekFrames(start); err != nil {
			t.Fatal(err)
		}
		if _, err = f.ReadPCM(want); err != nil {
			t.Fatal(err)
		}
		f.Close()
		if err = os.Remove(path); err != nil {
			t.Fatal(err)
		}
		pcm, err := a.Samples(t.Context(), 731, a.Frames()-19)
		if err != nil || !slices.Equal(pcm, want[1462:len(want)-38]) {
			t.Fatal("saved cut shifted", err)
		}
	}
}
func TestFrozenLiveWrapAndCancel(t *testing.T) {
	p := newTestPlayer(t, 6)
	feed(t, p, 7)
	a, err := p.Freeze(2*Rate+17, 7*Rate)
	if err != nil {
		t.Fatal(err)
	}
	want, err := a.Samples(t.Context(), 0, a.Frames())
	if err != nil {
		t.Fatal(err)
	}
	feed(t, p, 8)
	got, err := a.Samples(t.Context(), 51, a.Frames()-113)
	if err != nil || !slices.Equal(got, want[102:len(want)-226]) {
		t.Fatal("live cut shifted", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dir := t.TempDir()
	if err = a.Export(ctx, filepath.Join(dir, "cancel.opus"), 0, a.Frames()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
func BenchmarkFreeze120Seconds(b *testing.B) {
	p := Player{capacity: 120 * Rate, end: 120 * Rate, packets: newHistory(120*50 + preroll + 2)}
	for i := range p.packets.pages {
		p.packets.pages[i] = new([pageSize]packet)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := p.Freeze(0, p.end); err != nil {
			b.Fatal(err)
		}
	}
}
