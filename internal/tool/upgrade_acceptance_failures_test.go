package tool

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func acceptancePausedWorker(t *testing.T, ctx context.Context, desktop *acceptanceDesktop, state string, gate *acceptanceGate, marker []byte, scenario string) ([]byte, error, map[string]any) {
	t.Helper()
	cmd := exec.CommandContext(ctx, filepath.Join(desktop.target, "yakker"), "update", "--apply")
	cmd.Dir, cmd.Env, cmd.WaitDelay = desktop.root, desktop.env, time.Second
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
		gate.resume()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("paused fixture worker did not exit")
		}
	})
	select {
	case <-gate.reached:
	case <-done:
		t.Fatalf("worker exited before pause: %v %s", waitErr, output.Bytes())
	case <-time.After(20 * time.Second):
		t.Fatal("worker did not reach isolated pause boundary")
	}
	result := map[string]any{}
	if scenario == "duplicate-worker-retry" {
		raw, err := acceptanceCommand(ctx, desktop.root, desktop.env, filepath.Join(desktop.target, "yakker"), "update", "--apply")
		if err == nil || !strings.Contains(string(raw), "worker busy") {
			t.Fatalf("second worker was not refused: %v %s", err, raw)
		}
		result["duplicateWorkerRejected"] = true
	} else {
		if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("interrupted worker did not exit")
		}
		exit, ok := waitErr.(*exec.ExitError)
		if !ok {
			t.Fatal("expected killed updater", waitErr)
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
			t.Fatal("worker was not killed", waitErr)
		}
		result["workerKilledWithSIGKILL"] = true
		result["interruptionBoundary"] = scenario
	}
	actual, err := os.ReadFile(filepath.Join(desktop.target, ".local-source.json"))
	if err != nil || !bytes.Equal(actual, marker) {
		t.Fatal("early failure changed installed runtime", err)
	}
	if _, err = os.Stat(filepath.Join(state, "yakker/updates/transaction.json")); !os.IsNotExist(err) {
		t.Fatal("early failure wrote replacement journal", err)
	}
	result["originalRuntimeUntouchedBeforeRetry"] = true
	gate.resume()
	if scenario == "duplicate-worker-retry" {
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			t.Fatal("original worker did not finish after duplicate rejection")
		}
		return output.Bytes(), waitErr, result
	}
	acceptanceMustRun(t, ctx, desktop.root, desktop.env, filepath.Join(desktop.target, "yakker"), "update", "--check")
	raw, err := acceptanceCommand(ctx, desktop.root, desktop.env, filepath.Join(desktop.target, "yakker"), "update", "--apply")
	return raw, err, result
}

func acceptanceJournalRecovery(t *testing.T, ctx context.Context, desktop *acceptanceDesktop, state, archives string, pin ReleasePin, marker []byte, preserved map[string]string, originalIndex map[string]any, index, backups, owner, scenario string) map[string]any {
	t.Helper()
	// Exercise the current compiled recovery helper against a legitimate legacy
	// install. --recover resolves the managed target independently of its bundle.
	helperRoot := filepath.Join(desktop.root, "recovery-helper")
	if err := os.Mkdir(helperRoot, 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(archives, archiveName(pin.Tag, runtime.GOARCH)))
	if err != nil {
		t.Fatal(err)
	}
	if err = extractUpdate(raw, helperRoot); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(helperRoot, "yakker/yakker")
	journal := filepath.Join(state, "yakker/updates/transaction.json")
	transaction := updateTransaction{Phase: "prepared", Owner: owner, OldVersion: "1.9.0", NewVersion: desktop.version, OldMarker: metadataDigestForAcceptance(marker), NewMarker: strings.Repeat("a", 64), Backup: filepath.Join(backups, "io.github.joega.yakker-20300101-000000.000000000")}
	journalRaw := mustJSON(transaction)
	if scenario == "malformed-journal-recovery" {
		journalRaw = []byte("{interrupted journal\n")
	}
	acceptanceWrite(t, journal, journalRaw, 0600)
	_, recoverErr := acceptanceCommand(ctx, desktop.root, desktop.env, helper, "update", "--recover")
	if recoverErr == nil {
		t.Fatal("expected recovery notice/error from isolated helper")
	}
	after, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]any{"from": "1.9.0", "to": desktop.version, "currentCompiledHelperUsed": true}
	if scenario == "prepared-journal-recovery" {
		var recovered updateTransaction
		if json.Unmarshal(after, &recovered) != nil || recovered.Phase != "rolled_back" {
			t.Fatal("prepared journal was not recovered", string(after))
		}
		result["preparedTransactionRecovered"] = true
	} else {
		if !bytes.Equal(after, journalRaw) {
			t.Fatal("malformed journal was overwritten")
		}
		result["malformedJournalPreserved"] = true
	}
	current, err := os.ReadFile(filepath.Join(desktop.target, ".local-source.json"))
	if err != nil || !bytes.Equal(current, marker) {
		t.Fatal("recovery changed original runtime")
	}
	if err = validateCompleteOwned(desktop.target, owner); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(backups)
	if err != nil || len(entries) != 3 {
		t.Fatal("recovery removed backups", err, len(entries))
	}
	for path, hash := range preserved {
		if actual, e := digest(path); e != nil || actual != hash {
			t.Fatal("recovery changed user fixture", path, e)
		}
	}
	var finalIndex map[string]any
	acceptanceReadJSON(t, index, &finalIndex)
	for _, key := range []string{"version", "settings", "schedules", "recordings", "seen", "ruleFrom"} {
		if !bytes.Equal(mustJSON(originalIndex[key]), mustJSON(finalIndex[key])) {
			t.Fatal("recovery changed recording metadata", key)
		}
	}
	desktop.mu.Lock()
	final := desktop.controller.snapshot()
	desktop.mu.Unlock()
	if final["ready"] != true || final["version"] != "1.9.0" || final["wanted"] != false || final["volume"] != float64(42) || final["muted"] != true {
		t.Fatal("legacy controller not preserved", final)
	}
	result["passed"], result["backups"], result["preferencesAndRecordingsPreserved"] = true, 3, true
	return result
}

func metadataDigestForAcceptance(raw []byte) string {
	// Use the same raw-byte digest represented by the production transaction.
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}
