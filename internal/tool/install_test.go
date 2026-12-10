package tool

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/joega/yakker/internal/radio"
)

func TestInstallIncludesBundledStationArtwork(t *testing.T) {
	stations, err := radio.LoadStations("../../stations.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, station := range stations {
		artwork, _ := station["artwork"].(string)
		if !slices.Contains(installFiles, artwork) {
			t.Errorf("station %s artwork %q missing from installation", station["id"], artwork)
		}
	}
}

func installFixture(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	source := filepath.Join(base, "source")
	target := filepath.Join(base, "omarchy", "plugins", "io.github.joega.yakker")
	for _, name := range installFiles {
		path := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0644)
		if name == "yakker-controller" || name == "yakker" {
			mode = 0755
		}
		if err := os.WriteFile(path, []byte("original "+name), mode); err != nil {
			t.Fatal(err)
		}
	}
	return source, target
}

func stageInstall(source, target string, validate func(string) error) (string, error) {
	return stageInstallFiles(source, target, source, installFiles, "", validate, nil)
}

func noValidation(string) error { return nil }

func TestManualReinstallWaitsForNewShellBeforeCleaningBackups(t *testing.T) {
	source, _ := installFixture(t)
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("YAKKER_TEST_SHELL_PID", strconv.Itoa(os.Getpid()))
	fixtures := map[string]string{
		"omarchy": `#!/bin/sh
case "$1 $2" in
  'plugin validate'|'plugin enable') exit 0 ;;
  'plugin list') printf '[{"id":"io.github.joega.yakker"}]\n' ;;
  *) exit 1 ;;
esac
`,
		"omarchy-shell": `#!/bin/sh
case "$1 $2" in
  'shell rescanPlugins') exit 0 ;;
  'io.github.joega.yakker status') printf '{"ready":%s,"recordingReady":true,"version":"1.11.0","shellPid":%s}\n' "${YAKKER_TEST_READY:-true}" "$YAKKER_TEST_SHELL_PID" ;;
  *) exit 1 ;;
esac
`,
	}
	for name, content := range fixtures {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "manifest.json"), []byte(`{"id":"io.github.joega.yakker","version":"1.11.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	u, err := newUpdater(source)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Install(t.Context(), source, &out); err != nil || strings.Contains(out.String(), "Restart required") || !strings.Contains(out.String(), "Yakker is ready") {
		t.Fatalf("first install: %v\n%s", err, &out)
	}
	for range 3 {
		if _, err := stageInstall(source, u.target, noValidation); err != nil {
			t.Fatal(err)
		}
	}
	oldMarker, err := digest(filepath.Join(u.target, ".local-source.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "Panel.qml"), []byte("QML-only update, same version and controller"), 0644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Install(t.Context(), source, &out); err != nil || !strings.Contains(out.String(), "omarchy restart shell") || strings.Contains(out.String(), "Yakker is ready") {
		t.Fatalf("same-version reinstall: %v\n%s", err, &out)
	}
	entries, err := os.ReadDir(u.backupRoot())
	if err != nil || len(entries) != 4 {
		t.Fatalf("reinstall pruned backups: %d entries, %v", len(entries), err)
	}
	// A completed self-update to the same release can predate this reinstall.
	tx := updateTransaction{Phase: "complete", Backup: filepath.Join(u.backupRoot(), entries[len(entries)-1].Name()), Owner: source,
		OldVersion: "1.10.0", NewVersion: "1.11.0", OldMarker: oldMarker, NewMarker: oldMarker}
	if err := u.writeState("transaction.json", tx); err != nil {
		t.Fatal(err)
	}
	u.root = u.target
	if result := u.startupBackups(t.Context()); !result.Retry || result.Count != 4 || result.Removed != 0 {
		t.Fatalf("startup pruned backups while the old shell reported ready: %+v", result)
	}
	if result := u.backups(true); result.Removable != 0 || result.Removed != 0 || result.Count != 4 {
		t.Fatalf("manual cleanup bypassed the restart requirement: %+v", result)
	}

	// Allow at least one Linux clock tick before launching a fresh stand-in
	// shell. Its reported PID is read through the same IPC path as production.
	time.Sleep(25 * time.Millisecond)
	freshShell := exec.CommandContext(t.Context(), "sleep", "30")
	if err := freshShell.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = freshShell.Process.Kill(); _ = freshShell.Wait() })
	t.Setenv("YAKKER_TEST_SHELL_PID", strconv.Itoa(freshShell.Process.Pid))
	t.Setenv("YAKKER_TEST_READY", "false")
	if result := u.startupBackups(t.Context()); !result.Retry || result.Removed != 0 {
		t.Fatalf("startup pruned backups before the new shell was ready: %+v", result)
	}
	t.Setenv("YAKKER_TEST_READY", "true")
	var activation manualInstallActivation
	if err := u.readState("manual-install.json", &activation); err != nil {
		t.Fatal(err)
	}
	staleActivation := activation
	staleActivation.ID = "interrupted-reinstall"
	if err := u.writeState("manual-install.json", staleActivation); err != nil {
		t.Fatal(err)
	}
	if result := u.startupBackups(t.Context()); result.Removed != 0 || result.Count != 4 {
		t.Fatalf("startup trusted another install's activation record: %+v", result)
	}
	if err := u.writeState("manual-install.json", activation); err != nil {
		t.Fatal(err)
	}
	if result := u.startupBackups(t.Context()); result.Retry || result.Count != 2 || result.Removed != 2 {
		t.Fatalf("the fresh, ready shell did not resume cleanup: %+v", result)
	}
	for i, entry := range entries {
		assertBackupExists(t, u, entry.Name(), i >= len(entries)-retainedBackups)
	}
}

func TestInstallStagesExecutableAndPreservesPrevious(t *testing.T) {
	source, target := installFixture(t)
	if backup, err := stageInstall(source, target, noValidation); err != nil || backup != "" {
		t.Fatalf("first install: %s %v", backup, err)
	}
	if err := validateOwned(target, source); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(target, "yakker-controller"))
	if err != nil || info.Mode().Perm()&0111 == 0 {
		t.Fatal("lost executable permissions")
	}
	if err = os.WriteFile(filepath.Join(source, "yakker-controller"), []byte("new controller"), 0755); err != nil {
		t.Fatal(err)
	}
	backup, err := stageInstall(source, target, noValidation)
	if err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(filepath.Join(backup, "yakker-controller"))
	if err != nil || string(old) != "original yakker-controller" {
		t.Fatal("did not retain previous installation")
	}
	if filepath.Dir(backup) == filepath.Dir(target) {
		t.Fatal("backup would be discovered as a duplicate plugin")
	}
	if err = validateOwned(target, source); err != nil {
		t.Fatal(err)
	}
}
func TestInstallRefusesEditedOrUnmanagedFiles(t *testing.T) {
	for _, mode := range []string{"edited", "unmanaged", "other-source", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			source, target := installFixture(t)
			if _, err := stageInstall(source, target, noValidation); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "edited":
				if err := os.WriteFile(filepath.Join(target, "Panel.qml"), []byte("user edit"), 0644); err != nil {
					t.Fatal(err)
				}
			case "unmanaged":
				if err := os.Remove(filepath.Join(target, ".local-source.json")); err != nil {
					t.Fatal(err)
				}
			case "other-source":
				source = filepath.Dir(source)
			case "symlink":
				old := target + "-real"
				if err := os.Rename(target, old); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(old, target); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := stageInstall(source, target, noValidation); err == nil {
				t.Fatal("overwrote protected installation")
			}
		})
	}
}
func TestFailedStagingLeavesInstalledCopy(t *testing.T) {
	source, target := installFixture(t)
	if _, err := stageInstall(source, target, noValidation); err != nil {
		t.Fatal(err)
	}
	original, err := digest(filepath.Join(target, "yakker-controller"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(source, "yakker-controller"), []byte("updated"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err = stageInstall(source, target, func(string) error { return errors.New("validation failed") }); err == nil {
		t.Fatal("ignored validation failure")
	}
	actual, err := digest(filepath.Join(target, "yakker-controller"))
	if err != nil || actual != original {
		t.Fatal("failed staging modified installed copy")
	}
}
func TestMissingBuildLeavesInstalledCopy(t *testing.T) {
	source, target := installFixture(t)
	if _, err := stageInstall(source, target, noValidation); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(source, "yakker-controller")); err != nil {
		t.Fatal(err)
	}
	if _, err := stageInstall(source, target, noValidation); err == nil {
		t.Fatal("installed without controller")
	}
	if err := validateOwned(target, source); err != nil {
		t.Fatal(err)
	}
}
