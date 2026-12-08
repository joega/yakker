package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
)

func backupFixture(t *testing.T, count int) (*updater, []string) {
	t.Helper()
	f := newUpdateFixture(t)
	source := f.u.root
	marker, err := markerSource(source)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		if _, err := stageInstall(marker.Source, f.u.target, noValidation); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(f.u.backupRoot())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if backupNamePattern.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) != count {
		t.Fatal("wrong fixture count", len(names), count)
	}
	return f.u, names
}
func assertBackupExists(t *testing.T, u *updater, name string, want bool) {
	t.Helper()
	_, err := os.Lstat(filepath.Join(u.backupRoot(), name))
	if (err == nil) != want {
		t.Fatalf("backup %s: exists=%v want %v, error %v", name, err == nil, want, err)
	}
}
func TestBackupsReportThenKeepNewestTwo(t *testing.T) {
	u, names := backupFixture(t, 5)
	before := u.backups(false)
	if !before.Available || before.Count != 5 || before.Keep != 2 || before.Removable != 3 || before.Bytes <= 0 || before.RemovableBytes <= 0 {
		t.Fatalf("summary: %+v", before)
	}
	after := u.backups(true)
	if !after.Available || after.Count != 2 || after.Removed != 3 || after.Removable != 0 || after.FreedBytes != before.RemovableBytes || after.Bytes+after.FreedBytes != before.Bytes {
		t.Fatalf("cleanup: %+v", after)
	}
	for i, name := range names {
		assertBackupExists(t, u, name, i >= 3)
	}
	if err := validateCompleteOwned(u.target, (func() string { m, _ := markerSource(u.target); return m.Source })()); err != nil {
		t.Fatal("current installation changed", err)
	}
}
func TestBackupsProtectUnfinishedRecoveryTarget(t *testing.T) {
	for _, phase := range []string{"prepared", "activated"} {
		t.Run(phase, func(t *testing.T) {
			u, names := backupFixture(t, 5)
			m, _ := markerSource(u.target)
			tx := updateTransaction{Phase: phase, Backup: filepath.Join(u.backupRoot(), names[0]), Owner: m.Source, OldVersion: "1.8.1", NewVersion: "1.9.0", OldMarker: strings.Repeat("a", 64), NewMarker: strings.Repeat("b", 64)}
			if err := u.writeState("transaction.json", tx); err != nil {
				t.Fatal(err)
			}
			s := u.backups(true)
			if s.Count != 3 || s.Protected != 1 || s.Removed != 2 {
				t.Fatalf("protection: %+v", s)
			}
			for i, name := range names {
				assertBackupExists(t, u, name, i == 0 || i >= 3)
			}
		})
	}
}
func TestBackupsKeepEverythingWhenRecoveryStateIsUncertain(t *testing.T) {
	for _, raw := range []string{"{", `{"phase":"unknown"}`, `{"phase":"complete"}`, `{"phase":"activated","backup":"/tmp/untrusted"}`} {
		u, names := backupFixture(t, 4)
		if err := os.MkdirAll(u.stateDir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(u.stateDir, "transaction.json"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		s := u.backups(true)
		if s.Removed != 0 || s.Count != 4 || s.Message == "" {
			t.Fatalf("unsafe cleanup %+v", s)
		}
		for _, name := range names {
			assertBackupExists(t, u, name, true)
		}
	}
}
func TestBackupsPreserveEditsExtraFilesLinksAndForeignOwners(t *testing.T) {
	for _, kind := range []string{"edit", "extra", "directory", "symlink", "fifo", "foreign-owner", "bad-marker", "other-plugin", "unsafe-marker"} {
		t.Run(kind, func(t *testing.T) {
			u, names := backupFixture(t, 4)
			old := filepath.Join(u.backupRoot(), names[0])
			file := filepath.Join(old, "BarWidget.qml")
			switch kind {
			case "edit":
				if err := os.WriteFile(file, []byte("keep local edits"), 0600); err != nil {
					t.Fatal(err)
				}
			case "extra":
				if err := os.WriteFile(filepath.Join(old, "notes.txt"), []byte("keep notes"), 0600); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(filepath.Join(old, "personal"), 0700); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink("/etc/passwd", filepath.Join(old, "external")); err != nil {
					t.Fatal(err)
				}
			case "fifo":
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
				if err := syscall.Mkfifo(file, 0600); err != nil {
					t.Fatal(err)
				}
			case "foreign-owner":
				m, _ := markerSource(old)
				m.Source = t.TempDir()
				if err := os.WriteFile(filepath.Join(old, ".local-source.json"), jsonBytes(t, m), 0600); err != nil {
					t.Fatal(err)
				}
			case "other-plugin":
				m, _ := markerSource(old)
				raw := jsonBytes(t, map[string]any{"id": "other.plugin", "version": "1.0.0"})
				if err := os.WriteFile(filepath.Join(old, "manifest.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
				m.Files["manifest.json"] = hashBytes(raw)
				if err := os.WriteFile(filepath.Join(old, ".local-source.json"), jsonBytes(t, m), 0600); err != nil {
					t.Fatal(err)
				}
			case "unsafe-marker":
				m, _ := markerSource(old)
				m.Files["../outside"] = strings.Repeat("a", 64)
				if err := os.WriteFile(filepath.Join(old, ".local-source.json"), jsonBytes(t, m), 0600); err != nil {
					t.Fatal(err)
				}
			case "bad-marker":
				if err := os.WriteFile(filepath.Join(old, ".local-source.json"), []byte("not json"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			s := u.backups(true)
			if s.Count != 3 || s.Preserved != 1 || s.Removed != 1 {
				t.Fatalf("preservation %+v", s)
			}
			assertBackupExists(t, u, names[0], true)
		})
	}
}
func TestBackupsDoNotFollowFolderOrCandidateSymlinks(t *testing.T) {
	t.Run("candidate", func(t *testing.T) {
		u, names := backupFixture(t, 4)
		path := filepath.Join(u.backupRoot(), names[0])
		outside := filepath.Join(t.TempDir(), "owned-backup")
		if err := os.Rename(path, outside); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, path); err != nil {
			t.Fatal(err)
		}
		s := u.backups(true)
		if s.Preserved != 1 || s.Removed != 1 {
			t.Fatalf("candidate symlink %+v", s)
		}
		if _, err := os.Stat(filepath.Join(outside, "manifest.json")); err != nil {
			t.Fatal("followed candidate symlink", err)
		}
	})
	t.Run("root", func(t *testing.T) {
		u, _ := backupFixture(t, 4)
		real := u.backupRoot() + "-real"
		if err := os.Rename(u.backupRoot(), real); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, u.backupRoot()); err != nil {
			t.Fatal(err)
		}
		s := u.backups(true)
		if s.Available || s.Removed != 0 {
			t.Fatal("accepted symlink root", s)
		}
		entries, _ := os.ReadDir(real)
		if len(entries) != 4 {
			t.Fatal("changed symlink destination")
		}
	})
}
func TestBackupCleanupRechecksChangesAfterPreview(t *testing.T) {
	u, names := backupFixture(t, 4)
	_, parent, items, err := u.scanBackups()
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	var selected backupCandidate
	for _, item := range items {
		if item.name == names[0] {
			selected = item
		}
	}
	file := filepath.Join(u.backupRoot(), selected.name, "BarWidget.qml")
	if err = os.WriteFile(file, []byte("edited after preview"), 0600); err != nil {
		t.Fatal(err)
	}
	m, _ := markerSource(u.target)
	if err = removeBackup(parent, selected, m.Source); err == nil {
		t.Fatal("removed changed backup")
	}
	raw, err := os.ReadFile(file)
	if err != nil || string(raw) != "edited after preview" {
		t.Fatal("did not restore edited backup", err)
	}
}
func TestBackupCleanupWaitsForUpdateLock(t *testing.T) {
	u, names := backupFixture(t, 4)
	lock, err := u.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	s := u.backups(true)
	if s.Available || s.Removed != 0 || s.Message == "" {
		t.Fatal("ignored updater lock", s)
	}
	for _, name := range names {
		assertBackupExists(t, u, name, true)
	}
}
func TestSuccessfulUpdatePrunesOnlyAfterCompletion(t *testing.T) {
	f := newUpdateFixture(t)
	marker, _ := markerSource(f.u.target)
	for i := 0; i < 4; i++ {
		if _, err := stageInstall(marker.Source, f.u.target, noValidation); err != nil {
			t.Fatal(err)
		}
	}
	f.check(t)
	if err := f.u.apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := f.u.backups(false)
	if s.Count != 2 || s.Removable != 0 {
		t.Fatalf("successful update did not retain newest two: %+v", s)
	}
	var tx updateTransaction
	if err := f.u.readState("transaction.json", &tx); err != nil || tx.Phase != "complete" {
		t.Fatal(tx, err)
	}
	if _, err := os.Stat(tx.Backup); err != nil {
		t.Fatal("removed fresh rollback backup", err)
	}
}
func TestBackupSummaryJSONHasBoundedStorageValues(t *testing.T) {
	u, _ := backupFixture(t, 3)
	s := u.backups(false)
	raw, err := json.Marshal(s)
	if err != nil || len(raw) > 8192 {
		t.Fatal(err)
	}
	if s.RemovableBytes > s.Bytes || s.Bytes < 0 {
		t.Fatal("invalid storage numbers", s)
	}
}

func TestBackupCleanupIgnoresOtherPluginFolders(t *testing.T) {
	u, _ := backupFixture(t, 4)
	other := filepath.Join(u.backupRoot(), "a-weather-app.weather-keep")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "notes.txt"), []byte("leave alone"), 0600); err != nil {
		t.Fatal(err)
	}
	s := u.backups(true)
	if s.Count != 2 || s.Removed != 2 {
		t.Fatal(s)
	}
	raw, err := os.ReadFile(filepath.Join(other, "notes.txt"))
	if err != nil || string(raw) != "leave alone" {
		t.Fatal("touched another plugin backup", err)
	}
}
func TestFailedUpdateDoesNotAutomaticallyPruneBackups(t *testing.T) {
	f := newUpdateFixture(t)
	marker, _ := markerSource(f.u.target)
	for i := 0; i < 4; i++ {
		if _, err := stageInstall(marker.Source, f.u.target, noValidation); err != nil {
			t.Fatal(err)
		}
	}
	f.check(t)
	f.desktop.readyError = true
	if err := f.u.apply(context.Background()); err == nil {
		t.Fatal("expected failed startup")
	}
	s := f.u.backups(false)
	if s.Count != 5 || s.Removed != 0 {
		t.Fatalf("pruned after failed update: %+v", s)
	}
}
