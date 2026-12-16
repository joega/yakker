package engine

import "testing"

func TestWaveformWrap(t *testing.T) {
	p := newTestPlayer(t, 1)
	p.EnableWaveform()
	var bins [2]uint16
	p.Waveform(bins[:])
	if bins != [2]uint16{} {
		t.Fatal(bins)
	}
	var b stereo
	for i := range 100 {
		b[1] = int16(i)
		if i == 0 {
			b[1] = -32768
		}
		if err := p.Append(b[:]); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			p.Waveform(bins[:])
			if bins != [2]uint16{32768, 32768} {
				t.Fatal(bins)
			}
		}
	}
	p.Mute(true)
	p.SeekFrames(-Rate)
	p.Waveform(bins[:])
	if bins != [2]uint16{74, 99} {
		t.Fatal(bins)
	}
}

func TestIndependentClipRange(t *testing.T) {
	p := newTestPlayer(t, 5)
	feed(t, p, 8)
	p.SeekFrames(2 * Rate)
	_, pos, _ := p.Stats()
	if _, err := p.ClipRange(2*Rate, 4*Rate); err == nil {
		t.Fatal("accepted expired start")
	}
	if _, err := p.ClipRange(7*Rate, 9*Rate); err == nil {
		t.Fatal("accepted future end")
	}
	pcm, err := p.ClipRange(4*Rate, 7*Rate)
	if err != nil || len(pcm) != 6*Rate || Peak(pcm[:Rate]) < 5000 || Peak(pcm[5*Rate:]) < 5000 {
		t.Fatal(err, len(pcm))
	}
	if _, after, _ := p.Stats(); after != pos {
		t.Fatal("clip advanced playback")
	}
}
