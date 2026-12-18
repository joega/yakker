package recording

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type testBackend struct{ probed string }

func (b *testBackend) Start(_ context.Context, o CaptureOptions) (CaptureJob, error) {
	if err := os.WriteFile(o.Path, []byte("audio"), 0600); err != nil {
		return nil, err
	}
	return &fakeCapture{done: make(chan CaptureResult, 1)}, nil
}
func (b *testBackend) Probe(_ context.Context, path string) (CaptureResult, error) {
	b.probed = path
	return CaptureResult{Bytes: 5, DurationSeconds: 3}, nil
}

func TestCaptureBackendStartsAndRecoversWithoutTools(t *testing.T) {
	base := t.TempDir()
	backend := &testBackend{}
	cfg := Config{Backend: backend, DataDir: filepath.Join(base, "data"), DefaultFolder: filepath.Join(base, "music"), FFmpeg: "/nonexistent", FFprobe: "/nonexistent", PollInterval: time.Hour}
	m, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err = m.StartNow(m.Snapshot().Revision, rule("test"), time.Minute); err != nil {
		t.Fatal(err)
	}
	snap := m.Snapshot()
	if !snap.Available || snap.ActiveCount != 1 {
		t.Fatal(snap)
	}
	// Simulate a restart using the durable in-progress index and partial file.
	index := filepath.Join(cfg.DataDir, "recordings.json")
	data, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(index, data, 0600); err != nil {
		t.Fatal(err)
	}
	r := snap.Recordings[0]
	path := filepath.Join(r.Folder, r.Filename)
	if err = os.Rename(filepath.Join(r.Folder, r.ID+".opus"), path); err != nil {
		t.Fatal(err)
	}
	restarted, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	recovered := restarted.Snapshot().Recordings[0]
	if backend.probed != path || recovered.DurationSeconds != 3 || recovered.Status != "partial" {
		t.Fatal(backend.probed, recovered)
	}
}
