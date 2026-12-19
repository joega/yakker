//go:build gio && linux && !yakker_portable

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

// Exercise the real authenticated socket and stop from a second connection
// while audio is still flowing on the first.
func TestRetroBackgroundRecorder(t *testing.T) {
	p := rewindFixture(t, 8)
	runtime, err := os.MkdirTemp("", "yk9-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(runtime)
	manager := p.r.manager
	client := recording.ServiceClient{RuntimeBase: runtime, DataDir: filepath.Dir(p.snapshot.Settings.Folder)}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- manager.Serve(ctx, runtime) }()
	defer func() {
		cancel()
		if e := <-stopped; e != nil {
			t.Error(e)
		}
		p.r.manager = manager
	}()
	p.r.manager = nil
	p.r.backend = client
	p.l.backend = client
	deadline := time.Now().Add(4 * time.Second)
	for p.refresh() != nil {
		if time.Now().After(deadline) {
			t.Fatal("background recorder unavailable")
		}
		time.Sleep(15 * time.Millisecond)
	}
	checkRetro(t, p)
}
