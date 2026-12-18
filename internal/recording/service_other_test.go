//go:build !linux

package recording

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestUnsupportedRecorderAdaptersFailClosed(t *testing.T) {
	if BackgroundSupported() {
		t.Fatal("unexpected service support")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "library")
	b := StandaloneBackground(dir)
	ctx := t.Context()
	_, requestErr := NewServiceClient(dir).Request(Request{Action: "snapshot"})
	_, digestErr := ControllerDigest()
	for _, err := range []error{requestErr, digestErr, b.EnableCurrent(ctx, nil), b.Enable(ctx, nil, ""), b.Start(ctx), b.Refresh(ctx, ""), b.Disable(ctx), b.Serve(ctx, Config{}), new(Manager).Serve(ctx, dir), ManageBackground(ctx, []string{"status"}, io.Discard)} {
		if !errors.Is(err, ErrServiceUnsupported) {
			t.Errorf("unexpected service error %v", err)
		}
	}
	if lease, err := inhibitSleep(ctx); lease != nil || err == nil {
		t.Fatal("unexpected sleep lease")
	}
	if c, err := StartCapture(ctx, CaptureOptions{Path: dir}); c != nil || err == nil {
		t.Fatal("unexpected external recorder")
	}
	if _, err := ProbeRecording(ctx, "", dir); err == nil {
		t.Fatal("unexpected external probe")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) > 0 {
		t.Fatalf("unsupported adapters modified storage: %v %v", entries, err)
	}
}
