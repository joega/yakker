package tool

import (
	"bytes"
	"context"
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

const betaTestImage = `#!/bin/sh
set -eu
[ "$1" = --appimage-extract ]
d=squashfs-root/usr/share/omarchy/plugins/io.github.joega.yakker-gio
mkdir -p "$d"
echo '{"id":"io.github.joega.yakker-gio","version":"2.0.0-beta.2"}' > "$d/manifest.json"
echo 'widget' > "$d/BarWidget.qml"
printf '#!/bin/sh\necho "Yakker 2.0.0-beta.2"\n' > "$d/yakker-controller"
chmod 700 "$d/yakker-controller"
`

type betaHarness struct {
	u        *updater
	desktop  *fakeUpdateDesktop
	pin      betaPin
	image    []byte
	requests []string
}

func betaTest(t *testing.T) *betaHarness {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	must := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.WriteFile(filepath.Join(home, "omarchy"), []byte("#!/bin/sh\ntest \"$1 $2\" = 'plugin validate' && test -f \"$3/BarWidget.qml\"\n"), 0700))
	root := filepath.Join(home, ".config", "omarchy", "plugins", "io.github.joega.yakker")
	must(os.MkdirAll(root, 0700))
	must(os.WriteFile(filepath.Join(root, "manifest.json"), []byte(`{"id":"io.github.joega.yakker","version":"1.11.1"}`), 0600))
	u, err := newUpdater(root)
	must(err)
	h := &betaHarness{u: u, desktop: &fakeUpdateDesktop{}, image: []byte(betaTestImage)}
	h.pin = betaPin{1, "2.0.0-beta.2", UpdateArchive{fmt.Sprintf("%x", sha256.Sum256(h.image)), int64(len(h.image))}}
	u.desktop = h.desktop
	u.source.client = &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
		url := r.URL.String()
		h.requests = append(h.requests, url)
		var data []byte
		switch url {
		case betaURL, stableDesktopURL:
			data = jsonBytes(t, h.pin)
		case updateRepository + "/releases/download/v" + h.pin.Version + "/Yakker-" + h.pin.Version + "-linux-x86_64.AppImage":
			data = h.image
		default:
			t.Fatal("unexpected request", url)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data))}, nil
	})}
	return h
}
func (h *betaHarness) run(t *testing.T, wantOK bool, args ...string) betaStatus {
	t.Helper()
	var status betaStatus
	err := h.u.betaCommand(context.Background(), args, strings.NewReader(""), &status)
	if (err == nil) != wantOK {
		t.Fatalf("%v: err=%v status=%+v", args, err, status)
	}
	return status
}

func (h *betaHarness) enablePreview(t *testing.T) {
	t.Helper()
	h.run(t, true, "enable")
	h.run(t, true, "preview")
}

func TestBetaOptIn(t *testing.T) {
	h := betaTest(t)
	if h.run(t, true, "status").Enabled {
		t.Fatal("beta enabled by default")
	}
	h.run(t, false, "check")
	h.run(t, false, "install", h.pin.Version)
	h.enablePreview(t)
	h.run(t, false, "install", h.pin.Version)
	if len(h.requests) != 0 {
		t.Fatal("contacted channel before explicit check")
	}
	if s := h.run(t, true, "check"); !s.Enabled || s.Version != h.pin.Version {
		t.Fatal(s)
	}
	h.run(t, false, "install", "2.0.0-beta.8")
	h.desktop.holdError = true
	h.run(t, false, "install", h.pin.Version)
	if len(h.requests) != 2 {
		t.Fatal("downloaded during recording hold", h.requests)
	}
	h.desktop.holdError = false
	h.pin.Image.Size++
	h.run(t, false, "install", h.pin.Version)
	h.pin.Image.Size--
	h.image[0] = 'X'
	h.run(t, false, "install", h.pin.Version)
	if _, err := os.Stat(h.u.target + "-gio"); !os.IsNotExist(err) {
		t.Fatal("modified install after verification failure")
	}
	if s := h.run(t, true, "disable"); s.Enabled || s.Version != "" {
		t.Fatal(s)
	}
	h.run(t, false, "install", h.pin.Version)
	if _, err := os.Stat(filepath.Join(h.u.stateDir, "status.json")); !os.IsNotExist(err) {
		t.Fatal("stable state changed")
	}
}
func TestBetaInvalidPins(t *testing.T) {
	for _, v := range []string{
		"2.0.00", "2.0.01", "2.0.1-beta.5",
		"2.1.1-beta.1", "2.1.0-rc.0", "2.1.0-beta.01", "2.1.01", "2.1.10000000", "2.2.0", "3.0.0",
		"2.0.0-rc.0", "2.0.0-rc.01", "2.0.0-rc.10000000", "2.0.0-rc.1+build",
		"2.0.0-beta.0", "2.0.0-beta.1", "2.0.0-beta.02", "2.0.0-beta.2/../a", "v2.0.0-beta.3", "2.0.0-beta.2?url=x",
	} {
		h := betaTest(t)
		h.pin.Version = v
		h.enablePreview(t)
		h.run(t, false, "check")
	}
	h := betaTest(t)
	h.enablePreview(t)
	h.pin.Image.Size = 33 << 20
	h.run(t, false, "check")
	h.pin.Image.Size = 1
	h.pin.Image.SHA256 = "broken"
	h.run(t, false, "check")
}
func TestBetaActivateRollback(t *testing.T) {
	for _, previous := range []bool{false, true} {
		t.Run(fmt.Sprint(previous), func(t *testing.T) {
			h := betaTest(t)
			dest := h.u.target + "-gio"
			if previous {
				if err := os.Mkdir(dest, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dest, "manifest.json"), []byte(`{"id":"io.github.joega.yakker-gio","version":"0.2.0"}`), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before, _ := betaTree(dest)
			stable, _ := betaTree(h.u.target)
			h.enablePreview(t)
			h.run(t, true, "check")
			if s := h.run(t, true, "install", h.pin.Version); !s.CanRollback || s.Installed != h.pin.Version {
				t.Fatal(s)
			}
			h.run(t, false, "install", h.pin.Version)
			var state betaState
			if err := h.u.readState(betaFile, &state); err != nil {
				t.Fatal(err)
			}
			// Simulate an interrupted state write after the directory exchange.
			state.Pending, state.Active = state.Active, nil
			if err := h.u.writeState(betaFile, state); err != nil {
				t.Fatal(err)
			}
			if !h.run(t, true, "status").CanRollback {
				t.Fatal("lost rollback receipt")
			}
			edited := filepath.Join(dest, "local-change")
			if err := os.WriteFile(edited, []byte("keep me"), 0600); err != nil {
				t.Fatal(err)
			}
			h.run(t, false, "rollback")
			if err := os.Remove(edited); err != nil {
				t.Fatal(err)
			}
			h.run(t, true, "disable")
			if s := h.run(t, true, "rollback"); s.Enabled || s.CanRollback {
				t.Fatal(s)
			}
			h.run(t, false, "rollback")
			if previous {
				if got, err := betaTree(dest); err != nil || before != got {
					t.Fatal("previous plugin not restored", err)
				}
			} else if _, err := os.Lstat(dest); !os.IsNotExist(err) {
				t.Fatal("beta still present")
			}
			if after, _ := betaTree(h.u.target); after != stable {
				t.Fatal("changed stable widget")
			}
		})
	}
}
func TestBetaRejectSymlink(t *testing.T) {
	h := betaTest(t)
	if err := os.Symlink(h.u.target, h.u.target+"-gio"); err != nil {
		t.Fatal(err)
	}
	h.run(t, false, "enable")
}

func TestBetaBarOwnership(t *testing.T) {
	h := betaTest(t)
	h.enablePreview(t)
	if h.run(t, true, "check").InBar {
		t.Fatal("switched before installation")
	}
	if !h.run(t, true, "install", h.pin.Version).InBar || !h.run(t, true, "status").InBar {
		t.Fatal("new installation did not take over bar")
	}
	if !h.run(t, true, "disable").InBar {
		t.Fatal("channel preference changed installed widget")
	}
	h.desktop.holdError = true
	if !h.run(t, false, "rollback").InBar {
		t.Fatal("failed rollback lost widget")
	}
	h.desktop.holdError = false
	var state betaState
	if err := h.u.readState(betaFile, &state); err != nil {
		t.Fatal(err)
	}
	state.Active.InBar = false
	if err := h.u.writeState(betaFile, state); err != nil {
		t.Fatal(err)
	}
	if h.run(t, true, "status").InBar {
		t.Fatal("adopted old side-by-side install")
	}
	state.Active.InBar = true
	if err := h.u.writeState(betaFile, state); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(h.u.target+"-gio", "BarWidget.qml")
	if err := os.WriteFile(file, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if h.run(t, true, "status").InBar {
		t.Fatal("loaded changed widget")
	}
	if err := os.WriteFile(file, []byte("widget\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if h.run(t, true, "rollback").InBar || h.run(t, true, "status").InBar {
		t.Fatal("rollback did not restore stable")
	}
}

func TestBetaWelcome(t *testing.T) {
	h := betaTest(t)
	dir := os.Getenv("HOME")
	log := filepath.Join(dir, "messages")
	stub := filepath.Join(dir, "notify-send")
	write := func(script string) {
		t.Helper()
		if err := os.WriteFile(stub, []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("exit 1")
	h.run(t, false, "welcome")
	h.enablePreview(t)
	h.run(t, true, "check")
	if !h.run(t, true, "install", h.pin.Version).WelcomePending {
		t.Fatal("missing first welcome")
	}
	if !h.run(t, false, "welcome").WelcomePending {
		t.Fatal("lost retry after notification failure")
	}
	write(`echo "$@" >> "$HOME/messages"`)
	if h.run(t, true, "welcome").WelcomePending {
		t.Fatal("welcome still pending")
	}
	h.run(t, true, "welcome")
	h.run(t, true, "rollback")
	h.enablePreview(t)
	h.run(t, true, "check")
	if h.run(t, true, "install", h.pin.Version).WelcomePending {
		t.Fatal("repeated welcome on reinstall")
	}
	h.run(t, true, "welcome")
	data, err := os.ReadFile(log)
	if err != nil || strings.Count(string(data), "Welcome to Yakker Desktop") != 1 || !strings.Contains(string(data), "monitor icon") || !strings.Contains(string(data), "middle-click Yakker and choose Roll back Desktop") {
		t.Fatal(string(data), err)
	}
}

func TestBetaUpgradeReturnsToStable(t *testing.T) {
	h := betaTest(t)
	h.enablePreview(t)
	h.run(t, true, "check")
	h.run(t, true, "install", h.pin.Version)
	if err := h.u.writeState(welcomeFile, true); err != nil {
		t.Fatal(err)
	}
	var originalSlot string
	for _, next := range []string{"2.0.0-beta.4", "2.0.0-beta.10", "2.0.0-rc.1", "2.0.0-rc.10", "2.0.0", "2.0.1", "2.0.10",
		"2.0.9999999", "2.1.0-beta.1", "2.1.0-beta.10", "2.1.0-beta.9999999",
		"2.1.0-rc.1", "2.1.0-rc.9999999", "2.1.0", "2.1.1", "2.1.10", "2.1.9999999"} {
		previous := h.pin.Version
		h.image = bytes.ReplaceAll(h.image, []byte(previous), []byte(next))
		h.pin.Version = next
		h.pin.Image.Size = int64(len(h.image))
		h.pin.Image.SHA256 = fmt.Sprintf("%x", sha256.Sum256(h.image))
		if s := h.run(t, true, "check"); s.Version != next || s.Installed != previous || !s.InBar {
			t.Fatal(s)
		}
		h.pin.Version = previous
		h.run(t, false, "check")
		h.run(t, false, "install", next)
		h.pin.Version = next
		h.run(t, false, "install", previous)
		h.desktop.holdError = true
		if s := h.run(t, false, "install", next); !s.InBar || s.Installed != previous {
			t.Fatal(s)
		}
		h.desktop.holdError = false
		if s := h.run(t, true, "install", next); !s.InBar || !s.CanRollback || s.Installed != next || s.WelcomePending {
			t.Fatal(s)
		}
		var state betaState
		if err := h.u.readState(betaFile, &state); err != nil || state.Active == nil {
			t.Fatal("missing managed receipt", err)
		}
		if next == "2.0.0" {
			originalSlot = state.Active.Slot
		}
		if originalSlot != "" && state.Active.Slot != originalSlot {
			t.Fatalf("%s lost the original rollback slot", next)
		}
		if next == "2.1.0-beta.1" {
			// Simulate an interrupted write after the first cross-minor swap.
			state.Pending, state.Active = state.Active, nil
			if err := h.u.writeState(betaFile, state); err != nil {
				t.Fatal(err)
			}
			if s := h.run(t, true, "status"); !s.InBar || !s.CanRollback || s.Installed != next {
				t.Fatal("cross-minor receipt recovery failed", s)
			}
		}
	}
	if s := h.run(t, true, "rollback"); s.InBar || s.CanRollback || s.Installed != "" || s.Enabled {
		t.Fatal(s)
	}
}

func TestDailyBetaChecks(t *testing.T) {
	h := betaTest(t)
	now := time.Unix(1800000000, 0)
	h.u.now = func() time.Time { return now }
	home := os.Getenv("HOME")
	stub := filepath.Join(home, "notify-send")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho \"$@\" >> \"$HOME/notices\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	assertCounts := func(requests, notices int) {
		t.Helper()
		data, _ := os.ReadFile(filepath.Join(home, "notices"))
		if len(h.requests) != requests || strings.Count(string(data), "is available") != notices {
			t.Fatalf("requests=%v notices=%s", h.requests, data)
		}
		for _, url := range h.requests {
			if url != betaURL {
				t.Fatal("automatic download", url)
			}
		}
	}
	h.run(t, true, "automatic")
	assertCounts(0, 0)
	h.enablePreview(t)
	if s := h.run(t, true, "automatic"); s.NextCheck != now.Add(24*time.Hour).Unix() || s.Version != h.pin.Version || s.Installed != "" {
		t.Fatal(s)
	}
	now = now.Add(24*time.Hour - time.Second)
	h.run(t, true, "automatic")
	assertCounts(1, 1)
	now = now.Add(time.Second)
	h.run(t, true, "automatic")
	assertCounts(2, 1)
	h.pin.Version = "2.0.0-beta.3"
	h.run(t, true, "check")
	now = now.Add(24 * time.Hour)
	h.run(t, true, "automatic")
	assertCounts(4, 1)
	now = now.Add(24 * time.Hour)
	h.pin.Version = "invalid"
	if s := h.run(t, false, "automatic"); s.Version != "2.0.0-beta.3" || s.NextCheck != now.Add(time.Hour).Unix() {
		t.Fatal(s)
	}
	h.run(t, true, "automatic")
	assertCounts(5, 1)
	now = now.Add(time.Hour)
	h.pin.Version = "2.0.0-beta.4"
	h.run(t, true, "automatic")
	assertCounts(6, 2)
	h.run(t, false, "install", "2.0.0-beta.3")
	h.run(t, true, "disable")
	now = now.Add(48 * time.Hour)
	h.run(t, true, "automatic")
	assertCounts(6, 2)
}

func TestDailyBetaInstalledAndNotificationRetry(t *testing.T) {
	h := betaTest(t)
	now := time.Unix(1800000000, 0)
	h.u.now = func() time.Time { return now }
	h.enablePreview(t)
	h.run(t, true, "check")
	h.run(t, true, "install", h.pin.Version)
	home := os.Getenv("HOME")
	stub := filepath.Join(home, "notify-send")
	write := func(body string) {
		if err := os.WriteFile(stub, []byte("#!/bin/sh\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(`echo "$@" >> "$HOME/notices"`)
	now = now.Add(25 * time.Hour)
	h.run(t, true, "automatic")
	if _, err := os.Stat(filepath.Join(home, "notices")); !os.IsNotExist(err) {
		t.Fatal("announced installed version")
	}
	h.pin.Version = "2.0.0-beta.3"
	write("exit 1")
	now = now.Add(25 * time.Hour)
	if s := h.run(t, true, "automatic"); !s.InBar || s.Version != h.pin.Version || s.Installed != "2.0.0-beta.2" {
		t.Fatal(s)
	}
	write(`echo "$@" >> "$HOME/notices"`)
	now = now.Add(25 * time.Hour)
	h.run(t, true, "automatic")
	data, _ := os.ReadFile(filepath.Join(home, "notices"))
	if !strings.Contains(string(data), "Middle-click") || !strings.Contains(string(data), h.pin.Version) {
		t.Fatal(string(data))
	}
	h.run(t, true, "rollback")
	n := len(h.requests)
	now = now.Add(25 * time.Hour)
	h.run(t, true, "automatic")
	if len(h.requests) != n {
		t.Fatal("checked after rollback")
	}
}

func TestDesktopChannels(t *testing.T) {
	h := betaTest(t)
	h.run(t, false, "preview")
	// An older host already opted into checks, but never selected Preview.
	if err := h.u.writeState(betaFile, map[string]any{"Enabled": true, "Checked": h.pin}); err != nil {
		t.Fatal(err)
	}
	if s := h.run(t, true, "status"); s.Preview || s.Version != "" || !s.Enabled {
		t.Fatal(s)
	}
	h.run(t, false, "install", h.pin.Version)
	h.run(t, false, "check") // Stable must reject a prerelease pin.
	if len(h.requests) != 1 || h.requests[0] != stableDesktopURL {
		t.Fatal(h.requests)
	}
	h.pin.Version = "2.0.0"
	h.run(t, true, "check")
	if s := h.run(t, true, "preview"); !s.Preview || s.Version != "" || s.NextCheck != 0 {
		t.Fatal(s)
	}
	h.run(t, false, "install", "2.0.0")
	h.pin.Version = "2.0.0-beta.2"
	h.run(t, true, "check")
	if h.requests[len(h.requests)-1] != betaURL {
		t.Fatal(h.requests)
	}
	h.run(t, true, "install", h.pin.Version)
	if s := h.run(t, true, "stable"); s.Preview || s.Version != "" || !s.InBar || !s.CanRollback {
		t.Fatal(s)
	}
	h.run(t, false, "install", h.pin.Version)
	h.run(t, true, "disable")
	h.run(t, true, "enable")
	if s := h.run(t, true, "status"); s.Preview || !s.CanRollback {
		t.Fatal(s)
	}
}

func TestDesktopStableDoesNotDowngradePreview(t *testing.T) {
	h := betaTest(t)
	h.enablePreview(t)
	v := "2.1.0-beta.1"
	h.image = bytes.ReplaceAll(h.image, []byte(h.pin.Version), []byte(v))
	h.pin.Version = v
	h.pin.Image.Size = int64(len(h.image))
	h.pin.Image.SHA256 = fmt.Sprintf("%x", sha256.Sum256(h.image))
	h.run(t, true, "check")
	h.run(t, true, "install", v)
	h.run(t, true, "stable")
	h.pin.Version = "2.0.1"
	if s := h.run(t, true, "automatic"); s.Version != "" || s.NextCheck == 0 || s.Installed != v || !s.InBar || s.Preview || !strings.Contains(s.Message, "No downgrade") {
		t.Fatal(s)
	}
	h.run(t, false, "install", h.pin.Version)
	h.pin.Version = "2.1.0"
	if s := h.run(t, true, "check"); s.Version != "2.1.0" || s.Installed != v || !s.InBar {
		t.Fatal(s)
	}
}
