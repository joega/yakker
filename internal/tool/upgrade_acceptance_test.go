package tool

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

const acceptanceLegacyCommit = "133211645a407b1cf8a1c11dc8b06d06445dc906"    // v1.9.0
const acceptancePublishedCommit = "4a10ccb59e9313f77458d9683ef2e146e88cc521" // v1.9.4
const acceptanceClipsBaseline = "220f218017ba5ac951b674d01559e45fefc0fe00"   // v1.10.0

func acceptanceCommand(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir, cmd.Env = dir, env
	cmd.WaitDelay = time.Second
	return cmd.CombinedOutput()
}

func acceptanceMustRun(t *testing.T, ctx context.Context, dir string, env []string, args ...string) []byte {
	t.Helper()
	raw, err := acceptanceCommand(ctx, dir, env, args...)
	if err != nil {
		t.Fatalf("%s: %v\n%s", strings.Join(args, " "), err, raw)
	}
	return raw
}

func acceptanceWrite(t *testing.T, path string, raw []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, mode); err != nil {
		t.Fatal(err)
	}
}

func acceptanceCopy(t *testing.T, source, target string) {
	t.Helper()
	err := filepath.WalkDir(source, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("fixture source is not regular: %s", path)
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		raw, err := readRegular(path, 32<<20)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		acceptanceWrite(t, filepath.Join(target, rel), raw, info.Mode().Perm())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Each fixture has its own clean Git snapshot, including uncommitted working
// changes under test. Its archives are test fixtures, never release artifacts.
func acceptanceSnapshot(t *testing.T, ctx context.Context, root, destination, revision string, env []string) string {
	t.Helper()
	if revision != "" {
		raw := acceptanceMustRun(t, ctx, root, env, "git", "archive", revision)
		reader := tar.NewReader(bytes.NewReader(raw))
		for {
			header, err := reader.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if header.Typeflag == tar.TypeXGlobalHeader { // git archive's commit metadata.
				continue
			}
			if !filepath.IsLocal(header.Name) || header.Size > 32<<20 {
				t.Fatal("invalid source fixture entry", header.Name)
			}
			if header.Typeflag == tar.TypeDir {
				continue
			}
			if header.Typeflag != tar.TypeReg {
				t.Fatal("nonregular source fixture entry", header.Name)
			}
			data, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			acceptanceWrite(t, filepath.Join(destination, header.Name), data, os.FileMode(header.Mode).Perm())
		}
	} else {
		paths := acceptanceMustRun(t, ctx, root, env, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
		for _, name := range strings.Split(string(paths), "\x00") {
			if name == "" {
				continue
			}
			if !filepath.IsLocal(name) {
				t.Fatal("source path escaped checkout", name)
			}
			info, err := os.Lstat(filepath.Join(root, name))
			if os.IsNotExist(err) { // Include tracked deletions in the snapshot.
				continue
			}
			if err != nil || !info.Mode().IsRegular() {
				t.Fatal("source fixture requires regular files", name, err)
			}
			data, err := readRegular(filepath.Join(root, name), 32<<20)
			if err != nil {
				t.Fatal(err)
			}
			acceptanceWrite(t, filepath.Join(destination, name), data, info.Mode().Perm())
		}
		// Distinguish the candidate from v1.10.0 without changing the
		// workspace manifest or creating a real release.
		manifestPath := filepath.Join(destination, "manifest.json")
		var manifest map[string]any
		acceptanceReadJSON(t, manifestPath, &manifest)
		if manifest["version"] == "1.10.0" {
			manifest["version"] = "1.10.1"
			acceptanceWrite(t, manifestPath, mustJSON(manifest), 0600)
		}
	}
	acceptanceMustRun(t, ctx, destination, env, "git", "init", "-q")
	acceptanceMustRun(t, ctx, destination, env, "git", "add", "--all")
	acceptanceMustRun(t, ctx, destination, env, "git", "-c", "user.name=Yakker acceptance", "-c", "user.email=acceptance@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "Isolated acceptance snapshot")
	return strings.TrimSpace(string(acceptanceMustRun(t, ctx, destination, env, "git", "rev-parse", "HEAD")))
}

func acceptanceEnv(values map[string]string, inherit bool) []string {
	all := map[string]string{}
	if inherit {
		for _, entry := range os.Environ() {
			key, value, _ := strings.Cut(entry, "=")
			if strings.HasPrefix(key, "GIT_") {
				continue // A caller's Git redirection must never escape the snapshots.
			}
			all[key] = value
		}
	}
	for key, value := range values {
		all[key] = value
	}
	var env []string
	for key, value := range all {
		env = append(env, key+"="+value)
	}
	return env
}

func acceptanceReadJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := readRegular(path, 8<<20)
	if err != nil || json.Unmarshal(raw, value) != nil {
		t.Fatal("read fixture JSON", path, err)
	}
}

func TestUpgradeAcceptance(t *testing.T) {
	if os.Getenv("YAKKER_TEST_UPGRADE_ACCEPTANCE") != "1" {
		t.Skip("opt-in: YAKKER_TEST_UPGRADE_ACCEPTANCE=1 go test -race ./internal/tool -run '^TestUpgradeAcceptance$' -count=1 -v")
	}
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		t.Skip("acceptance requires Linux amd64 or arm64")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	gitCanary := filepath.Join(work, "do-not-use.git")
	acceptanceWrite(t, filepath.Join(gitCanary, "sentinel"), []byte("must remain untouched"), 0600)
	t.Setenv("GIT_DIR", gitCanary)
	buildEnv := acceptanceEnv(map[string]string{"GOWORK": "off", "GOFLAGS": "", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1"}, true)
	if raw, err := acceptanceCommand(ctx, root, buildEnv, "git", "cat-file", "-e", acceptanceLegacyCommit+"^{commit}"); err != nil {
		t.Fatalf("v1.9.0 source commit is required; use a checkout with full history (CI fetch-depth: 0): %v %s", err, raw)
	}
	if raw, err := acceptanceCommand(ctx, root, buildEnv, "git", "cat-file", "-e", acceptancePublishedCommit+"^{commit}"); err != nil {
		t.Fatalf("v1.9.4 source commit is required; use a checkout with full history (CI fetch-depth: 0): %v %s", err, raw)
	}
	legacySource, currentSource := filepath.Join(work, "legacy-source"), filepath.Join(work, "current-source")
	publishedSource, publishedArchives := filepath.Join(work, "published-source"), filepath.Join(work, "published-archives")
	legacySnapshot := acceptanceSnapshot(t, ctx, root, legacySource, acceptanceLegacyCommit, buildEnv)
	acceptanceSnapshot(t, ctx, root, publishedSource, acceptancePublishedCommit, buildEnv)
	currentSnapshot := acceptanceSnapshot(t, ctx, root, currentSource, "", buildEnv)
	legacyArchives, currentArchives := filepath.Join(work, "legacy-archives"), filepath.Join(work, "current-archives")
	acceptanceMustRun(t, ctx, legacySource, buildEnv, "go", "run", "./tools/release", "--arch", runtime.GOARCH, "--output", legacyArchives)
	acceptanceMustRun(t, ctx, publishedSource, buildEnv, "go", "run", "./tools/release", "--arch", runtime.GOARCH, "--output", publishedArchives)
	for _, arch := range []string{"amd64", "arm64"} {
		acceptanceMustRun(t, ctx, currentSource, buildEnv, "go", "run", "./tools/release", "--arch", arch, "--output", currentArchives)
	}
	pinRaw, err := GenerateReleasePin(currentSource, currentArchives, currentSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	var pin ReleasePin
	if err = json.Unmarshal(pinRaw, &pin); err != nil {
		t.Fatal(err)
	}
	version := strings.TrimPrefix(pin.Tag, "v")
	if comparison, err := compareVersions(version, "1.9.0"); err != nil || comparison <= 0 {
		t.Fatal("current fixture must be newer than v1.9.0")
	}
	legacyBundle := filepath.Join(work, "legacy-bundle")
	legacyRaw, err := os.ReadFile(filepath.Join(legacyArchives, archiveName("v1.9.0", runtime.GOARCH)))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(legacyBundle, 0700); err != nil {
		t.Fatal(err)
	}
	if err = extractUpdate(legacyRaw, legacyBundle); err != nil {
		t.Fatal(err)
	}
	publishedBundle := filepath.Join(work, "published-bundle")
	publishedRaw, err := os.ReadFile(filepath.Join(publishedArchives, archiveName("v1.9.4", runtime.GOARCH)))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(publishedBundle, 0700); err != nil {
		t.Fatal(err)
	}
	if err = extractUpdate(publishedRaw, publishedBundle); err != nil {
		t.Fatal(err)
	}
	baselineSource, baselineArchives := filepath.Join(work, "baseline-source"), filepath.Join(work, "baseline-archives")
	acceptanceSnapshot(t, ctx, root, baselineSource, acceptanceClipsBaseline, buildEnv)
	acceptanceMustRun(t, ctx, baselineSource, buildEnv, "go", "run", "./tools/release", "--arch", runtime.GOARCH, "--output", baselineArchives)
	baseline := filepath.Join(work, "baseline-bundle")
	if err = os.MkdirAll(baseline, 0700); err != nil {
		t.Fatal(err)
	}
	baselineArchive, err := os.ReadFile(filepath.Join(baselineArchives, archiveName("v1.10.0", runtime.GOARCH)))
	if err != nil {
		t.Fatal(err)
	}
	if err = extractUpdate(baselineArchive, baseline); err != nil {
		t.Fatal(err)
	}
	baseline = filepath.Join(baseline, "yakker")
	report := map[string]any{"legacySourceCommit": acceptanceLegacyCommit, "legacySnapshotCommit": legacySnapshot, "currentSnapshotCommit": currentSnapshot, "to": version, "fixturesOnly": true, "cases": map[string]any{}}
	t.Run("published-1.9.4-upgrade", func(t *testing.T) {
		report["cases"].(map[string]any)["published-1.9.4-upgrade"] = acceptanceScenario(t, ctx, filepath.Join(publishedBundle, "yakker"), currentArchives, pin, pinRaw, "published-1.9.4-upgrade")
	})
	for _, scenario := range []string{"upgrade", "failed-startup-rollback", "interrupted-worker-recovery", "interrupted-download-retry", "interrupted-staging-retry", "duplicate-worker-retry", "prepared-journal-recovery", "malformed-journal-recovery"} {
		t.Run(scenario, func(t *testing.T) {
			result := acceptanceScenario(t, ctx, filepath.Join(legacyBundle, "yakker"), currentArchives, pin, pinRaw, scenario)
			report["cases"].(map[string]any)[scenario] = result
		})
	}
	for _, scenario := range []string{"shell-library-upgrade", "background-capture-upgrade", "background-capture-rollback"} {
		t.Run(scenario, func(t *testing.T) {
			report["cases"].(map[string]any)[scenario] = acceptanceScenario(t, ctx, baseline, currentArchives, pin, pinRaw, scenario)
		})
	}
	if entries, err := os.ReadDir(gitCanary); err != nil || len(entries) != 1 || entries[0].Name() != "sentinel" {
		t.Fatal("inherited Git redirection modified another directory", err)
	}
	report["gitRedirectionIgnored"] = true
	report["passed"] = !t.Failed()
	raw, _ := json.MarshalIndent(report, "", "  ")
	t.Log(string(raw))
	if path := os.Getenv("YAKKER_UPGRADE_ACCEPTANCE_REPORT"); path != "" {
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal("report must be a new file", err)
		}
		_, writeErr := file.Write(append(raw, '\n'))
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			t.Fatal(writeErr, closeErr)
		}
	}
}

func acceptanceScenario(t *testing.T, ctx context.Context, legacyBundle, archives string, pin ReleasePin, pinRaw []byte, scenario string) map[string]any {
	t.Helper()
	// The real radio owner uses a Unix socket: keep its private path short even
	// when the subtest name and the checkout path are long.
	root, err := os.MkdirTemp("/tmp", "ya-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	home, bin := filepath.Join(root, "home"), filepath.Join(root, "bin")
	target := filepath.Join(home, ".config/omarchy/plugins/io.github.joega.yakker")
	owner := filepath.Join(root, "original-source")
	background := strings.HasPrefix(scenario, "background-capture-")
	managed := scenario == "managed-widget-upgrade"
	published := scenario == "published-1.9.4-upgrade" || managed
	libraryUpgrade := scenario == "shell-library-upgrade" || scenario == "background-capture-upgrade"
	var oldManifest struct{ Version string }
	acceptanceReadJSON(t, filepath.Join(legacyBundle, "manifest.json"), &oldManifest)
	acceptanceCopy(t, legacyBundle, owner)
	acceptanceCopy(t, owner, target)
	marker := installMarker{Source: owner, Files: map[string]string{}}
	_ = filepath.WalkDir(target, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(target, path)
			marker.Files[filepath.ToSlash(rel)], err = digest(path)
			if err != nil {
				t.Fatal(err)
			}
		}
		return nil
	})
	markerRaw := append(mustJSON(marker), '\n')
	acceptanceWrite(t, filepath.Join(target, ".local-source.json"), markerRaw, 0600)
	backups := filepath.Join(home, ".config/omarchy/plugin-backups")
	for i := 0; i < 3; i++ {
		acceptanceCopy(t, target, filepath.Join(backups, fmt.Sprintf("io.github.joega.yakker-20200101-00000%d.000000000", i)))
	}
	data, state, config, runtimeDir := filepath.Join(home, "data"), filepath.Join(home, "state"), filepath.Join(home, ".config"), filepath.Join(home, "runtime")
	for _, dir := range []string{bin, state, runtimeDir, filepath.Join(home, "cache"), filepath.Join(root, "empty-certs")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	index := filepath.Join(data, "yakker/recordings.json")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rule := recording.Schedule{ID: "fixture-rule", Label: "Paused fixture show", StationID: "wbz-fm", StationName: "Fixture station", StreamURL: "https://example.invalid/unrequested",
		Weekdays: []int{1}, StartTime: "12:00", EndTime: "12:30", Timezone: "UTC", Enabled: false}
	history := struct {
		recording.Recording
		Occurrence string `json:"occurrence"`
	}{Recording: recording.Recording{ID: "fixture-recording", ScheduleID: rule.ID, StationID: rule.StationID, StationName: rule.StationName,
		Label: "Saved history fixture", PlannedStart: "2026-01-01T00:00:00Z", PlannedEnd: "2026-01-01T00:01:00Z", Status: "missed", Reason: "Fixture: intentionally no capture"}}
	mediaDir := filepath.Join(home, "media")
	media := filepath.Join(mediaDir, "keep-audio.opus")
	if published || libraryUpgrade {
		history.Status, history.Reason = "complete", ""
		history.Folder, history.Filename = mediaDir, history.ID+".opus"
		history.StartedAt, history.EndedAt, history.DurationSeconds = history.PlannedStart, "2026-01-01T00:00:06Z", 6
		media = filepath.Join(mediaDir, history.Filename)
		if err := os.MkdirAll(mediaDir, 0700); err != nil {
			t.Fatal(err)
		}
		acceptanceMustRun(t, ctx, root, nil, "ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=6", "-c:a", "libopus", media)
		info, err := os.Stat(media)
		if err != nil {
			t.Fatal(err)
		}
		history.Bytes = info.Size()
	} else {
		acceptanceWrite(t, media, []byte("retention must never touch recording storage"), 0600)
	}
	acceptanceWrite(t, index, mustJSON(map[string]any{"version": 1, "revision": 1,
		"settings":  map[string]any{"folder": mediaDir, "storageCapBytes": 5368709120, "freeSpaceReserveBytes": 0, "concurrency": 3},
		"schedules": []recording.Schedule{rule}, "recordings": []any{history}, "seen": map[string]any{}, "ruleFrom": map[string]any{rule.ID: now}, "cursor": now}), 0600)
	preferences := filepath.Join(config, "omarchy/shell.json")
	acceptanceWrite(t, preferences, []byte(`{"fixture":"isolated preferences","volume":42,"muted":true}`), 0600)
	custom := filepath.Join(config, "yakker/stations.json")
	stationID, audioURL := "user-"+strings.Repeat("a", 32), "https://example.invalid/unrequested"
	var shellRequests atomic.Int32
	if scenario == "shell-library-upgrade" {
		audioURL = acceptanceAudio(t, &shellRequests)
	}
	acceptanceWrite(t, custom, mustJSON([]map[string]string{{"id": stationID, "name": "Fixture custom station", "streamUrl": audioURL}}), 0600)
	if libraryUpgrade {
		acceptanceWrite(t, filepath.Join(bin, "mpv"), []byte("#!/bin/sh\nexec /usr/bin/mpv --ao=null \"$@\"\n"), 0700)
	}
	routes := map[string][]byte{updatePinURL: pinRaw, updateReleaseURL: mustJSON(map[string]any{"tag_name": pin.Tag, "draft": false, "prerelease": false})}
	archiveName := archiveName(pin.Tag, runtime.GOARCH)
	for _, name := range []string{archiveName, archiveName + ".sha256"} {
		raw, err := os.ReadFile(filepath.Join(archives, name))
		if err != nil {
			t.Fatal(err)
		}
		routes[updateRepository+"/releases/download/"+pin.Tag+"/"+name] = raw
	}
	if managed {
		managedRoutes(t, routes, archives)
	}
	var downloadGate, stageGate *acceptanceGate
	if scenario == "interrupted-download-retry" || scenario == "duplicate-worker-retry" {
		downloadGate = newAcceptanceGate(t)
	}
	if scenario == "interrupted-staging-retry" {
		stageGate = newAcceptanceGate(t)
	}
	proxy, ca := acceptanceHTTPS(t, root, routes, downloadGate)
	log, err := os.Create(filepath.Join(root, "processes.log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = log.Close() })
	childCtx, cancel := context.WithCancel(ctx)
	desktop := &acceptanceDesktop{
		stageGate: stageGate,
		ctx:       childCtx, target: target, root: home, version: strings.TrimPrefix(pin.Tag, "v"), logs: log,
		failNew: scenario == "failed-startup-rollback" || scenario == "background-capture-rollback", interruptNew: scenario == "interrupted-worker-recovery",
		startupDone: make(chan BackupSummary, 1), firstStartup: make(chan BackupSummary, 1),
		swapReached: make(chan struct{}), resumeRestart: make(chan struct{}), restartEnded: make(chan struct{}),
	}
	rpc, token := acceptanceDesktopServer(t, desktop, bin)
	desktop.env = acceptanceEnv(map[string]string{"HOME": home, "XDG_CONFIG_HOME": config, "XDG_DATA_HOME": data, "XDG_STATE_HOME": state,
		"XDG_CACHE_HOME": filepath.Join(home, "cache"), "XDG_RUNTIME_DIR": runtimeDir, "PATH": bin + ":/usr/bin:/bin", "LANG": "C.UTF-8",
		"HTTPS_PROXY": proxy, "HTTP_PROXY": proxy, "ALL_PROXY": proxy, "NO_PROXY": "127.0.0.1", "SSL_CERT_FILE": ca, "SSL_CERT_DIR": filepath.Join(root, "empty-certs"),
		"YAKKER_ACCEPTANCE_RPC": rpc, "YAKKER_ACCEPTANCE_TOKEN": token, "GORACE": "atexit_sleep_ms=0"}, false)
	t.Cleanup(func() {
		cancel()
		desktop.releaseInterruptedRestart()
		desktop.mu.Lock()
		controller := desktop.controller
		desktop.mu.Unlock()
		if controller != nil {
			controller.stop()
		}
		desktop.workers.Wait()
		if t.Failed() {
			raw, _ := os.ReadFile(log.Name())
			t.Logf("isolated child logs:\n%s", raw)
		}
	})
	var capture *acceptanceBackground
	if background {
		capture = startAcceptanceBackground(t, childCtx, desktop, data, runtimeDir)
	}
	if err := desktop.start(); err != nil {
		t.Fatal(err)
	}
	beta := func(args ...string) betaStatus {
		t.Helper()
		raw := acceptanceMustRun(t, childCtx, home, desktop.env, append([]string{filepath.Join(target, "yakker"), "beta"}, args...)...)
		var status betaStatus
		if err := json.Unmarshal(raw, &status); err != nil || !status.OK {
			t.Fatal(string(raw), err)
		}
		return status
	}
	var receipt betaState
	receiptFile := filepath.Join(state, "yakker/updates", betaFile)
	if managed {
		beta("enable")
		beta("check")
		if s := beta("install", "2.0.0"); !s.InBar || !s.CanRollback || s.Installed != "2.0.0" {
			t.Fatal(s)
		}
		acceptanceReadJSON(t, receiptFile, &receipt)
	}
	for _, action := range []string{"--disable-automatic", "--check"} {
		acceptanceMustRun(t, childCtx, home, desktop.env, filepath.Join(target, "yakker"), "update", action)
	}
	var checked UpdateStatus
	acceptanceReadJSON(t, filepath.Join(state, "yakker/updates/status.json"), &checked)
	if checked.State != "available" || checked.Automatic {
		t.Fatal("legacy helper did not find the fixture release or lost opt-out", checked)
	}
	if scenario == "shell-library-upgrade" {
		verifyShellCaptureHold(t, childCtx, desktop, stationID)
	}
	preserved := map[string]string{}
	var originalIndex map[string]any
	acceptanceReadJSON(t, index, &originalIndex)
	for _, path := range []string{preferences, custom, media} {
		preserved[path], err = digest(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	var raw []byte
	var applyErr error
	var interruption map[string]any
	if strings.HasSuffix(scenario, "-journal-recovery") {
		return acceptanceJournalRecovery(t, childCtx, desktop, state, archives, pin, markerRaw, preserved, originalIndex, index, backups, owner, scenario)
	} else if strings.HasSuffix(scenario, "-retry") {
		gate := downloadGate
		if gate == nil {
			gate = stageGate
		}
		raw, applyErr, interruption = acceptancePausedWorker(t, childCtx, desktop, state, gate, markerRaw, scenario)
	} else if scenario == "interrupted-worker-recovery" {
		raw, applyErr, interruption = acceptanceInterruptedWorker(t, childCtx, desktop, state, pin)
	} else {
		raw, applyErr = acceptanceCommand(childCtx, home, desktop.env, filepath.Join(target, "yakker"), "update", "--apply")
	}
	var status UpdateStatus
	acceptanceReadJSON(t, filepath.Join(state, "yakker/updates/status.json"), &status)
	var tx updateTransaction
	acceptanceReadJSON(t, filepath.Join(state, "yakker/updates/transaction.json"), &tx)
	result := map[string]any{"from": oldManifest.Version, "to": desktop.version, "transaction": tx.Phase, "automaticChecksDisabled": true}
	for key, value := range interruption {
		result[key] = value
	}
	successfulUpgrade := scenario == "upgrade" || libraryUpgrade || published || strings.HasSuffix(scenario, "-retry")
	if successfulUpgrade {
		if applyErr != nil || status.State != "updated" || tx.Phase != "complete" {
			t.Fatalf("legacy apply failed: %v %s; status=%+v transaction=%+v", applyErr, raw, status, tx)
		}
		select {
		case cleanup := <-desktop.startupDone:
			if !cleanup.Available || cleanup.Count != 2 || !background && !published && !libraryUpgrade && cleanup.Removed != 2 {
				t.Fatal("new startup did not perform retention after the legacy worker", cleanup)
			}
			result["startupRemoved"] = cleanup.Removed
			result["waitedForLegacyWorker"] = desktop.startupRetries.Load() > 0
			if desktop.startupRetries.Load() == 0 {
				t.Fatal("startup cleanup never waited for the legacy worker")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("new-version startup retention never finished")
		}
		if err = verifyUpdateBundle(target, pin, runtime.GOARCH); err != nil {
			t.Fatal("installed release inventory", err)
		}
		if status.Installed != desktop.version {
			t.Fatal("wrong installed version", status)
		}
	} else {
		if applyErr == nil || status.State != "rolled_back" || tx.Phase != "rolled_back" {
			t.Fatalf("failed or interrupted update did not roll back: %v %s %+v %+v", applyErr, raw, status, tx)
		}
		current, err := os.ReadFile(filepath.Join(target, ".local-source.json"))
		if err != nil || !bytes.Equal(current, markerRaw) {
			t.Fatal("rollback did not restore exact original marker", err)
		}
	}
	entries, err := os.ReadDir(backups)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	if successfulUpgrade {
		if len(names) != 2 || names[0] != "io.github.joega.yakker-20200101-000002.000000000" || names[1] != filepath.Base(tx.Backup) {
			t.Fatal("retention did not keep exactly the newest two", names)
		}
	} else if len(names) != 4 {
		t.Fatal("failed update pruned backups", names)
	}
	if err = validateCompleteOwned(target, owner); err != nil {
		t.Fatal("installed files or original ownership changed", err)
	}
	for path, hash := range preserved {
		actual, err := digest(path)
		if err != nil || actual != hash {
			t.Fatal("preference, metadata or recording fixture changed", path, err)
		}
	}
	var finalIndex map[string]any
	acceptanceReadJSON(t, index, &finalIndex)
	// Scheduler cursor/revision bookkeeping may advance during a real restart;
	// the user's settings, schedules, recording rows and recovery maps must not.
	for _, key := range []string{"version", "settings", "schedules", "recordings", "seen", "ruleFrom"} {
		if !bytes.Equal(mustJSON(originalIndex[key]), mustJSON(finalIndex[key])) {
			t.Fatalf("recording metadata changed %s: before=%s after=%s", key, mustJSON(originalIndex[key]), mustJSON(finalIndex[key]))
		}
	}
	desktop.mu.Lock()
	final := desktop.controller.snapshot()
	desktop.mu.Unlock()
	wantVersion := desktop.version
	if !successfulUpgrade {
		wantVersion = oldManifest.Version
	}
	if final["version"] != wantVersion || final["ready"] != true || final["wanted"] != false || final["volume"] != float64(42) || final["muted"] != true {
		t.Fatal("restarted controller or preferences mismatch", final)
	}
	if managed {
		if s := beta("status"); s.Preview || !s.InBar || !s.CanRollback || s.Installed != "2.0.0" || !s.Enabled {
			t.Fatal(s)
		}
		if s := beta("check"); s.Version != "2.0.0" {
			t.Fatal(s)
		}
		if s := beta("preview"); !s.Preview || s.Version != "" {
			t.Fatal(s)
		}
		if s := beta("check"); s.Version != "2.1.0-beta.1" {
			t.Fatal(s)
		}
		if s := beta("install", "2.1.0-beta.1"); !s.InBar || !s.CanRollback || s.Installed != "2.1.0-beta.1" {
			t.Fatal(s)
		}
		var updated betaState
		acceptanceReadJSON(t, receiptFile, &updated)
		if updated.Active == nil || receipt.Active == nil || updated.Active.Slot != receipt.Active.Slot {
			t.Fatal("lost rollback slot")
		}
		beta("stable")
		if s := beta("check"); s.Version != "" || s.Installed != "2.1.0-beta.1" || !s.InBar {
			t.Fatal(s)
		}
		if s := beta("rollback"); s.InBar || s.Installed != "" || s.CanRollback || s.Enabled {
			t.Fatal(s)
		}
		result["managedUpgradeAndRollback"] = true
	}
	if capture != nil {
		capture.verify(t, childCtx, final)
		result["sameCaptureKeptRunning"] = true
	}
	if libraryUpgrade {
		verifyLibraryUpgradeAndRollback(t, childCtx, desktop, tx, index, state, history.ID, capture, runtimeDir)
		result["libraryWritesAndRollbackVerified"] = true
		if capture == nil {
			result["heldDuringShellCapture"] = true
		} else {
			result["refreshedAfterCapture"] = true
		}
	}
	if published {
		recordings, _ := final["recordings"].(map[string]any)
		rows, _ := recordings["recordings"].([]any)
		if len(rows) != 1 {
			t.Fatal("published upgrade changed saved recording inventory", rows)
		}
		row, _ := rows[0].(map[string]any)
		if row["id"] != history.ID || row["playable"] != true {
			t.Fatal("saved audio was unavailable after the published upgrade", row)
		}
		acceptanceMustRun(t, ctx, root, nil, "ffmpeg", "-nostdin", "-v", "error", "-xerror", "-i", media, "-f", "null", "-")
		result["savedAudioDecodedAfterUpgrade"] = true
	}
	result["passed"], result["backups"], result["preferencesAndRecordingsPreserved"] = true, len(names), true
	return result
}

func acceptanceInterruptedWorker(t *testing.T, ctx context.Context, desktop *acceptanceDesktop, state string, pin ReleasePin) ([]byte, error, map[string]any) {
	t.Helper()
	cmd := exec.CommandContext(ctx, filepath.Join(desktop.target, "yakker"), "update", "--apply")
	cmd.Dir, cmd.Env = desktop.root, desktop.env
	cmd.WaitDelay = time.Second
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var waitErr error
	go func() { waitErr = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		desktop.releaseInterruptedRestart()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("interrupted updater did not exit")
		}
	})
	select {
	case <-desktop.swapReached:
	case <-done:
		t.Fatalf("updater exited before interruption point: %v %s", waitErr, output.Bytes())
	case <-time.After(20 * time.Second):
		t.Fatal("updater never reached the post-exchange restart boundary")
	}
	journal := filepath.Join(state, "yakker/updates/transaction.json")
	var activated updateTransaction
	acceptanceReadJSON(t, journal, &activated)
	if activated.Phase != "activated" || activated.OldVersion != "1.9.0" || activated.NewVersion != desktop.version {
		t.Fatal("interruption point is not an activated upgrade", activated)
	}
	if err := verifyUpdateBundle(desktop.target, pin, runtime.GOARCH); err != nil {
		t.Fatal("new files were not installed before the kill", err)
	}
	if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("SIGKILL did not terminate the updater")
	}
	exit, ok := waitErr.(*exec.ExitError)
	if !ok {
		t.Fatal("expected a signalled process exit", waitErr)
	}
	signal, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !signal.Signaled() || signal.Signal() != syscall.SIGKILL {
		t.Fatal("updater was not killed with SIGKILL", waitErr)
	}
	desktop.releaseInterruptedRestart()
	select {
	case <-desktop.restartEnded:
	case <-time.After(5 * time.Second):
		t.Fatal("isolated restart adapter did not finish after the kill")
	}
	var afterKill updateTransaction
	acceptanceReadJSON(t, journal, &afterKill)
	if !bytes.Equal(mustJSON(activated), mustJSON(afterKill)) {
		t.Fatal("killed updater completed or rolled back its journal")
	}
	// Relaunch the installed new controller. Its startup maintenance must leave
	// the unfinished transaction untouched before recovery takes over.
	if err := desktop.start(); err != nil {
		t.Fatal("relaunch installed controller", err)
	}
	select {
	case cleanup := <-desktop.startupDone:
		if cleanup.Removed != 0 || cleanup.Retry || cleanup.Available || cleanup.Keep != retainedBackups || cleanup.Message != "Startup backup cleanup postponed until update recovery is resolved." {
			t.Fatal("startup cleanup ran on an unfinished update", cleanup)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("relaunch did not check startup cleanup safety")
	}
	entries, err := os.ReadDir(filepath.Join(desktop.root, ".config/omarchy/plugin-backups"))
	if err != nil || len(entries) != 4 {
		t.Fatal("unfinished update lost a backup", len(entries), err)
	}
	// These are the same real CLI actions used by UpdateService on startup:
	// discover RecoveryNeeded even with daily checks off, then request recovery.
	raw := acceptanceMustRun(t, ctx, desktop.root, desktop.env, filepath.Join(desktop.target, "yakker"), "update", "--automatic")
	var notice UpdateStatus
	if json.Unmarshal(raw, &notice) != nil || !notice.RecoveryNeeded || notice.Automatic {
		t.Fatal("relaunch did not request recovery with daily checks disabled", string(raw))
	}
	var beforeRecovery updateTransaction
	acceptanceReadJSON(t, journal, &beforeRecovery)
	if !bytes.Equal(mustJSON(activated), mustJSON(beforeRecovery)) {
		t.Fatal("relaunch changed the unfinished journal before recovery")
	}
	_, _ = acceptanceCommand(ctx, desktop.root, desktop.env, filepath.Join(desktop.target, "yakker"), "update", "--recover")
	// The caller checks the persisted rollback, exact original runtime,
	// controller readiness, all backups and populated user data after recovery.
	return output.Bytes(), waitErr, map[string]any{
		"workerKilledWithSIGKILL": true, "interruptedAfterAtomicExchange": true,
		"unfinishedJournalPreserved": true, "startupCleanupSkippedWhileUnfinished": true,
		"recoveryRequestedOnRelaunch": true,
	}
}
