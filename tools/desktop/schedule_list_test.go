//go:build gio

package main

import (
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func TestScheduleHelp(t *testing.T) {
	for code, want := range map[string]string{
		"idle": "", "ready": "", "cap": "Storage", "space": "Storage", "folder": "Storage",
		"history": "Recordings", "busy": "Recordings", "attention": "Support", "tools": "Support",
		"updating": "", "index": "Backups", "unavailable": "Retry",
	} {
		if text, got := scheduleReadiness(code); got != want || text == "" {
			t.Errorf("%s: %q %q", code, text, got)
		}
	}
	for reason, want := range map[string]string{
		"library storage cap reached":                                "Storage",
		"scheduled interval elapsed while plugin was unavailable":    "Storage",
		"start time does not exist because of a timezone transition": "Edit rule",
		"simultaneous recording limit reached":                       "Edit rule",
		"unknown reason":                                             "Details",
	} {
		if text, got := missedGuidance(reason); got != want || text == "" {
			t.Errorf("%s: %q %q", reason, text, got)
		}
	}
}

func TestLatestAttemptsHidesOldMisses(t *testing.T) {
	rows := []recording.Recording{
		{ScheduleID: "first", Status: "complete"},
		{ScheduleID: "second", Status: "missed"},
		{ScheduleID: "first", Status: "missed"},
		{ScheduleID: "second", Status: "complete"},
		{Status: "missed"},
	}
	got := latestAttempts(rows)
	if len(got) != 2 || got["first"] != &rows[0] || got["second"] != &rows[1] {
		t.Fatal(got)
	}
}
