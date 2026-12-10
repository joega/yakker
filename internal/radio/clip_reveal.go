package radio

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os/exec"
	"path/filepath"
	"time"
)

type clipReveal struct {
	Serial int64  `json:"serial"`
	Error  string `json:"error,omitempty"`
}

func (r *controller) revealClip(ctx context.Context, data map[string]json.RawMessage) {
	result := clipReveal{Serial: r.state.Serial}
	if r.clipRevealDone != nil {
		result.Error = "The file manager is already opening a clip."
		r.state.ClipReveal = &result
		return
	}
	clip, err := r.libraryClip(data)
	if err != nil {
		result.Error = head(err.Error(), 240)
		r.refreshRecordings()
		r.state.ClipReveal = &result
		return
	}
	finished := make(chan clipReveal, 1)
	r.clipRevealDone = finished
	go func() {
		if err := revealClipFile(ctx, clip.Path); err != nil {
			result.Error = err.Error()
		}
		finished <- result
	}()
}

func revealClipFile(ctx context.Context, path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("The clip file is unavailable.")
	}
	const fileManager = "org.freedesktop.FileManager1"
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	busCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := exec.CommandContext(busCtx, "busctl", "--user", "call", fileManager,
		"/org/freedesktop/FileManager1", fileManager, "ShowItems", "ass", "1", uri, "").Run()
	cancel()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Some file managers support opening folders without selecting a file.
	// xdg-open may stay alive for that window, so check only for startup errors.
	openError := errors.New("Could not open the clip’s folder. Check that a file manager is available.")
	cmd := exec.Command("xdg-open", filepath.Dir(path))
	if err := cmd.Start(); err != nil {
		return openError
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	grace := time.NewTimer(350 * time.Millisecond)
	defer grace.Stop()
	select {
	case err := <-exited:
		if err != nil {
			return openError
		}
	case <-grace.C:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}
