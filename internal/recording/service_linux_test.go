package recording

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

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

	m, err := Open(Config{DataDir: data, DefaultFolder: filepath.Join(base, "music"), Backend: &testBackend{}})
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
}
