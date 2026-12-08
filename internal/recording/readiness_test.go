package recording

import (
	"os"
	"testing"
	"time"
)

func TestSchedulerReadinessChecksLocalPrerequisites(t *testing.T) {
	m, now, _ := engineFixture(t)
	check := func(want string) {
		t.Helper()
		if got := m.Snapshot().SchedulerReadiness; got != want {
			t.Fatalf("scheduler readiness is %q, want %q", got, want)
		}
	}
	check("idle")
	saveRule(t, m, rule("weekly"))
	check("ready")
	folder := m.Snapshot().Settings.Folder
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatal("readiness created the recording directory")
	}
	if err := os.WriteFile(folder, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(6 * time.Second)
	check("folder")
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	m.freeBytes = func(string) (int64, error) { return 0, nil }
	*now = now.Add(6 * time.Second)
	check("space")
	m.freeBytes = func(string) (int64, error) { return 1 << 40, nil }
	*now = now.Add(6 * time.Second)
	check("ready")
	if err := m.ReserveUpdate(); err != nil {
		t.Fatal(err)
	}
	check("updating")
	m.ReleaseUpdate()
	check("ready")

	m.dependencyError = "FFmpeg missing"
	*now = now.Add(6 * time.Second)
	check("tools")
	m.dependencyError = ""
	m.readOnly = true
	*now = now.Add(6 * time.Second)
	check("index")
}
