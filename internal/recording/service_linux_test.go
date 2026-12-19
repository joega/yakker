package recording

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

type wireBackend struct {
	testBackend
	received chan *BufferedCapture
}

func (backend *wireBackend) Start(ctx context.Context, opts CaptureOptions) (CaptureJob, error) {
	backend.received <- opts.Buffered
	return backend.testBackend.Start(ctx, opts)
}

func TestLinuxRecorderTransport(t *testing.T) {
	if !BackgroundSupported() {
		t.Fatal("login recorder missing")
	}
	// Keep the socket path below the platform limit.
	base, err := os.MkdirTemp("", "yr-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	data := filepath.Join(base, "data")
	t.Setenv("XDG_RUNTIME_DIR", "")
	if c := NewServiceClient(data); c.RuntimeBase != data || c.DataDir != data {
		t.Fatal(c)
	}
	b := StandaloneBackground(data)
	if err := b.EnableCurrent(t.Context(), nil); err == nil {
		t.Fatal("enabled without a runtime directory")
	}
	if b.unitName() == BackgroundUnit || (Background{DataDir: data}).unitName() != BackgroundUnit ||
		b.unitName() == StandaloneBackground(base).unitName() {
		t.Fatal("standalone and Omarchy services must be independent")
	}

	t.Setenv("XDG_RUNTIME_DIR", base)
	client := NewServiceClient(data)
	if client.RuntimeBase != "" || client.DataDir != data {
		t.Fatal(client)
	}
	if err := os.Chmod(base, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := recorderSocket("", data, true); err == nil {
		t.Fatal("accepted non-private runtime directory")
	}
	if err := os.Chmod(base, 0700); err != nil {
		t.Fatal(err)
	}
	path, err := recorderSocket("", data, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := recorderSocket("", data, false); err == nil {
		t.Fatal("accepted non-private socket directory")
	}
	if err := os.Chmod(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}

	backend := &wireBackend{received: make(chan *BufferedCapture, 1)}
	m, err := Open(Config{DataDir: data, DefaultFolder: filepath.Join(base, "music"), Backend: backend})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- m.Serve(ctx, "") }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("server did not stop")
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Error("socket not removed", err)
		}
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		reply, err := client.Request(Request{Action: "snapshot"})
		if err == nil {
			if reply.Snapshot == nil || reply.Snapshot.Revision != m.Snapshot().Revision {
				t.Fatal("incorrect service reply")
			}
			break
		}
		if !errors.Is(err, ErrServiceUnavailable) || time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}

	// A client that has not sent a header must not monopolize the service.
	idle, err := client.connect()
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	station := rule("radio")
	req := Request{Schedule: &station, Revision: m.Snapshot().Revision, Minutes: 1}
	pcm := []int16{-32768, 32767, -441, 42, 9, 10}
	source := &wireInput{frames: pcm, err: io.EOF, stopped: make(chan struct{}), closed: make(chan struct{})}
	input := &BufferedCapture{Source: source, Frames: 0, Bookmarks: []Bookmark{{Name: "intro", Position: 0}}}
	if err := client.StartBuffered(req, input); err == nil || errors.Is(err, ErrServiceUnavailable) {
		t.Fatalf("invalid start: %v", err)
	}
	select {
	case <-source.closed:
		t.Fatal("rejected input was consumed")
	default:
	}
	input.Frames = 3
	if err := client.StartBuffered(req, input); err != nil {
		t.Fatal(err)
	}
	received := <-backend.received
	defer received.Source.Close()
	if received.Frames != 3 || len(received.Bookmarks) != 1 || received.Bookmarks[0].Name != "intro" {
		t.Fatalf("metadata: %+v", received)
	}
	reply, err := client.Request(Request{Action: "snapshot"})
	if err != nil || reply.Snapshot == nil || reply.Snapshot.ActiveCount != 1 {
		t.Fatal("service unavailable mid-stream", err)
	}
	received.Source.Stop()
	var dst [6]int16
	if n, err := received.Source.ReadPCM(dst[:]); err != nil || n != 3 || !slices.Equal(dst[:], pcm) {
		t.Fatal("PCM mismatch", n, err, dst)
	}
	if _, err := received.Source.ReadPCM(dst[:]); err != io.EOF {
		t.Fatal("missing clean stop", err)
	}
	select {
	case <-source.closed:
	case <-time.After(time.Second):
		t.Fatal("client source leaked")
	}
}
