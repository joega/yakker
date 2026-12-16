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
