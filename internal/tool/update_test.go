package tool

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

type updateTransport func(*http.Request) (*http.Response, error)

func (f updateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func jsonBytes(t *testing.T, v any) []byte {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func hashBytes(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func testUpdateArchive(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for name, data := range files {
		if err := w.WriteHeader(&tar.Header{Name: "yakker/" + name, Mode: 0755, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func testRuntime(t *testing.T, arch string) map[string][]byte {
	header := make([]byte, 20)
	copy(header, "\x7fELF")
	header[4] = 2
	header[5] = 1
	header[18] = 62
	if arch == "arm64" {
		header[18] = 183
	}
	files := map[string][]byte{
		"manifest.json":  jsonBytes(t, map[string]any{"id": "io.github.joega.yakker", "version": "1.9.0"}),
		"BUILDINFO.json": jsonBytes(t, map[string]any{"version": "1.9.0", "platform": "linux/" + arch, "sourceCommit": strings.Repeat("a", 40), "sourceDirty": false}),
		"yakker":         header, "yakker-controller": header, "BarWidget.qml": []byte("// update fixture"),
	}
	inventory := UpdateInventory{1, map[string]string{}}
	for name, data := range files {
		inventory.Files[name] = hashBytes(data)
	}
	files["INVENTORY.json"] = jsonBytes(t, inventory)
	return files
}

type fakeUpdateDesktop struct {
	root                                string
	reserved, restarted, released       int
	holdError, reserveError, readyError bool
	interrupt                           bool
}

func (d *fakeUpdateDesktop) Hold(context.Context) error {
	if d.holdError {
		return errors.New("a recording starts within three minutes")
	}
	return nil
}
func (d *fakeUpdateDesktop) Reserve(context.Context) error {
	d.reserved++
	if d.reserveError {
		return errors.New("recording starts soon")
	}
	return nil
}
func (d *fakeUpdateDesktop) Release(context.Context) { d.released++ }
func (d *fakeUpdateDesktop) Restart(context.Context) error {
	d.restarted++
	if d.interrupt {
		panic("simulated worker interruption")
	}
	return nil
}
func (d *fakeUpdateDesktop) Ready(_ context.Context, version string, _ bool) error {
	if d.readyError && version == "1.9.0" {
		return errors.New("new player did not start")
	}
	var m struct{ Version string }
	raw, err := os.ReadFile(filepath.Join(d.root, "manifest.json"))
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, &m) != nil || m.Version != version {
		return errors.New("wrong running version")
	}
	return nil
}

type updateFixture struct {
	u        *updater
	desktop  *fakeUpdateDesktop
	pin      ReleasePin
	payload  []byte
	requests int
	offline  bool
	routes   map[string][]byte
}

func newUpdateFixture(t *testing.T) *updateFixture {
	t.Helper()
	source, target := installFixture(t)
	if err := os.WriteFile(filepath.Join(source, "manifest.json"), jsonBytes(t, map[string]any{"id": "io.github.joega.yakker", "version": "1.8.1"}), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := stageInstall(source, target, noValidation); err != nil {
		t.Fatal(err)
	}
	f := &updateFixture{desktop: &fakeUpdateDesktop{root: target}}
	f.u = &updater{root: target, target: target, stateDir: filepath.Join(t.TempDir(), "updates"), now: time.Now, desktop: f.desktop, validate: noValidation,
		background: recording.Background{DataDir: filepath.Join(t.TempDir(), "data")}}
	f.payload = testUpdateArchive(t, testRuntime(t, updateArchitecture()))
	f.pin = ReleasePin{SchemaVersion: 1, Tag: "v1.9.0", SourceCommit: strings.Repeat("a", 40), Archives: map[string]UpdateArchive{"amd64": {hashBytes(f.payload), int64(len(f.payload))}, "arm64": {hashBytes(f.payload), int64(len(f.payload))}}}
	name := archiveName(f.pin.Tag, updateArchitecture())
	base := updateRepository + "/releases/download/" + f.pin.Tag + "/"
	f.routes = map[string][]byte{updatePinURL: jsonBytes(t, f.pin), updateReleaseURL: []byte(`{"tag_name":"v1.9.0","draft":false,"prerelease":false}`), base + name: f.payload, base + name + ".sha256": []byte(hashBytes(f.payload) + "  " + name + "\n")}
	f.u.source = updateSource{client: &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
		f.requests++
		if f.offline {
			return nil, errors.New("offline")
		}
		body, ok := f.routes[r.URL.String()]
		code := 200
		if !ok {
			code = 404
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Header: make(http.Header)}, nil
	})}}
	return f
}
func (f *updateFixture) check(t *testing.T) {
	t.Helper()
	s, err := f.u.check(context.Background(), true)
	if err != nil || s.State != "available" {
		t.Fatalf("check: %+v %v", s, err)
	}
}
func TestUpdateVersionOrdering(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{{"1.9.9", "v1.10.0", -1}, {"2.0.0", "1.99.99", 1}, {"v1.8.1", "1.8.1", 0}} {
		got, err := compareVersions(tc.a, tc.b)
		if err != nil || got != tc.want {
			t.Fatal(tc, got, err)
		}
	}
	for _, v := range []string{"1.8.1-rc1", "01.2.3", "v1.2", "1.2.3\n", "4294967296.0.0"} {
		if _, err := compareVersions(v, "1.0.0"); err == nil {
			t.Fatal("accepted", v)
		}
	}
}
func TestUpdateDailyDeadlineOfflineAndOptOut(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	count := f.requests
	if _, err := f.u.check(context.Background(), false); err != nil || count != f.requests {
		t.Fatal("daily check repeated", err)
	}
	f.offline = true
	f.u.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	s, err := f.u.check(context.Background(), false)
	if err != nil || s.State != "available" || s.Pin == nil {
		t.Fatal("offline automatic check lost notice", s, err)
	}
	count = f.requests
	if _, err = f.u.check(context.Background(), false); err != nil || count != f.requests {
		t.Fatal("offline check did not back off")
	}
	s.Automatic = false
	s.CheckedAt = 0
	if err = f.u.save(s); err != nil {
		t.Fatal(err)
	}
	if _, err = f.u.check(context.Background(), false); err != nil || count != f.requests {
		t.Fatal("disabled automatic check used network")
	}
	if s, err = f.u.check(context.Background(), true); err != nil || s.State != "failed" || f.requests == count {
		t.Fatal("manual retry did not override opt-out")
	}
}
func TestUpdateInstallsVerifiedBundleAndRetainsOriginal(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	oldMarker, err := markerSource(f.u.target)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.u.apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.desktop.reserved != 1 || f.desktop.restarted != 1 || f.u.status().State != "updated" {
		t.Fatal(f.desktop, f.u.status())
	}
	if err = validateCompleteOwned(f.u.target, oldMarker.Source); err != nil {
		t.Fatal(err)
	}
	var tx updateTransaction
	if err = f.u.readState("transaction.json", &tx); err != nil || tx.Phase != "complete" {
		t.Fatal(tx, err)
	}
	raw, err := os.ReadFile(filepath.Join(tx.Backup, "manifest.json"))
	if err != nil || !bytes.Contains(raw, []byte("1.8.1")) {
		t.Fatal("previous runtime missing", err)
	}
	raw, err = os.ReadFile(filepath.Join(oldMarker.Source, "manifest.json"))
	if err != nil || !bytes.Contains(raw, []byte("1.8.1")) {
		t.Fatal("source checkout changed", err)
	}
}
func TestUpdateRejectsIncompatibleBackgroundWidget(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	// The candidate fixture predates recording protocol support.
	acceptanceWrite(t, filepath.Join(f.u.background.DataDir, "background", "preferences.json"), []byte(`{"enabled":true,"protocol":1}`), 0600)
	original, err := digest(filepath.Join(f.u.target, ".local-source.json"))
	if err != nil {
		t.Fatal(err)
	}
	err = f.u.apply(t.Context())
	if err == nil || !strings.Contains(err.Error(), "cannot use the enabled background recorder") {
		t.Fatal("candidate without recorder support was accepted", err)
	}
	if current, err := digest(filepath.Join(f.u.target, ".local-source.json")); err != nil || current != original {
		t.Fatal("incompatible archive replaced the installation", current, err)
	}
	if f.desktop.reserved != 0 || f.desktop.restarted != 0 {
		t.Fatal("incompatible archive reached desktop activation", f.desktop)
	}
}

func TestRecoveryRefusesLegacyRollbackWhileBackgroundRecordingIsEnabled(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	if err := f.u.apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	var tx updateTransaction
	if err := f.u.readState("transaction.json", &tx); err != nil {
		t.Fatal(err)
	}
	tx.Phase = "activated"
	if err := f.u.writeState("transaction.json", tx); err != nil {
		t.Fatal(err)
	}
	acceptanceWrite(t, filepath.Join(f.u.background.DataDir, "background", "preferences.json"), []byte(`{"enabled":true,"protocol":1}`), 0600)
	err := f.u.recover(t.Context())
	if err == nil || !strings.Contains(err.Error(), "cannot use the enabled background recorder") {
		t.Fatal("recovery tried to start an incompatible widget", err)
	}
	active, _ := digest(filepath.Join(f.u.target, ".local-source.json"))
	backup, _ := digest(filepath.Join(tx.Backup, ".local-source.json"))
	if active != tx.NewMarker || backup != tx.OldMarker || f.desktop.restarted != 1 || !f.u.pendingRecovery() {
		t.Fatal("incompatible rollback touched the app, its backup, or the journal")
	}
}

func TestUpdateRejectsUnsafeInputsBeforeReplacement(t *testing.T) {
	for _, test := range []string{"checksum", "changed-pin", "edited", "extra", "symlink", "busy-recording", "dirty-build"} {
		t.Run(test, func(t *testing.T) {
			f := newUpdateFixture(t)
			f.check(t)
			before, _ := digest(filepath.Join(f.u.target, "manifest.json"))
			name := archiveName(f.pin.Tag, updateArchitecture())
			url := updateRepository + "/releases/download/" + f.pin.Tag + "/" + name
			switch test {
			case "checksum":
				f.routes[url] = append([]byte("!"), f.payload[1:]...)
			case "changed-pin":
				p := f.pin
				p.SourceCommit = strings.Repeat("b", 40)
				f.routes[updatePinURL] = jsonBytes(t, p)
			case "edited":
				if err := os.WriteFile(filepath.Join(f.u.target, "BarWidget.qml"), []byte("user changes"), 0600); err != nil {
					t.Fatal(err)
				}
			case "extra":
				if err := os.WriteFile(filepath.Join(f.u.target, "personal.qml"), []byte("user file"), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink("/etc/passwd", filepath.Join(f.u.target, "personal.qml")); err != nil {
					t.Fatal(err)
				}
			case "busy-recording":
				f.desktop.reserveError = true
			case "dirty-build":
				files := testRuntime(t, updateArchitecture())
				files["BUILDINFO.json"] = []byte(`{"version":"1.9.0","platform":"linux/amd64","sourceCommit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sourceDirty":true}`)
				payload := testUpdateArchive(t, files)
				p := f.pin
				p.Archives = map[string]UpdateArchive{"amd64": {hashBytes(payload), int64(len(payload))}, "arm64": {hashBytes(payload), int64(len(payload))}}
				f.routes[updatePinURL] = jsonBytes(t, p)
				f.routes[url] = payload
				f.routes[url+".sha256"] = []byte(hashBytes(payload) + "  " + name)
				s := f.u.status()
				s.Pin = &p
				if err := f.u.save(s); err != nil {
					t.Fatal(err)
				}
			}
			if err := f.u.apply(context.Background()); err == nil {
				t.Fatal("unsafe update accepted")
			}
			after, _ := digest(filepath.Join(f.u.target, "manifest.json"))
			if after != before || f.desktop.restarted != 0 {
				t.Fatal("installed runtime changed")
			}
		})
	}
}
func TestUpdateRollbackAndInterruptedRecovery(t *testing.T) {
	for _, interrupted := range []bool{false, true} {
		t.Run(map[bool]string{false: "startup-failure", true: "interrupted-worker"}[interrupted], func(t *testing.T) {
			f := newUpdateFixture(t)
			f.check(t)
			if interrupted {
				f.desktop.interrupt = true
				func() {
					defer func() {
						if recover() == nil {
							t.Error("expected interruption")
						}
					}()
					_ = f.u.apply(context.Background())
				}()
				f.desktop.interrupt = false
				lock, err := f.u.lock()
				if err != nil {
					t.Fatal(err)
				}
				if err = f.u.recover(context.Background()); err == nil {
					t.Error("missing recovery notice")
				}
				lock.Close()
			} else {
				f.desktop.readyError = true
				if err := f.u.apply(context.Background()); err == nil {
					t.Fatal("startup failure accepted")
				}
			}
			if got := f.u.status(); got.State != "rolled_back" || got.Installed != "1.8.1" {
				t.Fatalf("rollback failed: %+v", got)
			}
			var tx updateTransaction
			if err := f.u.readState("transaction.json", &tx); err != nil || tx.Phase != "rolled_back" {
				t.Fatal(tx, err)
			}
		})
	}
}
func TestUpdateSerializationAndStateSymlinks(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	lock, err := f.u.lock()
	if err != nil {
		t.Fatal(err)
	}
	if err = f.u.apply(context.Background()); err == nil {
		t.Fatal("concurrent install accepted")
	}
	lock.Close()
	if err = os.Remove(filepath.Join(f.u.stateDir, "status.json")); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err = os.WriteFile(outside, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(outside, filepath.Join(f.u.stateDir, "status.json")); err != nil {
		t.Fatal(err)
	}
	if f.u.status().Pin != nil {
		t.Fatal("read status symlink")
	}
	if err = f.u.save(f.u.base()); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(outside)
	if string(raw) != "untouched" {
		t.Fatal("wrote through status symlink")
	}
}
func TestUpdateArchiveRejectsPathsLinksDuplicatesAndCorruption(t *testing.T) {
	for _, tc := range []struct {
		name      string
		typ       byte
		duplicate bool
	}{{"../escape", tar.TypeReg, false}, {"yakker/../../escape", tar.TypeReg, false}, {"/yakker/file", tar.TypeReg, false}, {"yakker/link", tar.TypeSymlink, false}, {"yakker/file", tar.TypeReg, true}, {"yakker/.local-source.json", tar.TypeReg, false}} {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		w := tar.NewWriter(z)
		h := &tar.Header{Name: tc.name, Typeflag: tc.typ, Linkname: "/etc/passwd", Mode: 0600}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if tc.duplicate {
			if err := w.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
		}
		_ = w.Close()
		_ = z.Close()
		if err := extractUpdate(b.Bytes(), t.TempDir()); err == nil {
			t.Fatal("accepted archive", tc)
		}
	}
	payload := testUpdateArchive(t, testRuntime(t, "amd64"))
	payload[len(payload)-4] ^= 0xff
	if err := extractUpdate(payload, t.TempDir()); err == nil {
		t.Fatal("accepted corrupt gzip trailer")
	}
}

func TestUpdateRecoveryPreservesEditsMadeAfterActivation(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	f.desktop.interrupt = true
	func() { defer func() { _ = recover() }(); _ = f.u.apply(context.Background()) }()
	f.desktop.interrupt = false
	file := filepath.Join(f.u.target, "BarWidget.qml")
	if err := os.WriteFile(file, []byte("new local edits"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := f.u.recover(context.Background()); err == nil {
		t.Fatal("recovery overwrote local edits")
	}
	raw, _ := os.ReadFile(file)
	if string(raw) != "new local edits" {
		t.Fatal("local edits lost")
	}
}
func TestUpdatePinGeneratorRequiresMatchingCleanRuntimes(t *testing.T) {
	root, archives := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte(`{"version":"1.9.0"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		raw := testUpdateArchive(t, testRuntime(t, arch))
		if err := os.WriteFile(filepath.Join(archives, archiveName("v1.9.0", arch)), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := GenerateReleasePin(root, archives, strings.Repeat("a", 40))
	if err != nil {
		t.Fatal(err)
	}
	var pin ReleasePin
	if json.Unmarshal(raw, &pin) != nil || pin.validate() != nil {
		t.Fatal("invalid generated pin")
	}
	if _, err = GenerateReleasePin(root, archives, strings.Repeat("b", 40)); err == nil {
		t.Fatal("accepted wrong source revision")
	}
	files := testRuntime(t, "amd64")
	files["BUILDINFO.json"] = []byte(`{"version":"1.9.0","platform":"linux/amd64","sourceCommit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sourceDirty":true}`)
	if err = os.WriteFile(filepath.Join(archives, archiveName("v1.9.0", "amd64")), testUpdateArchive(t, files), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = GenerateReleasePin(root, archives, strings.Repeat("a", 40)); err == nil {
		t.Fatal("accepted dirty runtime")
	}
}
func TestUpdateHTTPResponseBoundAndIncompleteInventory(t *testing.T) {
	source := updateSource{client: &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(strings.NewReader(strings.Repeat("!", 4097)))}, nil
	})}}
	if _, err := source.get(context.Background(), updatePinURL, 4096); err == nil {
		t.Fatal("accepted oversized response")
	}
	files := testRuntime(t, "amd64")
	delete(files, "BarWidget.qml")
	stage := t.TempDir()
	if err := extractUpdate(testUpdateArchive(t, files), stage); err != nil {
		t.Fatal(err)
	}
	pin := ReleasePin{SourceCommit: strings.Repeat("a", 40), Tag: "v1.9.0"}
	if err := verifyUpdateBundle(filepath.Join(stage, "yakker"), pin, "amd64"); err == nil {
		t.Fatal("accepted missing runtime file")
	}
}

func TestUpdateCurrentVersionDoesNotNeedAnExecutablePin(t *testing.T) {
	f := newUpdateFixture(t)
	f.routes[updateReleaseURL] = []byte(`{"tag_name":"v1.8.1","draft":false,"prerelease":false}`)
	delete(f.routes, updatePinURL)
	s, err := f.u.check(context.Background(), true)
	if err != nil || s.State != "current" || s.Pin != nil || s.Available != "" || f.requests != 1 {
		t.Fatal("current check required download pin", s, err, f.requests)
	}
}

func TestUpdateRefusesInstalledFIFOWithoutBlocking(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	file := filepath.Join(f.u.target, "BarWidget.qml")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(file, 0600); err != nil {
		t.Fatal(err)
	}
	if err := f.u.apply(context.Background()); err == nil {
		t.Fatal("accepted installed FIFO")
	}
}

func TestAutomaticCheckRequestsDetachedRecoveryWithoutRestarting(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	f.desktop.interrupt = true
	func() { defer func() { _ = recover() }(); _ = f.u.apply(context.Background()) }()
	f.desktop.interrupt = false
	restarts, requests := f.desktop.restarted, f.requests
	s, err := f.u.check(context.Background(), false)
	if err != nil || !s.RecoveryNeeded || f.desktop.restarted != restarts || f.requests != requests {
		t.Fatal("attached query tried recovery or network", s, err)
	}
}

func TestUpdateDoesNotRecreatePluginRemovedDuringDownload(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	original := f.u.source.client.Transport
	f.u.source.client.Transport = updateTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, ".tar.gz") {
			if err := os.RemoveAll(f.u.target); err != nil {
				return nil, err
			}
		}
		return original.RoundTrip(r)
	})
	if err := f.u.apply(context.Background()); err == nil {
		t.Fatal("accepted removed plugin")
	}
	if _, err := os.Lstat(f.u.target); !os.IsNotExist(err) {
		t.Fatal("recreated removed plugin", err)
	}
	if f.desktop.restarted != 0 {
		t.Fatal("restarted after removal")
	}
}

func TestUpdateHoldStopsBeforeReleaseRequestsAndDownloads(t *testing.T) {
	f := newUpdateFixture(t)
	f.check(t)
	requests := f.requests
	f.desktop.holdError = true
	if err := f.u.apply(context.Background()); err == nil {
		t.Fatal("ignored upcoming recording hold")
	}
	if f.requests != requests || f.desktop.reserved != 0 || f.desktop.restarted != 0 {
		t.Fatal("performed update work before hold cleared")
	}
}

func TestUpdateDesktopLatestKeepsWidgetOnVerified1x(t *testing.T) {
	f := newUpdateFixture(t)
	f.routes[updateReleaseURL] = []byte(`{"tag_name":"v2.0.0"}`)
	f.check(t) // A newer verified 1.x release is still offered.
	f.pin.Tag = "v1.8.1"
	f.routes[updatePinURL] = jsonBytes(t, f.pin)
	s, err := f.u.check(context.Background(), true)
	if err != nil || s.State != "current" || s.Pin != nil || s.Available != "" {
		t.Fatal("Desktop Latest affected current widget", s, err)
	}
	f.pin.Tag = "v2.0.0"
	f.routes[updatePinURL] = jsonBytes(t, f.pin)
	s, err = f.u.check(context.Background(), true)
	if err != nil || s.State != "failed" || s.Pin != nil || s.Available != "" {
		t.Fatal("accepted non-widget pin", s, err)
	}
}
