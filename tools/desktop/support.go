//go:build gio

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

type supportForm struct {
	widget                   *widgetImport
	reviewedPath, reportPath string
}

// An allowlist avoids serializing error messages, arbitrary desktop settings,
// local paths, station URLs, program titles, schedules and device identifiers.
type supportReport struct {
	Version, OS, Arch                                                             string
	RecorderAvailable, LoginRecorder, ConnectionFailed, LibraryError, BackupError bool
	NativeDialogs, SplitPlayer, PlayingOrPaused                                   bool
	RewindMinutes, ActiveRecordings, CaptureLimit                                 int
}

func (p *panel) diagnosticsReport() supportReport {
	s := p.snapshot
	return supportReport{
		Version: desktopVersion, OS: runtime.GOOS, Arch: runtime.GOARCH,
		RecorderAvailable: s.Available && !p.serviceDown, LoginRecorder: p.managed, ConnectionFailed: p.serviceDown,
		LibraryError: s.Error != "" || s.LibraryError != "", BackupError: s.Metadata.Error != "",
		NativeDialogs: nativeFiles, SplitPlayer: p.remote != nil, PlayingOrPaused: p.active(),
		RewindMinutes: p.Buffer, ActiveRecordings: s.ActiveCount, CaptureLimit: s.Settings.Concurrency,
	}
}

func (r supportReport) save(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", errors.New("missing application data folder")
	}
	file, err := os.CreateTemp(dir, "yakker-diagnostics-*.json")
	if err != nil {
		return "", err
	}
	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	err = enc.Encode(r)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

func (p *panel) supportView(g C) {
	f := p.settings
	state := &f.support
	w := width(g)
	line := func(y int, bold bool, s string) { p.label(g, 24, y, w-48, 24, 13, p.fg, bold, s) }
	line(121, true, "Import stations and favorites from the 1.11 widget on this computer")
	summary := "Adds new stations and hearts only. Existing stations stay unchanged."
	if plan := state.widget; plan != nil {
		summary = fmt.Sprintf("%d new stations   ·   %d new favorites   ·   %d skipped", len(plan.stations), len(plan.favorites), plan.skipped)
	}
	line(147, false, summary)
	p.chip(g, "reviewWidget", "Review stations", 24, 177, 150, false, func() {
		state.widget = nil
		dir, err := os.UserConfigDir()
		if err == nil {
			state.widget, err = p.reviewWidget(dir)
		}
		p.check(err)
	})
	if plan := state.widget; plan != nil && len(plan.stations)+len(plan.favorites) > 0 {
		p.chip(g, "applyWidget", "Confirm import", 184, 177, 150, true, func() {
			dir, err := os.UserConfigDir()
			if err == nil {
				err = p.importWidget(dir, plan)
			}
			state.widget = nil
			p.check(err)
			if err == nil {
				p.status = "Stations and favorites imported"
			}
		})
	}
	line(225, true, "Import a 1.11 metadata export into an empty library")
	line(249, false, "Shares audio and replaces storage settings. Check 1.11 before enabling schedules.")
	p.field(g, &f.backup, 24, 278, w-158, "Absolute path to exported JSON")
	if nativeFiles {
		p.chip(g, "pickWidgetExport", "Open…", w-122, 280, 98, false, func() { p.browse("open", "Choose 1.11 metadata export", &f.backup) })
	}
	p.chip(g, "reviewLibrary", "Review library", 24, 328, 150, false, func() { p.migrateLibrary(false) })
	if v := f.preview; v != nil && state.reviewedPath == f.backup.Text() {
		p.chip(g, "importLibrary", "Confirm import", 184, 328, 150, true, func() { p.migrateLibrary(true) })
		line(367, false, fmt.Sprintf("%d schedules, %d recordings, %d clips, %d bookmarks, %d missing files", v.Schedules, v.Recordings, v.Clips, v.Bookmarks, v.UnavailableAudio))
	}
	r := p.diagnosticsReport()
	health := "Ready"
	switch {
	case r.ConnectionFailed:
		health = "Disconnected"
	case !r.RecorderAvailable || r.LibraryError:
		health = "Unavailable"
	case r.BackupError:
		health = "Backup error"
	}
	line(402, true, fmt.Sprintf("Diagnostics   ·   %s/%s   ·   Recorder: %s", r.OS, r.Arch, health))
	line(428, false, "Saved locally. Excludes paths, station details, device names and logs.")
	p.chip(g, "refreshDiagnostics", "Refresh", 24, 462, 100, false, func() { p.check(p.refresh()) })
	p.chip(g, "saveDiagnostics", "Save report", 134, 462, 126, false, func() {
		path, err := p.diagnosticsReport().save(p.dataDir)
		p.check(err)
		if err == nil {
			state.reportPath = path
			p.status = "Saved " + path
		}
	})
	if state.reportPath != "" {
		p.chip(g, "showDiagnostics", "Show in folder", 270, 462, 150, false, func() { p.reveal(state.reportPath) })
	}
}
