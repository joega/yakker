package main

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

func managedService(ctx context.Context, dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("expected an absolute recording library")
	}
	backend := new(engine.Recorder)
	stop := watchEnvironment(ctx, func(err error) {
		if errors.Is(err, errNetworkChanged) {
			backend.NetworkChanged()
		}
	}, func() {})
	defer stop()
	cfg := recording.Config{DefaultFolder: filepath.Join(dir, "audio"), Backend: backend}
	observe := func(m *recording.Manager) func() {
		if watchNotices == nil {
			return func() {}
		}
		return watchNotices(ctx, m, dir)
	}
	return recording.StandaloneBackground(dir).ServeObserved(ctx, cfg, observe)
}

// An opted-in service owns the index even while restarting. Do not open
// a second local scheduler when its socket is temporarily unavailable.
func desktopRecorder(ctx context.Context, base string, list []station, current station) (*recorder, bool, error) {
	if !librarySupported() {
		return &recorder{stations: list, current: current, backend: playbackOnlyBackend{}}, false, nil
	}
	b := recording.StandaloneBackground(filepath.Join(base, "yakker-go"))
	enabled, err := b.Enabled()
	if err != nil {
		return nil, false, err
	}
	if enabled && !recording.BackgroundSupported() {
		return nil, false, recording.ErrServiceUnsupported
	}
	r, err := openRecorder(ctx, base, list, current, false, enabled)
	if err == nil && enabled {
		if _, probe := b.Client().Request(recording.Request{Action: "snapshot"}); errors.Is(probe, recording.ErrServiceUnavailable) {
			retry, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			// Leave the window available for recovery through Settings if startup fails.
			_ = b.Start(retry)
		}
	}
	return r, enabled, err
}

func (s *session) manageService(action string) error {
	b := recording.StandaloneBackground(s.dataDir)
	ctx, cancel := context.WithTimeout(s.ctx, 35*time.Second)
	defer cancel()
	switch action {
	case "enable":
		if s.r.manager == nil || s.managed {
			return errors.New("another recorder already owns this library")
		}
		return b.EnableCurrent(ctx, s.r.manager)
	case "disable":
		return b.Disable(ctx)
	case "retry":
		return b.Start(ctx)
	case "update":
		digest, err := recording.ControllerDigest()
		if err != nil {
			return err
		}
		return b.Refresh(ctx, digest)
	}
	return errors.New("unknown recorder action")
}
