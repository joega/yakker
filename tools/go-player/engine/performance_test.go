package engine

import "testing"

// Rendering needs the same lock as waveform aggregation.
func BenchmarkFullWaveform(b *testing.B) {
	p := Player{capacity: Seconds * Rate, end: Seconds * Rate, peaks: make([]uint16, Seconds*50+preroll+2)}
	var bins [150]uint16
	b.ReportAllocs()
	for b.Loop() {
		p.Waveform(bins[:])
	}
}

func BenchmarkRenderLive(b *testing.B) {
	p := Player{end: block, volume: 75}
	var out [block * 4]byte
	b.ReportAllocs()
	for b.Loop() {
		p.cursor = 0
		p.Render(out[:])
	}
}

// BenchmarkHistoryPlayback compares a warm live PCM tail with the same
// workload 18 seconds behind, where every packet must be decoded again.
// Memory history isolates codec and fan-out work from file system delays.
func BenchmarkHistoryPlayback(b *testing.B) {
	for _, tc := range []struct {
		name  string
		delay int64
	}{{"Live", 0}, {"Rewound", 18 * Rate}} {
		b.Run(tc.name, func(b *testing.B) {
			p, err := New(60)
			if err != nil {
				b.Fatal(err)
			}
			defer p.Close()
			p.EnableWaveform()
			var samples stereo
			for i := range block {
				samples[2*i], samples[2*i+1] = tone(i), -tone(i)
			}
			for range tc.delay / block {
				if err := p.Append(samples[:]); err != nil {
					b.Fatal(err)
				}
			}
			var dst [block * 4]byte
			b.ReportAllocs()
			for b.Loop() {
				if err := p.Append(samples[:]); err != nil {
					b.Fatal(err)
				}
				p.Render(dst[:])
			}
			end, pos, played := p.Stats()
			if end-pos != tc.delay || played != int64(b.N)*block {
				b.Fatalf("delay=%d played=%d", end-pos, played)
			}
		})
	}
}
