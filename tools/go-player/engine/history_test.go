package engine

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func newTestPlayer(t *testing.T, seconds int) *Player {
	t.Helper()
	p, err := New(seconds)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}
func tone(i int) int16 { return int16(12000 * math.Sin(2*math.Pi*437*float64(i)/Rate)) }
func feed(t *testing.T, p *Player, seconds int) {
	t.Helper()
	var pcm stereo
	for i := 0; i < seconds*Rate; i += block {
		for j := 0; j < block; j++ {
			pcm[j*2] = tone(i + j)
			pcm[j*2+1] = -pcm[j*2]
		}
		if err := p.Append(pcm[:]); err != nil {
			t.Fatal(err)
		}
	}
}
func TestWrapAndClip(t *testing.T) {
	p := newTestPlayer(t, 5)
	p.Pause(true)
	feed(t, p, 7)
	out := make([]byte, 4*Rate)
	p.Render(out)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("audible when paused")
	}
	if end, cur, played := p.Stats(); end != 7*Rate || cur != 2*Rate || played != 0 {
		t.Fatal(end, cur, played)
	}
	if p.SeekFrames(-1) != 0 {
		t.Fatal("sought into expired history")
	}
	if _, err := p.Clip(1); err == nil {
		t.Fatal("clipped expired history")
	}
	p.Pause(false)
	p.Render(out)
	check := func(v int16, i int) {
		t.Helper()
		if math.Abs(float64(v)-float64(tone(i))) > 1800 {
			t.Fatalf("sample %d got %d want near %d", i, v, tone(i))
		}
	}
	for i := 0; i < Rate; i += 173 {
		check(int16(binary.LittleEndian.Uint16(out[i*4:])), i)
	}
	// Cover the physical packet wrap, an unaligned seek and the PCM boundary.
	p.SeekFrames(3*Rate + 43)
	pcm, err := p.Clip(4*Rate + 43)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(pcm)/2; i += 157 {
		check(pcm[2*i], i)
	}
	if n := p.SeekFrames(-10 * Rate); n != -(4*Rate + 43) {
		t.Fatal(n)
	}
	p.Render(out)
	for i := 0; i < Rate; i += 173 {
		check(int16(binary.LittleEndian.Uint16(out[i*4:])), i)
	}
	p.Live()
	if end, cur, _ := p.Stats(); end-cur != Rate/8 {
		t.Fatal(end, cur)
	}
}
func TestGainAndMute(t *testing.T) {
	p := newTestPlayer(t, 1)
	pcm := make([]int16, 2*block)
	for i := range pcm {
		pcm[i] = 1234
	}
	for _, part := range [][]int16{pcm[:8], pcm[8:]} {
		if err := p.Append(part); err != nil {
			t.Fatal(err)
		}
	}
	p.Volume(50)
	out := make([]byte, 4)
	p.Render(out)
	if binary.LittleEndian.Uint16(out) != 617 {
		t.Fatal(out)
	}
	p.Mute(true)
	p.Render(out)
	if binary.LittleEndian.Uint32(out) != 0 {
		t.Fatal(out)
	}
	clip, err := p.Clip(2)
	if err != nil || clip[0] != 1234 || clip[3] != 1234 {
		t.Fatal(clip, err)
	}
}

func TestConcurrentPlaybackAndExport(t *testing.T) {
	p := newTestPlayer(t, 6)
	feed(t, p, 5)
	p.SeekFrames(2 * Rate)
	done := make(chan error, 1)
	go func() {
		var audio stereo
		for range 100 {
			if err := p.Append(audio[:]); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	out := make([]byte, 4*block)
	for i := range 100 {
		p.Render(out)
		if i%10 == 0 {
			if _, err := p.Clip(Rate); err != nil {
				t.Error(err)
			}
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, cur, played := p.Stats(); cur != 4*Rate || played != 2*Rate {
		t.Fatal(cur, played)
	}
}

func TestHistoryGrowsOnDemand(t *testing.T) {
	p := newTestPlayer(t, Seconds)
	pages := func() int {
		n := 0
		for _, page := range p.packets.pages {
			if page != nil {
				n++
			}
		}
		return n
	}
	if pages() != 0 {
		t.Fatal("preallocated history")
	}
	feed(t, p, 9)
	if pages() != 2 {
		t.Fatal(pages())
	}
	pcm, err := p.ClipRange(4*Rate, 7*Rate)
	if err != nil || Peak(pcm[:Rate]) < 5000 || Peak(pcm[5*Rate:]) < 5000 {
		t.Fatal("page boundary", err)
	}
}

func TestLiveOnlyDefersEncoding(t *testing.T) {
	p := newTestPlayer(t, 8)
	p.SetLiveOnly(true)
	out := make([]byte, Rate*4)
	for range 12 {
		feed(t, p, 1)
		p.Render(out)
	}
	for _, page := range p.packets.pages {
		if page != nil {
			t.Fatal("retained played history")
		}
	}
	p.Pause(true)
	p.SetLiveOnly(false)
	feed(t, p, 5)
	p.Pause(false)
	p.Render(out)
	if end, pos, _ := p.Stats(); end != 17*Rate || pos != 13*Rate {
		t.Fatal(end, pos)
	}
	if v := int16(binary.LittleEndian.Uint16(out[20*4:])); math.Abs(float64(v-tone(20))) > 1800 {
		t.Fatal("lost pause boundary", v)
	}
	p.Live()
	p.SetLiveOnly(true)
	feed(t, p, 1)
	for _, page := range p.packets.pages {
		if page != nil {
			t.Fatal("temporary rewind retained")
		}
	}
	feed(t, p, 4)
	if _, pos, _ := p.Stats(); pos != 17*Rate-Rate/8 {
		t.Fatal("dropped unheard burst", pos)
	}
	p.Render(out)
	if _, pos, _ := p.Stats(); pos != 18*Rate-Rate/8 {
		t.Fatal("failed to play backlog")
	}
}
