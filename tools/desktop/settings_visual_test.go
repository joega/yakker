//go:build gio

package main

import (
	"image"
	"testing"

	gioinput "gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func TestSettingsNavigationAndDuration(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.dataDir = t.TempDir()
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	p.th = material.NewTheme()
	p.fonts.init(p.th)
	p.buttons = make(map[string]*widget.Clickable)
	p.icons = make(map[iconKey]*widget.Icon)
	p.openSettings()
	var router gioinput.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		// Smallest full window, sidebar removed, at fractional scaling.
		g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}, Constraints: layout.Exact(image.Pt(854, 890))}
		p.settingsView(g)
		router.Frame(&ops)
		if p.action != nil {
			fn := p.action
			p.action = nil
			fn()
		}
	}
	frame()
	activate := func(id string) {
		t.Helper()
		if p.buttons[id] == nil {
			t.Fatalf("missing control %s", id)
		}
		p.buttons[id].Click()
		frame()
		if p.settings != nil {
			frame()
		}
	}
	p.releases.load(p.dataDir, "Yakker")
	p.releases.Preview = true
	p.releases.Available = "999.0.0-rc.1"
	activate("releases")
	activate("dismissUpdate")
	var saved releaseChecks
	saved.load(p.dataDir, "Yakker")
	if saved.alert() || saved.Dismissed != "999.0.0-rc.1" || saved.Daily {
		t.Fatal("dismissal must only silence this version", saved)
	}
	p.releases.busy = true
	frame()
	p.releases.busy = false
	frame()
	activate("channelStable")
	activate("frequencyDaily")
	if p.settings.page != "Updates" || p.releases.Preview || !p.releases.Daily {
		t.Fatal("updates navigation")
	}
	activate("frequencyManual")
	activate("pageListening")
	p.settings.minutes.SetText("125")
	for _, page := range []string{"Storage", "Stations", "Backups", "Support", "Listening"} {
		p.confirm = "previous action"
		activate("page" + page)
		if p.settings.page != page || p.confirm != "" {
			t.Fatal("settings navigation failed", page)
		}
	}
	prev := p.Listening
	p.Listening = nil
	activate("saveMinutes")
	if p.Minutes != 60 || p.recordMinutes != 60 || p.status == "" {
		t.Fatal("failed save changed recording length")
	}
	p.Listening = prev
	activate("saveMinutes")
	if p.Minutes != 125 || p.recordMinutes != 125 {
		t.Fatal("lost draft after switching tabs", p.status)
	}
	activate("settingsDone")
	if p.settings != nil {
		t.Fatal("Done left settings open")
	}
}
