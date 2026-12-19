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

func TestBufferedStorageLimits(t *testing.T) {
	for _, limit := range []string{"cap", "reserve"} {
		for _, phase := range []string{"before", "during", "draining"} {
			t.Run(limit+"/"+phase, func(t *testing.T) {
				dir := t.TempDir()
				m, err := Open(Config{Backend: &testBackend{}, DataDir: filepath.Join(dir, "data"), DefaultFolder: filepath.Join(dir, "media"), PollInterval: time.Hour})
				if err != nil {
					t.Fatal(err)
				}
				defer m.Close()
				pressure := func() {
					var headroom int64
					if phase == "before" {
						headroom = 1024
					}
					if limit == "cap" {
						settings := m.Snapshot().Settings
						settings.StorageCapBytes = max(1, headroom)
						if err := m.SetSettings(m.Snapshot().Revision, settings); err != nil {
							t.Fatal(err)
						}
					} else {
						reserve := m.Snapshot().Settings.FreeSpaceReserveBytes
						m.freeBytes = func(string) (int64, error) { return reserve + headroom, nil }
					}
				}
				if phase == "before" {
					pressure()
				}
				source := &wireInput{closed: make(chan struct{})}
				st := rule("station")
				err = m.StartBuffered(Request{Schedule: &st, Minutes: 1, Revision: m.Snapshot().Revision}, &BufferedCapture{Frames: 30 * 60 * 48000, Source: source})
				if phase == "before" {
					if err == nil || len(m.Snapshot().Recordings) != 0 {
						t.Fatal("prefix accepted with 1 KiB remaining")
					}
					select {
					case <-source.closed:
						t.Fatal("rejected capture took ownership")
					default:
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if phase == "draining" {
					// The first stop has already sealed the input. New storage pressure must
					// still interrupt its drain, even though no new frames can arrive.
					m.mu.Lock()
					m.jobs[m.state.Recordings[0].ID].stopping = true
					m.mu.Unlock()
				}
				pressure()
				tick(m)
				select {
				case <-source.closed:
				case <-time.After(time.Second):
					t.Fatal("storage stop left backlog draining")
				}
			})
		}
	}
}

// Reopen copies of both on-disk indexes taken before the encoder finishes.
// The recovered file covers only the first three seconds of the prefix.
func TestRewindBookmarksSurviveOwnerCrash(t *testing.T) {
	cfg := Config{Backend: &testBackend{}, DataDir: filepath.Join(t.TempDir(), "data"), DefaultFolder: t.TempDir(), PollInterval: time.Hour}
	m, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	st := rule("test")
	input := &BufferedCapture{Frames: 5 * 48000, Source: &wireInput{}, Bookmarks: []Bookmark{{Name: "Outside", Position: 4}, {Name: "Inside", Position: 1}}}
	if err = m.StartBuffered(Request{Schedule: &st, Minutes: 2, Revision: m.Snapshot().Revision}, input); err != nil {
		t.Fatal(err)
	}
	if len(m.Snapshot().Recordings[0].Bookmarks) != 0 {
		t.Fatal("unconfirmed marks exposed before finalization")
	}
	// An unrelated library write must not erase the in-progress annotations.
	path := filepath.Join(cfg.DefaultFolder, "clip.opus")
	if err = os.WriteFile(path, []byte("audio"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = m.AddClip(Clip{Title: "Other", Path: path, DurationSeconds: 1}); err != nil {
		t.Fatal(err)
	}
	// Create the recovery directory through the recorder so it has a
	// private ACL even if the Windows runner's temp directory does not.
	cfg.DataDir = filepath.Join(t.TempDir(), "recovered")
	lock, err := lockFile(cfg.DataDir, "recordings.lock")
	if err != nil {
		t.Fatal(err)
	}
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"recordings.json", libraryFilename} {
		data, e := os.ReadFile(m.libraryPath(name))
		if e != nil {
			t.Fatal(e)
		}
		if e = replaceIndexFile(filepath.Join(cfg.DataDir, name), data); e != nil {
			t.Fatal(e)
		}
	}
	for range 2 {
		recovered, e := Open(cfg)
		if e != nil {
			t.Fatal(e)
		}
		snap := recovered.Snapshot()
		if e = recovered.Close(); e != nil {
			t.Fatal(e)
		}
		if len(snap.Clips) != 1 || len(snap.Recordings) != 1 || !snap.Recordings[0].Playable {
			t.Fatal(snap)
		}
		marks := snap.Recordings[0].Bookmarks
		if len(marks) != 1 || marks[0].Name != "Inside" || marks[0].Position != 1 {
			t.Fatalf("unexpected recovered bookmarks: %+v", marks)
		}
	}
}

func TestRewindBookmarkWriteFailureDoesNotStartCapture(t *testing.T) {
	m, err := Open(Config{Backend: &testBackend{}, DataDir: filepath.Join(t.TempDir(), "data"), DefaultFolder: t.TempDir(), PollInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	// A directory at the library path prevents atomic replacement even
	// when the tests are running as a privileged user.
	if err = os.Mkdir(m.libraryPath(libraryFilename), 0700); err != nil {
		t.Fatal(err)
	}
	st := rule("test")
	q := Request{Schedule: &st, Minutes: 1, Revision: m.Snapshot().Revision}
	input := &BufferedCapture{Frames: 48000, Source: &wireInput{}, Bookmarks: []Bookmark{{Name: "Start"}}}
	if err = m.StartBuffered(q, input); err == nil {
		t.Fatal("recording accepted without durable bookmarks")
	}
	if s := m.Snapshot(); s.Revision != q.Revision || s.ActiveCount != 0 || len(s.Recordings) != 0 {
		t.Fatal("failed start changed recorder state", s)
	}
	if err = m.StartNow(q.Revision, st, time.Minute); err != nil {
		t.Fatal("unrelated recording blocked", err)
	}
}
