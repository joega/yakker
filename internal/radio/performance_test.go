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

func TestIncrementalLibrary(t *testing.T) {
	var buf bytes.Buffer
	r := controller{output: json.NewEncoder(&buf)}
	r.state.Recordings = &recording.Snapshot{Revision: 42}
	publish := func(want bool) {
		t.Helper()
		buf.Reset()
		if err := r.publish(); err != nil {
			t.Fatal(err)
		}
		var got Status
		if err := json.Unmarshal(buf.Bytes(), &got); err != nil || (got.Recordings != nil) != want {
			t.Fatalf("wanted library=%v: %s", want, buf.String())
		}
	}
	publish(true)
	publish(true)
	configure := func() {
		if _, err := r.command(t.Context(), []byte(`{"action":"configure","incrementalLibrary":true}`)); err != nil {
			t.Fatal(err)
		}
	}
	configure()
	publish(true)
	publish(false)
	r.state.Recordings = &recording.Snapshot{Revision: 42, Error: "offline"}
	publish(true)
	publish(false)
	configure()
	publish(true)
}

func BenchmarkIncrementalStatus(b *testing.B) {
	var buf bytes.Buffer
	r := controller{output: json.NewEncoder(&buf), incrementalLibrary: true}
	r.state.Recordings = &recording.Snapshot{Recordings: make([]recording.Recording, 4096)}
	r.state.Wanted = true
	if err := r.publish(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		buf.Reset()
		if err := r.publish(); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(buf.Len()), "bytes/message")
}
