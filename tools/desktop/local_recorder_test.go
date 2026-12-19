package main

import (
	"github.com/joega/yakker/internal/recording"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalSleepPreference(t *testing.T) {
	requireRecorder(t)
	base := t.TempDir()
	for _, want := range []bool{false, true, false} {
		r, managed, err := desktopRecorder(t.Context(), base, nil, station{})
		if err != nil || managed {
			t.Fatal(managed, err)
		}
		if r.manager.Snapshot().SleepProtectionEnabled != want {
			r.close()
			t.Fatalf("wanted %v after reopen", want)
		}
		_, err = r.backend.Request(recording.Request{Action: "recordingSleepProtection", Enabled: !want})
		if closeErr := r.close(); err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
	}
	r, _, err := desktopRecorder(t.Context(), base, nil, station{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	path := filepath.Join(base, "yakker-go", "background", "preferences.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = r.backend.Request(recording.Request{Action: "recordingSleepProtection"}); err == nil || !r.manager.Snapshot().SleepProtectionEnabled {
		t.Fatal("accepted change after failed read")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "{" {
		t.Fatal("damaged preference overwritten", err)
	}
}
