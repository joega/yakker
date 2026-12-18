//go:build gio

package main

import (
	"fmt"

	"github.com/joega/yakker/internal/recording"
)

type notice struct{ title, body string }

func updates(last, next recording.Snapshot, prefs preferences) []notice {
	if prefs.Quiet {
		return nil
	}
	old := make(map[string]string, len(last.Recordings))
	for _, r := range last.Recordings {
		old[r.ID] = r.Status
	}
	var msgs []notice
	for _, r := range next.Recordings {
		if old[r.ID] == r.Status {
			continue
		}
		title := ""
		switch r.Status {
		case "recording":
			if prefs.AnnounceStarts {
				title = "Recording started"
			}
		case "complete":
			title = "Recording finished"
		case "partial":
			if old[r.ID] != "missing" {
				title = "Partial recording saved"
			}
		case "missed":
			title = "Recording missed"
		case "error":
			title = "Recording failed"
		}
		if title != "" {
			body := r.Label
			if r.Reason != "" {
				body += " · " + r.Reason
			}
			msgs = append(msgs, notice{title, body})
		}
	}
	if next.Error != "" && last.Error != next.Error {
		msgs = append(msgs, notice{"Recordings need attention", next.Error})
	}
	if len(msgs) > 5 {
		msgs = append(msgs[:4], notice{"More recording updates", fmt.Sprintf("%d additional updates in Recordings", len(msgs)-4)})
	}
	return msgs
}
