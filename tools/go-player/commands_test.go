package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

func TestScheduleDraft(t *testing.T) {
	r := recorder{stations: []station{{"wbur", "WBUR", "https://example.org/live"}}}
	s, err := r.draft(strings.Fields("weekly wbur mon,wed 23:50 00:20 America/New_York 15 90 Late show"))
	if err != nil {
		t.Fatal(err)
	}
	next, err := recording.PreviewSchedule(s, time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
	if err != nil || next.Label != "Late show" || next.NextCaptureStart != "2026-01-05T23:49:45-05:00" || next.NextCaptureEnd != "2026-01-06T00:21:30-05:00" {
		t.Fatal(next, err)
	}
	for _, line := range []string{"weekly wbur mon,mon 12:00 13:00 UTC", "once wbur 2026-01-01 12:00 13:00 UTC 601 1", "weekly unknown sun 12:00 13:00 UTC"} {
		draft, err := r.draft(strings.Fields(line))
		if err == nil {
			_, err = recording.PreviewSchedule(draft, time.Now())
		}
		if err == nil {
			t.Fatal("accepted", line)
		}
	}
}

func TestRecorderClientDoesNotStartScheduler(t *testing.T) {
	base := t.TempDir()
	r, err := openRecorder(t.Context(), base, nil, station{}, false, true)
	if !recording.BackgroundSupported() {
		if !errors.Is(err, recording.ErrServiceUnsupported) {
			t.Fatalf("expected unsupported client, got %v", err)
		}
		if _, err := openRecorder(t.Context(), base, nil, station{}, true, false); !errors.Is(err, recording.ErrServiceUnsupported) {
			t.Fatalf("expected unsupported server, got %v", err)
		}
	} else if err != nil || r.manager != nil || r.backend != recording.NewServiceClient(filepath.Join(base, "yakker-go")) {
		t.Fatal("unexpected recorder client", r, err)
	}
	if files, err := os.ReadDir(base); err != nil || len(files) != 0 {
		t.Fatal("unexpected library writes", files, err)
	}
}
