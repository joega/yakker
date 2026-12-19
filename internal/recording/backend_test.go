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

// A crash can occur after StopRecording commits the user's intent but
// before the encoder has drained the rewind prefix or finalized its file.
func TestStopIntentSurvivesInterruptedDrain(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(map[bool]string{true: "missing", false: "retained"}[missing], func(t *testing.T) {
			dir := t.TempDir()
			cfg := Config{Backend: &testBackend{}, DataDir: filepath.Join(dir, "data"), DefaultFolder: filepath.Join(dir, "media"), PollInterval: time.Hour}
			m, err := Open(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer m.Close()
			st := rule("station")
			if err = m.StartBuffered(Request{Schedule: &st, Minutes: 1, Revision: m.Snapshot().Revision}, &BufferedCapture{Frames: 48000, Source: &wireInput{}}); err != nil {
				t.Fatal(err)
			}
			state := m.Snapshot()
			row := state.Recordings[0]
			if err = m.StopRecording(state.Revision, row.ID); err != nil {
				t.Fatal(err)
			}
			snapshot, err := loadState(m.path)
			if err != nil {
				t.Fatal(err)
			}
			if err = m.Close(); err != nil {
				t.Fatal(err)
			}
			if missing {
				if err = os.Remove(filepath.Join(row.Folder, row.ID+".opus")); err != nil {
					t.Fatal(err)
				}
			}
			if err = persistState(m.path, snapshot); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			tick(reopened)
			got := reopened.Snapshot()
			if got.ActiveCount != 0 || len(got.Recordings) != 1 || got.Recordings[0].Playable == missing {
				t.Fatalf("user stop lost during restart: %+v", got.Recordings)
			}
		})
	}
}
