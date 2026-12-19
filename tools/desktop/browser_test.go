//go:build gio && !yakker_portable

package main

import (
	"slices"
	"testing"
	"time"
)

func TestStationBrowserSearchAndSelection(t *testing.T) {
	p := testPanel(t)
	p.r.stations = []station{{ID: "wbz-fm", Name: "98.5 The Sports Hub"}, {ID: "weei-fm", Name: "WEEI 93.7"}, {ID: "local", Name: "My radio"}}
	p.ids = identities()
	p.Favorites = map[string]bool{"weei-fm": true}
	p.Details = map[string]stationDetails{"local": {City: "Kingston", Country: "Canada"}}
	if got := p.matchStations(" UNITED   Boston "); !slices.Equal(got, []int{1, 0}) {
		t.Fatal(got)
	}
	if got := p.matchStations("CANADA radio"); !slices.Equal(got, []int{2}) {
		t.Fatal(got)
	}
	p.category = "Sports"
	p.starsOnly = true
	if got := p.matchStations(""); !slices.Equal(got, []int{1}) {
		t.Fatal(got)
	}
	p.chooseStation(1)
	p.expanded = true
	p.openCapture()
	p.chooseStation(0)
	if p.r.current.ID != "weei-fm" || p.rule.station.ID != "wbz-fm" || p.active() {
		t.Fatal("chooser changed playback")
	}
}

func TestCustomStationDetailsAndSleep(t *testing.T) {
	p := testPanel(t)
	p.dataDir = t.TempDir()
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	p.openSettings()
	f := p.settings
	f.loadStation(station{Name: "My station", StreamURL: "https://example.com/live"}, stationDetails{"Boston", "USA", "file:///wrong"})
	if p.customStation(false) == nil {
		t.Fatal("accepted invalid website")
	}
	f.website.SetText("https://example.com")
	if err := p.customStation(false); err != nil {
		t.Fatal(err)
	}
	q := testPanel(t)
	q.dataDir = p.dataDir
	if err := q.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	if len(q.Custom) != 1 || q.stationSubtitle(q.Custom[0].ID) != "Boston · USA" {
		t.Fatal(q.Details)
	}
	q.customSleep("241")
	if !q.sleepUntil.IsZero() {
		t.Fatal("invalid timer")
	}
	q.customSleep("17")
	if time.Until(q.sleepUntil) < 16*time.Minute {
		t.Fatal("timer not armed")
	}
	q.sleepUntil = time.Now().Add(-time.Second)
	q.checkSleep()
	if q.sleepDeadline.Load() != 0 || !q.sleepUntil.IsZero() {
		t.Fatal("timer did not clear")
	}
}
