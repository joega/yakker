package radio

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

// The legacy helper sends the full state to the bar even on a position tick.
func BenchmarkPlaybackStatus(b *testing.B) {
	for _, n := range []int{0, 100, 1000, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s := Status{Recordings: &recording.Snapshot{}}
			for i := 0; i < n; i++ {
				id := fmt.Sprintf("rec-%06d", i)
				s.Recordings.Recordings = append(s.Recordings.Recordings, recording.Recording{ID: id, ShowID: id, Label: "Daily news", StationID: "radio", StationName: "Radio", Status: "complete", DurationSeconds: 600, Playable: true, Filename: id + ".opus"})
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			b.ReportAllocs()
			for b.Loop() {
				buf.Reset()
				if err := enc.Encode(s); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(buf.Len()), "bytes/message")
		})
	}
}
