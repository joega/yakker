package recording

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Every entry points at a real file. A missing filename bypasses managedInfo
// and underestimates the cost of refreshing a populated library.
func BenchmarkLibrarySnapshot(b *testing.B) {
	for _, n := range []int{0, 100, 1000, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			dir := b.TempDir()
			m := Manager{config: Config{Now: time.Now}}
			for i := 0; i < n; i++ {
				id := fmt.Sprintf("rec-%06d", i)
				file := id + ".opus"
				if err := os.WriteFile(filepath.Join(dir, file), []byte("x"), 0600); err != nil {
					b.Fatal(err)
				}
				m.state.Recordings = append(m.state.Recordings, entry{Recording: Recording{ID: id, Folder: dir, Filename: file, Label: "Daily news", StationID: "radio", Status: "complete", DurationSeconds: 600, StartedAt: timestamp(time.Unix(1700000000+int64(i)*3600, 0))}})
			}
			b.ReportAllocs()
			for b.Loop() {
				s := m.Snapshot()
				if len(s.Recordings) != n || s.UsedBytes != int64(n) {
					b.Fatal("incomplete snapshot")
				}
			}
		})
	}
}

func TestNoticeBaseline(t *testing.T) {
	var m Manager
	m.state.Recordings = []entry{{Recording: Recording{ID: "a", StationID: "radio", StationName: "City Radio", ParentID: "previous", Status: "recording", Folder: "private"}}}
	last := m.NoticeSnapshot(nil)
	if len(last.Recordings) != 1 || last.Recordings[0].StationID != "radio" || m.NoticeSnapshot(&last).Recordings != nil {
		t.Fatal("unchanged baseline")
	}
	if allocations := testing.AllocsPerRun(100, func() { m.NoticeSnapshot(&last) }); allocations != 0 {
		t.Fatalf("unchanged notices allocated %v times", allocations)
	}
	m.state.Revision++
	m.state.Recordings[0].Status = "complete"
	m.state.Recordings[0].DurationSeconds = 61.25
	last = m.NoticeSnapshot(&last)
	if len(last.Recordings) != 1 {
		t.Fatal("missing completion")
	}
	if r := last.Recordings[0]; r.StationName != "City Radio" || r.ParentID != "previous" || r.DurationSeconds != 61.25 || r.Folder != "" {
		t.Fatalf("wrong notification fields: %+v", r)
	}
	m.state.Revision++
	m.state.Recordings = nil
	if m.NoticeSnapshot(&last).Recordings == nil {
		t.Fatal("removing final recording must clear baseline")
	}
}

func TestSnapshotOrderInvalidation(t *testing.T) {
	m := Manager{config: Config{Now: time.Now}}
	m.state.Recordings = []entry{{Recording: Recording{ID: "a"}}, {Recording: Recording{ID: "b"}}}
	first := m.Snapshot()
	if first.Recordings[0].ID != "a" {
		t.Fatal("unstable order")
	}
	m.state.Recordings[1].StartedAt = "2026-01-01T00:00:00Z"
	m.state.Recordings[1].ParentID = "a"
	next := m.Snapshot()
	if next.Recordings[0].ID != "b" || next.Recordings[0].ShowID != next.Recordings[1].ShowID {
		t.Fatal("stale order or part group")
	}
	m.state.Recordings[0].ResumePosition = 12
	if m.Snapshot().Recordings[1].ResumePosition != 12 {
		t.Fatal("progress was cached")
	}
}
