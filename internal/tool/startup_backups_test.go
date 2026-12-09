package tool

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

type startupDesktop struct {
	updateDesktop
	version string
	ready   bool
}

func (d *startupDesktop) Ready(_ context.Context, version string, _ bool) error {
	if !d.ready || d.version != version {
		return errors.New("installed controller has not started")
	}
	return nil
}

// Simulate a legacy updater: stage the new files and journal the exchange, but
// never call the newer updater's post-install backup maintenance.
func legacyStartupFixture(t *testing.T) (*updater, *startupDesktop, updateTransaction, []string) {
	t.Helper()
	source, target := installFixture(t)
	setVersion := func(version string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(source, "manifest.json"), jsonBytes(t, map[string]string{"id": "io.github.joega.yakker", "version": version}), 0600); err != nil {
			t.Fatal(err)
		}
	}
	setVersion("1.9.0")
	for i := 0; i < 5; i++ {
		if _, err := stageInstall(source, target, noValidation); err != nil {
			t.Fatal(err)
		}
	}
	old, err := digest(filepath.Join(target, ".local-source.json"))
	if err != nil {
		t.Fatal(err)
	}
	setVersion("1.9.2")
	backup, err := stageInstall(source, target, noValidation)
	if err != nil {
		t.Fatal(err)
	}
	newMarker, err := digest(filepath.Join(target, ".local-source.json"))
	if err != nil {
		t.Fatal(err)
	}
	desktop := &startupDesktop{version: "1.9.2"}
	u := &updater{root: target, target: target, stateDir: filepath.Join(t.TempDir(), "updates"), now: time.Now, desktop: desktop}
	tx := updateTransaction{Phase: "activated", Backup: backup, Owner: source, OldVersion: "1.9.0", NewVersion: "1.9.2", OldMarker: old, NewMarker: newMarker}
	if err := u.writeState("transaction.json", tx); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(u.backupRoot())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	if len(names) != 5 {
		t.Fatal("expected five unpruned legacy backups", names)
	}
	return u, desktop, tx, names
}

func TestStartupRetentionAfterLegacyUpgradeWaitsForWorkerAndNewController(t *testing.T) {
	u, desktop, tx, names := legacyStartupFixture(t)
	lock, err := u.lock()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Close() })
	for _, phase := range []string{"activated", "complete"} {
		tx.Phase = phase
		if err := u.writeState("transaction.json", tx); err != nil {
			t.Fatal(err)
		}
		result := u.startupBackups(context.Background())
		if !result.Retry || result.Removed != 0 {
			t.Fatal("startup cleanup raced the legacy updater", result)
		}
		for _, name := range names {
			assertBackupExists(t, u, name, true)
		}
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	for _, runningVersion := range []string{"", "1.9.0"} {
		desktop.version, desktop.ready = runningVersion, runningVersion != ""
		result := u.startupBackups(context.Background())
		if !result.Retry || result.Removed != 0 {
			t.Fatal("cleanup ran before the new controller was ready", result)
		}
		for _, name := range names {
			assertBackupExists(t, u, name, true)
		}
	}
	desktop.version, desktop.ready = "1.9.2", true
	journal, _ := os.ReadFile(filepath.Join(u.stateDir, "transaction.json"))
	result := u.startupBackups(context.Background())
	if result.Retry || !result.Available || result.Count != 2 || result.Removed != 3 {
		t.Fatal("new helper did not finish legacy-upgrade retention", result)
	}
	for i, name := range names {
		assertBackupExists(t, u, name, i >= len(names)-2)
	}
	assertBackupExists(t, u, filepath.Base(tx.Backup), true)
	if err := validateCompleteOwned(u.target, tx.Owner); err != nil {
		t.Fatal("cleanup changed the installed app", err)
	}
	after, _ := os.ReadFile(filepath.Join(u.stateDir, "transaction.json"))
	if string(after) != string(journal) {
		t.Fatal("startup cleanup rewrote the legacy transaction")
	}
	if again := u.startupBackups(context.Background()); again.Removed != 0 || again.Count != 2 {
		t.Fatal("startup cleanup was not idempotent", again)
	}
}

func TestStartupRetentionPreservesUnfinishedFailedOrUncertainInstalls(t *testing.T) {
	for _, state := range []string{"prepared", "activated", "rolled_back", "malformed", "mismatched-marker", "edited-install", "extra-install", "development"} {
		t.Run(state, func(t *testing.T) {
			u, desktop, tx, names := legacyStartupFixture(t)
			desktop.ready = true
			tx.Phase = "complete"
			switch state {
			case "prepared", "activated", "rolled_back":
				tx.Phase = state
			case "mismatched-marker":
				tx.NewMarker = tx.OldMarker
			case "edited-install", "extra-install":
				name := "BarWidget.qml"
				if state == "extra-install" {
					name = "personal-notes.txt"
				}
				if err := os.WriteFile(filepath.Join(u.target, name), []byte("keep local changes"), 0600); err != nil {
					t.Fatal(err)
				}
			case "development":
				u.root = tx.Owner
			}
			if err := u.writeState("transaction.json", tx); err != nil {
				t.Fatal(err)
			}
			if state == "malformed" {
				if err := os.WriteFile(filepath.Join(u.stateDir, "transaction.json"), []byte("{"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			result := u.startupBackups(context.Background())
			if result.Retry || result.Removed != 0 || result.Message == "" {
				t.Fatal("unsafe startup cleanup or endless retry", result)
			}
			for _, name := range names {
				assertBackupExists(t, u, name, true)
			}
		})
	}
}

func TestStartupRetentionPreservesEditedBackups(t *testing.T) {
	u, desktop, tx, names := legacyStartupFixture(t)
	desktop.ready, tx.Phase = true, "complete"
	if err := u.writeState("transaction.json", tx); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(u.backupRoot(), names[0], "personal-notes.txt")
	if err := os.WriteFile(file, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	result := u.startupBackups(context.Background())
	if result.Count != 3 || result.Preserved != 1 || result.Removed != 2 {
		t.Fatal(result)
	}
	if raw, err := os.ReadFile(file); err != nil || string(raw) != "preserve" {
		t.Fatal("startup cleanup removed local backup contents", err)
	}
}

func TestStartupRetentionAfterVerifiedManualInstall(t *testing.T) {
	for _, journal := range []string{"absent", "older-complete"} {
		t.Run(journal, func(t *testing.T) {
			u, desktop, tx, _ := legacyStartupFixture(t)
			desktop.ready = true
			if journal == "absent" {
				if err := os.Remove(filepath.Join(u.stateDir, "transaction.json")); err != nil {
					t.Fatal(err)
				}
			} else {
				tx.Phase, tx.NewVersion = "complete", "1.9.1"
				if err := u.writeState("transaction.json", tx); err != nil {
					t.Fatal(err)
				}
			}
			if result := u.startupBackups(context.Background()); !result.Available || result.Removed != 3 || result.Count != 2 {
				t.Fatal("ready manual installation did not receive startup retention", result)
			}
		})
	}
}
