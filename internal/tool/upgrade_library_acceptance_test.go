package tool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func acceptanceRecordingID(s map[string]any, match func(map[string]any) bool) string {
	library, _ := s["recordings"].(map[string]any)
	rows, _ := library["recordings"].([]any)
	for _, value := range rows {
		row, _ := value.(map[string]any)
		if match(row) {
			id, _ := row["id"].(string)
			return id
		}
	}
	return ""
}

func verifyShellCaptureHold(t *testing.T, ctx context.Context, desktop *acceptanceDesktop, stationID string) {
	t.Helper()
	c := desktop.controller
	snapshot := c.snapshot()["recordings"].(map[string]any)
	if _, err := c.send(ctx, map[string]any{"action": "startRecording", "revision": snapshot["revision"], "stationId": stationID, "durationMinutes": 1}); err != nil {
		t.Fatal(err)
	}
	var id string
	waitAcceptanceBackground(t, ctx, func() bool {
		id = acceptanceRecordingID(c.snapshot(), func(row map[string]any) bool { return row["status"] == "recording" })
		return id != ""
	}, "the v1.10.0 shell-owned capture did not start")
	output, err := acceptanceCommand(ctx, desktop.root, desktop.env, filepath.Join(desktop.target, "yakker"), "update", "--apply")
	if err == nil || !strings.Contains(strings.ToLower(string(output)), "finish active recordings") || c.snapshot()["version"] != "1.10.0" {
		t.Fatalf("updater did not hold during the shell-owned capture: %v %s", err, output)
	}
	snapshot = c.snapshot()["recordings"].(map[string]any)
	if _, err := c.send(ctx, map[string]any{"action": "stopRecording", "revision": snapshot["revision"], "id": id}); err != nil {
		t.Fatal(err)
	}
	waitAcceptanceBackground(t, ctx, func() bool { return c.snapshot()["activeRecordings"] == float64(0) }, "the v1.10.0 shell-owned capture did not stop")
}

func verifyLibraryUpgradeAndRollback(t *testing.T, ctx context.Context, desktop *acceptanceDesktop, tx updateTransaction, index, stateDir, originalID string, capture *acceptanceBackground, runtimeDir string) {
	t.Helper()
	c := desktop.controller
	if capture != nil {
		if c.snapshot()["backgroundRefresh"] != "pending" {
			t.Fatal("active legacy recorder refresh was not deferred")
		}
		client := recording.Background{DataDir: filepath.Dir(index), RuntimeBase: runtimeDir}.Client()
		reply, err := client.Request(recording.Request{Action: "snapshot"})
		if err != nil || reply.ServiceDigest != "" || reply.Snapshot == nil {
			t.Fatalf("expected the actual legacy service: %+v %v", reply, err)
		}
		if _, err := client.Request(recording.Request{Action: "stopRecording", Revision: reply.Snapshot.Revision, ID: capture.id}); err != nil {
			t.Fatal(err)
		}
		binaryDigest, err := digest(filepath.Join(desktop.target, "yakker-controller"))
		if err != nil {
			t.Fatal(err)
		}
		waitAcceptanceBackground(t, ctx, func() bool {
			s := c.snapshot()
			live, err := client.Request(recording.Request{Action: "snapshot"})
			return err == nil && live.ServiceDigest == binaryDigest && s["backgroundRecording"] == "running" && s["backgroundRefresh"] == nil
		}, "the background recorder did not refresh after the capture stopped")
		if capture.requests.Load() != 1 {
			t.Fatal("idle refresh reconnected the earlier capture")
		}
	}
	if _, err := c.send(ctx, map[string]any{"action": "playRecording", "id": originalID}); err != nil {
		t.Fatal(err)
	}
	waitAcceptanceBackground(t, ctx, func() bool { s := c.snapshot(); return s["state"] == "playing" && s["recordingId"] == originalID }, "the upgraded recorder could not play legacy audio")
	clipPath := filepath.Join(desktop.root, "test-quote.opus")
	clipCommand, err := c.send(ctx, map[string]any{"action": "saveClip", "source": c.snapshot()["clipSource"], "start": 1, "end": 3, "path": clipPath})
	if err != nil {
		t.Fatal(err)
	}
	waitAcceptanceBackground(t, ctx, func() bool {
		s := c.snapshot()
		return s["clipSaveSerial"] == float64(clipCommand) && s["clipInLibrary"] == true
	}, "first clip was not saved to the upgraded Library")
	snapshot := c.snapshot()["recordings"].(map[string]any)
	bookmarkCommand, err := c.send(ctx, map[string]any{"action": "addBookmark", "revision": snapshot["revision"], "id": originalID, "bookmark": recording.Bookmark{Name: "First bookmark", Position: 2.5}})
	if err != nil {
		t.Fatal(err)
	}
	s := c.snapshot()
	if s["recordingMutationSerial"] != float64(bookmarkCommand) || s["recordingMutationOK"] != true {
		t.Fatal("first bookmark was not saved", s["recordingError"])
	}
	if _, err := c.send(ctx, map[string]any{"action": "stop"}); err != nil {
		t.Fatal(err)
	}
	var core struct{ Version int }
	acceptanceReadJSON(t, index, &core)
	if core.Version != 1 {
		t.Fatal("Library changed the version of the recorder index")
	}
	annotationPath := filepath.Join(filepath.Dir(index), "library.json")
	before, err := digest(annotationPath)
	if err != nil {
		t.Fatal(err)
	}
	clipHash, err := digest(clipPath)
	if err != nil {
		t.Fatal(err)
	}
	acceptanceMustRun(t, ctx, desktop.root, nil, "ffmpeg", "-nostdin", "-v", "error", "-xerror", "-i", clipPath, "-f", "null", "-")

	// Recreate an interrupted activation after the candidate has written
	// annotations, then exercise the actual recovery worker and v1.10.0.
	tx.Phase = "activated"
	acceptanceWrite(t, filepath.Join(stateDir, "yakker/updates/transaction.json"), mustJSON(tx), 0600)
	_, _ = acceptanceCommand(ctx, desktop.root, desktop.env, filepath.Join(desktop.target, "yakker"), "update", "--recover")
	var rolledBack UpdateStatus
	acceptanceReadJSON(t, filepath.Join(stateDir, "yakker/updates/status.json"), &rolledBack)
	if rolledBack.State != "rolled_back" || rolledBack.Installed != "1.10.0" {
		t.Fatal("post-save rollback did not complete", rolledBack)
	}
	legacy := desktop.controller
	if legacy.snapshot()["recordingReady"] != true || acceptanceRecordingID(legacy.snapshot(), func(row map[string]any) bool { return row["id"] == originalID && row["playable"] == true }) != originalID {
		t.Fatal("rolled-back Library could not read the original recording")
	}
	if _, err := legacy.send(ctx, map[string]any{"action": "playRecording", "id": originalID}); err != nil {
		t.Fatal(err)
	}
	waitAcceptanceBackground(t, ctx, func() bool { return legacy.snapshot()["state"] == "playing" }, "v1.10.0 could not play the original after rollback")
	legacy.stop()
	for path, expected := range map[string]string{annotationPath: before, clipPath: clipHash} {
		if got, err := digest(path); err != nil || got != expected {
			t.Fatal("rollback changed clip audio or annotations", path, err)
		}
	}
	reopened, err := startAcceptanceController(ctx, tx.Backup, filepath.Join(desktop.root, ".config/omarchy/shell.json"), desktop.env, desktop.logs)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.stop()
	snapshot = reopened.snapshot()["recordings"].(map[string]any)
	clips, _ := snapshot["clips"].([]any)
	if len(clips) != 1 || clips[0].(map[string]any)["sourceRecordingId"] != originalID || clips[0].(map[string]any)["playable"] != true || acceptanceRecordingID(reopened.snapshot(), func(row map[string]any) bool {
		marks, _ := row["bookmarks"].([]any)
		return row["id"] == originalID && len(marks) == 1 && marks[0].(map[string]any)["name"] == "First bookmark"
	}) != originalID {
		t.Fatal("the candidate did not recover its clip and bookmark after rollback", snapshot)
	}
	if _, err := os.Stat(clipPath); err != nil {
		t.Fatal(err)
	}
}
