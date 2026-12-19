//go:build gio && linux && !yakker_portable

package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type releaseFixture map[string]string

func (f releaseFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	data, ok := f[req.URL.String()]
	if !ok {
		return nil, fmt.Errorf("unexpected update URL %s", req.URL)
	}
	return &http.Response{Request: req, StatusCode: 200, ContentLength: int64(len(data)), Body: io.NopCloser(strings.NewReader(data))}, nil
}

// Exercise the same asynchronous completion and real recorder gate as the GUI.
// Only the network is substituted. Keep every write inside the test profile.
func TestAppImageConfirmedInstall(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.events = make(chan func(), 2)
	dir := t.TempDir()
	current := filepath.Join(dir, "Player.AppImage")
	const old = "previous build"
	const next = "accepted preview"
	const v = "9.0.0-beta.1"
	if err := os.WriteFile(current, []byte(old), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPIMAGE", current)
	p.releases.load(dir, "Yakker")
	p.releases.Available = v
	p.releases.Preview = true
	name := packageName(v, "linux", "amd64")
	digest := sha256.Sum256([]byte(next))
	transport := http.DefaultTransport
	defer func() { http.DefaultTransport = transport }()
	http.DefaultTransport = releaseFixture{
		updateRoot + "desktop-preview.json":          fmt.Sprintf(`{"schemaVersion":1,"version":%q,"linuxAMD64":{"size":%d,"sha256":"%x"}}`, v, len(next), digest),
		packageRoot + v + "/SHA256SUMS":              fmt.Sprintf("%x  %s\n", digest, name),
		packageRoot + v + "/" + name:                 next,
		packageRoot + desktopVersion + "/SHA256SUMS": fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(old)), packageName(desktopVersion, "linux", "amd64")),
	}
	p.downloadRelease(true)
	if !p.releases.busy {
		t.Fatal("download never started")
	}
	select {
	case complete := <-p.events:
		if b, err := os.ReadFile(current); err != nil || string(b) != old {
			t.Fatal("replaced before handoff")
		}
		complete()
	case <-time.After(5 * time.Second):
		t.Fatal("update timed out")
	}
	r := p.releases
	if !r.result.installed || r.busy || r.alert() || r.due(time.Now().Add(48*time.Hour)) {
		t.Fatal(r)
	}
	for path, want := range map[string]string{current: next, r.result.path: old} {
		if b, err := os.ReadFile(path); err != nil || string(b) != want {
			t.Fatalf("bad copy %q: %v", path, err)
		}
	}
	if err := os.Rename(r.result.path, current); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(current); err != nil || string(b) != old {
		t.Fatal("rollback failed", err)
	}
}
