package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func supportFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "runtime"))
	t.Setenv("PATH", root)
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte(`{"id":"io.github.joega.yakker","version":"1.10.0"}`), 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSupportRedactsBackgroundUnitDiagnostics(t *testing.T) {
	root := supportFixture(t)
	prefs := filepath.Join(root, "data/yakker/background/preferences.json")
	if err := os.MkdirAll(filepath.Dir(prefs), 0700); err != nil {
		t.Fatal(err)
	}
	manager := filepath.Join(root, "systemctl")
	private := "https://tester:private-unit-credential@example.invalid/stream"
	for _, test := range []struct {
		name, health, active, result, prefs, report string
	}{
		{"stopped", "stopped", "inactive", "success", `{"enabled":true,"protocol":1}`, "Service stopped"},
		{"failed", "failed", "failed", "exit-code", `{"enabled":true,"protocol":1}`, "Service failed"},
		{"start limit", "failed", "failed", "start-limit-hit", `{"enabled":true,"protocol":1}`, "Service failed"},
		{"starting", "starting", "activating", "signal", `{"enabled":true,"protocol":1}`, "Service starting"},
		{"mismatch", "incompatible", "active", "success", `{"enabled":true,"protocol":999}`, "Incompatible recorder version"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(prefs, []byte(test.prefs), 0600); err != nil {
				t.Fatal(err)
			}
			script := "#!/bin/sh\nprintf '%s\\n' 'LoadState=loaded' 'ActiveState=" + test.active +
				"' 'Result=" + test.result + "' 'Ignored=" + private + "'\nprintf '%s\\n' '" + private + "' >&2\n"
			if err := os.WriteFile(manager, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			var preview bytes.Buffer
			if err := Support(t.Context(), root, []string{"--preview"}, strings.NewReader(`{"controllerReady":true}`), &preview); err != nil {
				t.Fatal(err)
			}
			var response struct {
				Snapshot supportSnapshot
				Report   string
			}
			if err := json.Unmarshal(preview.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.Snapshot.Background != test.health || !strings.Contains(response.Report, "Background recording: "+test.report) {
				t.Fatalf("incorrect background diagnosis: %+v", response)
			}
			next := filepath.Join(t.TempDir(), "report.txt")
			req := jsonBytes(t, map[string]any{"path": next, "snapshot": response.Snapshot})
			if err := Support(t.Context(), root, []string{"--save"}, bytes.NewReader(req), &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			saved, err := os.ReadFile(next)
			if err != nil || string(saved) != response.Report || strings.Contains(preview.String(), "private-unit-credential") || strings.Contains(string(saved), private) {
				t.Fatal("support export did not preserve redaction and the preview", err)
			}
		})
	}
}

func TestSupportActionsForMissingDependenciesAndFailedRecovery(t *testing.T) {
	root := supportFixture(t)
	secret := "https://user:private-password@example.invalid/secret?token=query-secret"
	const privateFolder = "private-recording-folder"
	state := filepath.Join(root, "state/yakker/updates")
	if err := os.MkdirAll(state, 0700); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(state, "transaction.json")
	if err := os.WriteFile(journal, []byte(secret), 0600); err != nil {
		t.Fatal(err)
	}
	req := supportInput{ControllerReady: true, Playback: "error", Recorder: "index",
		Folder: filepath.Join(root, privateFolder), Update: "failed", RecentFailure: "playback"}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := Support(context.Background(), root, []string{"--preview"}, bytes.NewReader(data), &output); err != nil {
		t.Fatal(err)
	}
	var preview struct {
		Snapshot supportSnapshot
		Report   string
	}
	if err := json.Unmarshal(output.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"Install mpv", "FFmpeg with libopus", "try another station", "Mount or create", "Preview a known-good backup", "Preserve the plugin backups"} {
		if !strings.Contains(preview.Report, action) {
			t.Errorf("missing guidance %q in %s", action, preview.Report)
		}
	}
	for _, prohibited := range []string{secret, "private-password", "query-secret", privateFolder, root} {
		if strings.Contains(output.String(), prohibited) {
			t.Errorf("preview included a private value")
		}
	}
	unchanged, err := os.ReadFile(journal)
	if err != nil || string(unchanged) != secret {
		t.Fatal("diagnostics modified the recovery journal")
	}

	destination := filepath.Join(root, "support.txt")
	save := func(path string, snapshot supportSnapshot) error {
		data, err := json.Marshal(map[string]any{"path": path, "snapshot": snapshot})
		if err != nil {
			t.Fatal(err)
		}
		return Support(context.Background(), root, []string{"--save"}, bytes.NewReader(data), &output)
	}
	if err := save(destination, preview.Snapshot); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(destination)
	if err != nil || string(raw) != preview.Report {
		t.Fatal("saved report differs from preview")
	}
	info, err := os.Stat(destination)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("report is not private")
	}
	if err := save(destination, preview.Snapshot); err == nil {
		t.Fatal("report overwrote an existing file")
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(journal, link); err != nil {
		t.Fatal(err)
	}
	if err := save(link, preview.Snapshot); err == nil {
		t.Fatal("report followed an existing symlink")
	}
}

func TestSupportRejectsUnrecognizedSnapshotTextAndOversizedInput(t *testing.T) {
	root := supportFixture(t)
	const private = "https://user:pass@example.invalid/sensitive?token=query#private"
	req := supportInput{
		ControllerReady: true, Playback: private, Recorder: private, Update: private, RecentFailure: private,
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := Support(context.Background(), root, []string{"--preview"}, bytes.NewReader(data), &output); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), private) || strings.Contains(output.String(), "sensitive") {
		t.Fatal("preview leaked unrecognized values")
	}
	snapshot := supportSnapshot{Version: private, Controller: private, Playback: private, Player: private,
		Encoder: private, Recorder: private, Background: private, Storage: private, Update: private, Recovery: private, Recent: private}
	_, report := renderSupport(&snapshot)
	if strings.Contains(report, "sensitive") {
		t.Fatal("renderer leaked unrecognized values")
	}
	output.Reset()
	err = Support(context.Background(), root, []string{"--preview"}, strings.NewReader(strings.Repeat("x", supportInputLimit+1)), &output)
	if err == nil || output.Len() != 0 {
		t.Fatal("oversized data was accepted")
	}
}
