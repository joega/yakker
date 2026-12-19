//go:build gio

package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/joega/yakker/internal/recording"
)

const maxPreferencesBytes = 4 << 20

// Mac alerts require explicit system permission. Other desktops use the
// existing quiet preference and their notification server's own settings.
var alertsActive = func(p *panel) bool { return !p.Quiet }
var toggleAlerts = func(p *panel) {
	p.Quiet = !p.Quiet
	if err := p.savePreferences(); err != nil {
		p.Quiet = !p.Quiet
		p.check(err)
	}
}

type stationDetails struct{ City, Country, Website string }
type preferences struct {
	platformPreferences
	Quiet, AnnounceStarts bool
	Compact               bool `json:",omitempty"`
	Favorites             map[string]bool
	Custom                []station
	Details               map[string]stationDetails `json:",omitempty"`
	Buffer, Minutes       int
}

func (p *panel) loadPreferences() error {
	p.preferences = preferences{Favorites: map[string]bool{}, Buffer: 30, Minutes: 60}
	// First launch has no file. Apply the same defaults to the session
	// that we display in Settings before the first tune.
	p.nextBuffer, p.recordMinutes = p.Buffer, p.Minutes
	if p.playbackOnly() {
		return nil
	}
	b, err := recording.ReadPrivateFile(filepath.Join(p.dataDir, "desktop.json"), maxPreferencesBytes)
	if errors.Is(err, os.ErrNotExist) {
		p.restoreListening()
		return nil
	}
	if err != nil {
		return err
	}
	var prefs *preferences
	if err = json.Unmarshal(b, &prefs); err != nil || prefs == nil {
		return errUnreadablePreferences
	}
	if prefs.Favorites == nil {
		prefs.Favorites = map[string]bool{}
	}
	if !slices.Contains([]int{-1, 5, 15, 30}, prefs.Buffer) {
		prefs.Buffer = 30
	}
	if prefs.Minutes < 1 || prefs.Minutes > 720 {
		prefs.Minutes = 60
	}
	p.preferences = *prefs
	p.recordMinutes = p.Minutes
	p.nextBuffer = p.Buffer
	p.r.stations = append(p.r.stations, p.Custom...)
	p.restoreListening()
	return nil
}

var errUnreadablePreferences = errors.New("cannot save settings. Repair or move desktop.json and restart Yakker")

func (p *panel) savePreferences() error {
	return p.savePreferencesFor(p.r.current.ID)
}

func (p *panel) savePreferencesFor(stationID string) error {
	if p.playbackOnly() {
		return nil
	}
	if p.Listening == nil {
		return errUnreadablePreferences
	}
	next := p.preferences
	next.platformPreferences = p.listeningState()
	next.Listening.Station = stationID
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if len(data)+1 > maxPreferencesBytes {
		return errors.New("desktop settings exceed the size limit")
	}
	if p.remote != nil {
		if err = p.control("preferences", string(data), strconv.FormatUint(p.widgetRevision, 10)); err != nil {
			return err
		}
	} else if err = recording.ReplacePrivateFile(filepath.Join(p.dataDir, "desktop.json"), append(data, '\n')); err != nil {
		return err
	}
	p.platformPreferences = next.platformPreferences
	return nil
}
func (p *panel) toggleFavorite(id string) {
	p.Favorites[id] = !p.Favorites[id]
	if err := p.savePreferences(); err != nil {
		p.Favorites[id] = !p.Favorites[id]
		p.check(err)
	}
}
func (p *panel) selectStation(i int) {
	if p.remote != nil {
		p.check(p.control("select", fmt.Sprint(i)))
		return
	}
	if p.Buffer != 0 {
		p.nextBuffer = p.Buffer
	}
	if !p.active() {
		p.index = i
		p.r.current = p.r.stations[i]
		p.status = ""
		return
	}
	p.check(p.tune(i))
}

type settingsForm struct {
	storage                                                 recording.Settings
	previewPath, previewID                                  string
	support                                                 supportForm
	city, country, website, sleep                           widget.Editor
	page, editing                                           string
	folder, cap, reserve, slots, minutes, name, url, backup widget.Editor
	list                                                    widget.List
	preview                                                 *recording.MetadataRestorePreview
}

func (p *panel) openSettings() {
	s := p.snapshot.Settings
	p.settings = &settingsForm{storage: s, page: "Listening", city: input(""), country: input(""), website: input(""), sleep: input(""), folder: input(s.Folder), cap: input(fmt.Sprint(s.StorageCapBytes >> 20)), reserve: input(fmt.Sprint(s.FreeSpaceReserveBytes >> 20)), slots: input(fmt.Sprint(s.Concurrency)), minutes: input(fmt.Sprint(p.Minutes)), name: input(""), url: input(""), backup: input("")}
	p.settings.list.Axis = layout.Vertical
	p.status = ""
}
func (p *panel) customStation(remove bool) error {
	f := p.settings
	id := f.editing
	if id == "" {
		var b [8]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		id = fmt.Sprintf("custom-%x", b)
	}
	st := station{id, strings.TrimSpace(f.name.Text()), strings.TrimSpace(f.url.Text())}
	if !remove {
		u, err := url.Parse(st.StreamURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || len(st.StreamURL) > 4096 {
			return errors.New("enter a direct HTTP(S) stream URL without credentials")
		}
		if st.Name == "" || len(st.Name) > 256 {
			return errors.New("enter a station name up to 256 bytes")
		}
	}
	old := p.Custom
	next := slices.Clone(old)
	i := slices.IndexFunc(next, func(s station) bool { return s.ID == id })
	if remove {
		if i < 0 {
			return errors.New("unknown station")
		}
		next = slices.Delete(next, i, i+1)
	} else if i >= 0 {
		next[i] = st
	} else {
		next = append(next, st)
	}
	oldDetails, oldFavorites := p.Details, p.Favorites
	details := maps.Clone(oldDetails)
	if remove {
		delete(details, id)
		p.Favorites = maps.Clone(oldFavorites)
		delete(p.Favorites, id)
	} else {
		d := stationDetails{strings.TrimSpace(f.city.Text()), strings.TrimSpace(f.country.Text()), strings.TrimSpace(f.website.Text())}
		if len(d.City) > 128 || len(d.Country) > 128 {
			return errors.New("use up to 128 bytes for city and country")
		}
		if d.Website != "" {
			u, err := url.Parse(d.Website)
			if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || len(d.Website) > 4096 {
				return errors.New("enter an HTTP(S) website without credentials")
			}
		}
		if details == nil {
			details = make(map[string]stationDetails)
		}
		details[id] = d
	}
	p.Details = details
	p.Custom = next
	if err := p.saveCatalog(len(old)); err != nil {
		p.Custom, p.Details, p.Favorites = old, oldDetails, oldFavorites
		return err
	}
	f.loadStation(station{}, stationDetails{})
	p.stations.Position = layout.Position{}
	return nil
}

func (f *settingsForm) loadStation(s station, d stationDetails) {
	f.editing = s.ID
	f.name.SetText(s.Name)
	f.url.SetText(s.StreamURL)
	f.city.SetText(d.City)
	f.country.SetText(d.Country)
	f.website.SetText(d.Website)
}

func (p *panel) customSleep(raw string) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 || n > 240 {
		p.status = "Enter 1–240 whole minutes"
		return
	}
	p.status = ""
	p.setTimer(n)
}

var listeningControls func(*panel, C)

// Queue a duration without disturbing paused playback or saved audio.
// A failed save must leave the owner and the displayed preference in sync.
func (p *panel) setReplay(minutes int) error {
	old := p.Buffer
	p.Buffer = minutes
	if err := p.savePreferences(); err != nil {
		p.Buffer = old
		return err
	}
	p.nextBuffer = minutes
	return nil
}

func (p *panel) replaySummary() string {
	if !p.active() || p.head().ID != "" {
		return "Replay buffer · Applies on next tune"
	}
	active := fmt.Sprintf("%d min", p.bufferMinutes)
	if p.bufferMinutes < 0 {
		active = "Live only"
		if !p.liveOnly {
			active = "Temporary 15 min"
		}
	}
	return "Replay now · " + active + "     Choose for next tune"
}

func (p *panel) settingsView(g C) {
	f := p.settings
	w := width(g)
	p.label(g, 24, 14, 240, 42, 23, p.fg, true, "Settings")
	p.chip(g, "releases", "Yakker "+desktopVersion+"  ·  Releases ↗", 145, 18, min(315, w-270), false, func() { p.check(openReleases()) })
	p.chip(g, "settingsDone", "Done", w-112, 18, 86, true, func() { p.settings = nil; p.status = "" })
	pages := []string{"Listening", "Storage", "Stations", "Backups", "Support"}
	if p.playbackOnly() {
		pages = []string{"Listening", "Stations"}
	}
	for i, label := range pages {
		span := (w - 40) / len(pages)
		p.chip(g, "page"+label, label, 24+i*span, 74, span-6, f.page == label, func() {
			f.list.Position = layout.Position{}
			f.support = supportForm{}
			f.preview = nil
			f.page = label
			p.status = ""
			p.confirm = ""
		})
	}
	title := func(y int, s string) { p.label(g, 24, y, w-48, 28, 14, p.fg, true, s) }
	switch f.page {
	case "Support":
		p.supportView(g)
	case "Listening":
		title(128, p.replaySummary())
		for i, n := range []int{-1, 5, 15, 30} {
			label := fmt.Sprintf("%d min", n)
			if n == -1 {
				label = "Live only"
			}
			p.chip(g, fmt.Sprint("buffer", n), label, 24+i*92, 164, 84, p.Buffer == n, func() {
				p.check(p.setReplay(n))
			})
		}
		p.label(g, 24, 198, w-48, 18, 12, p.sub, false, "Default 30 min · Temporary disk cache when available · Stop clears history")
		title(216, "Sleep timer   ·   stop listening, keep recording")
		for i, n := range []int{15, 30, 45, 60, 0} {
			label := fmt.Sprintf("%d min", n)
			if n == 0 {
				label = "Off"
			}
			p.chip(g, "sleep"+label, label, 24+i*76, 252, 71, false, func() {
				p.setTimer(n)
			})
		}
		p.field(g, &f.sleep, 406, 250, w-496, "1–240")
		p.chip(g, "sleepCustom", "Set", w-82, 252, 58, false, func() { p.customSleep(f.sleep.Text()) })
		if p.playbackOnly() {
			title(308, "Changes last until you close the player.")
			break
		}
		title(308, "Default recording duration in minutes   ·   1–720")
		p.field(g, &f.minutes, 24, 344, 112, "Minutes")
		p.chip(g, "saveMinutes", "Apply", 150, 346, 90, true, func() {
			n, err := strconv.Atoi(f.minutes.Text())
			if err != nil || n < 1 || n > 720 {
				p.status = "Enter 1–720 minutes"
				return
			}
			p.Minutes = n
			p.recordMinutes = n
			p.check(p.savePreferences())
		})
		title(387, "Ctrl+E   Switch player     Ctrl+F   Stations     P   Play / pause     M   Mute")
		title(416, "Search   ↓ results   Enter choose   F favorite     Timeline   ← / → seek")
		title(445, "[ / ]   Skip 30s     G   Live     R   Retry     Ctrl+Shift+C   Clip     I / O   Cuts")
		if listeningControls != nil {
			listeningControls(p, g)
		}
	case "Storage":
		title(128, "Recording folder")
		p.field(g, &f.folder, 24, 160, w-156, "Absolute folder path")
		if nativeFiles {
			p.chip(g, "pickfolder", "Browse", w-120, 162, 96, false, func() { p.browse("folder", "Recording folder", &f.folder) })
		}
		for i, field := range []*widget.Editor{&f.cap, &f.reserve, &f.slots} {
			x := 24 + i*((w-40)/3)
			p.label(g, x, 215, (w-40)/3, 26, 13, p.sub, false, []string{"Library cap (MiB)", "Free reserve (MiB)", "Concurrent captures"}[i])
			p.field(g, field, x, 245, (w-40)/3-8, "")
		}
		p.chip(g, "saveStorage", "Save storage", 24, 300, 135, true, func() { p.check(p.saveStorage()) })
		if recording.BackgroundSupported() {
			protection := "off"
			if p.snapshot.SleepProtectionEnabled {
				protection = "on"
			}
			p.chip(g, "protect", "Sleep protection "+protection, 170, 300, 184, false, func() {
				v := "on"
				if protection == "on" {
					v = "off"
				}
				p.check(p.change("sleep", v))
			})
		}
		title(361, fmt.Sprintf("Library used   %.1f MiB    ·    Active recordings   %d", float64(p.snapshot.UsedBytes)/(1<<20), p.snapshot.ActiveCount))
		owner := p.recorderOwner()
		if p.r.manager == nil && p.remote == nil {
			owner = "Connected to the background recorder."
		}
		if p.managed {
			owner = "Login recorder enabled"
			switch p.snapshot.RecorderUpdate {
			case "ready":
				owner = "Login recorder differs from this player · Update recorder to match"
			case "busy":
				owner = "Recorder version differs · Update when captures and schedules allow"
			}
			if !p.snapshot.Available || p.serviceDown {
				owner = "Login recorder unavailable · retry or disable"
			}
		}
		title(402, owner)
		p.serviceControls(g)
		p.backgroundControls(g)
		if recording.BackgroundSupported() {
			title(432, p.snapshot.SleepProtection)
		}
		if recordingAlerts {
			p.chip(g, "alert", "Recording alerts", 24, 464, 166, alertsActive(p), func() { toggleAlerts(p) })
			p.chip(g, "alertStart", "Include starts", 202, 464, 150, alertsActive(p) && p.AnnounceStarts, func() { p.AnnounceStarts = !p.AnnounceStarts; p.check(p.savePreferences()) })
		}
	case "Stations":
		title(128, "Custom station   ·   use a direct audio stream")
		p.field(g, &f.name, 24, 162, w-48, "Station name")
		p.field(g, &f.url, 24, 210, w-48, "https://…")
		p.field(g, &f.city, 24, 258, (w-56)/2, "City (optional)")
		p.field(g, &f.country, 28+(w-48)/2, 258, (w-56)/2, "Country (optional)")
		p.field(g, &f.website, 24, 306, w-48, "Website (optional)")
		p.chip(g, "customSave", "Save station", 24, 354, 140, true, func() { p.check(p.customStation(false)) })
		if f.editing != "" {
			opt := p.destructive(f.editing, "Delete", func() { p.check(p.customStation(true)) })
			p.chip(g, "customDelete", opt.label, 178, 354, 110, false, opt.run)
			p.chip(g, "cancelCustom", "Cancel", 300, 354, 96, false, func() { f.loadStation(station{}, stationDetails{}) })
		}
		p.settingsList(g, len(p.Custom), func(i int) (string, func()) {
			s := p.Custom[i]
			return s.Name, func() { f.loadStation(s, p.Details[s.ID]) }
		})
	case "Backups":
		title(128, "Recording metadata   ·   audio files are excluded")
		p.field(g, &f.backup, 24, 162, w-258, "Absolute backup file path")
		if nativeFiles {
			p.chip(g, "pickbackup", "Open…", w-224, 164, 94, false, func() { p.browse("open", "Review backup", &f.backup) })
		}
		if nativeFiles {
			p.chip(g, "savebackup", "Save as…", w-122, 164, 98, false, func() { p.browse("save", "Export backup", &f.backup) })
		}
		p.chip(g, "backup", "Back up", 24, 215, 100, false, func() { p.metadata("metadataBackup", "", "") })
		p.chip(g, "export", "Export", 134, 215, 100, false, func() { p.metadata("metadataExport", f.backup.Text(), "") })
		p.chip(g, "review", "Review file", 244, 215, 110, false, func() { p.metadata("metadataPreview", f.backup.Text(), "") })
		if f.preview != nil && !f.reviewCurrent() {
			f.preview = nil
			p.status = "Backup changed. Review again before restoring."
		}
		if f.preview != nil {
			for i, line := range f.restoreSummary() {
				p.label(g, 24, 258+i*23, w-48, 23, 13, p.fg, false, line)
			}
			p.chip(g, "restore", "Confirm restore", 366, 215, 152, true, func() { p.metadata("metadataRestore", "", "") })
		}
		p.settingsList(g, len(p.snapshot.Metadata.Backups), func(i int) (string, func()) {
			b := p.snapshot.Metadata.Backups[i]
			return "Review  ·  " + b.CreatedAt + "    " + b.Reason, func() { p.metadata("metadataPreview", "", b.ID) }
		})
	}
	p.label(g, 24, height(g)-45, w-48, 32, 13, p.accent, false, p.status)
}
func (p *panel) settingsList(g C, n int, item func(int) (string, func())) {
	y := 320
	if p.settings.page == "Backups" && p.settings.preview != nil {
		y = 268 + 23*len(p.settings.restoreSummary())
	}
	if p.settings.page == "Stations" {
		y = 403
	}
	at(g, 24, y, width(g)-48, height(g)-y-60, func(g C) {
		p.settings.list.Layout(g, n, func(g C, i int) D {
			label, fn := item(i)
			p.chip(g, fmt.Sprint("settings", i)+label, label, 0, 0, width(g), false, fn)
			return D{Size: image.Pt(g.Constraints.Max.X, px(g, 42))}
		})
	})
}
func (f *settingsForm) loadStorage(s recording.Settings) {
	f.storage = s
	f.folder.SetText(s.Folder)
	f.cap.SetText(fmt.Sprint(s.StorageCapBytes >> 20))
	f.reserve.SetText(fmt.Sprint(s.FreeSpaceReserveBytes >> 20))
	f.slots.SetText(fmt.Sprint(s.Concurrency))
}

func (p *panel) saveStorage() error {
	f := p.settings
	capMiB, e1 := strconv.ParseInt(f.cap.Text(), 10, 40)
	reserveMiB, e2 := strconv.ParseInt(f.reserve.Text(), 10, 40)
	slots, e3 := strconv.Atoi(f.slots.Text())
	if errors.Join(e1, e2, e3) != nil {
		return errors.New("enter whole numbers for cap, reserve and concurrent captures")
	}
	if err := p.refresh(); err != nil {
		return err
	}
	if f.storage != p.snapshot.Settings {
		return errors.New("storage changed. Reopen Settings to review the current values")
	}
	settings := recording.Settings{Folder: f.folder.Text(), StorageCapBytes: capMiB << 20, FreeSpaceReserveBytes: reserveMiB << 20, Concurrency: slots}
	if _, err := p.r.backend.Request(recording.Request{Action: "recordingSettings", Revision: p.snapshot.Revision, Settings: &settings}); err != nil {
		return err
	}
	if err := p.refresh(); err != nil {
		return err
	}
	f.loadStorage(p.snapshot.Settings)
	return nil
}

func (f *settingsForm) reviewCurrent() bool {
	return f.preview != nil && f.preview.Token != "" && f.backup.Text() == f.previewPath && (f.previewID != "") != (f.previewPath != "")
}

func (f *settingsForm) restoreSummary() []string {
	v := f.preview
	source := "File shown above"
	if f.previewID != "" {
		source = fmt.Sprintf("Snapshot %.12s", strings.TrimPrefix(f.previewID, "snapshot-"))
	}
	lines := []string{
		fmt.Sprintf("%s · %d schedules (paused), %d recordings, %d clips", source, v.Schedules, v.Recordings, v.Clips),
		fmt.Sprintf("%d audio files unavailable · %d newer entries kept. Audio stays on disk.", v.UnavailableAudio, v.RetainedNewer),
	}
	if v.LegacyIndex {
		lines = append(lines, "No checksum on this older index. Restore only a trusted copy.")
	}
	if v.RecoveringCorruptIndex {
		lines = append(lines, "Damaged index. Audio absent from the backup won’t appear in Library.")
	}
	return lines
}

func (p *panel) metadata(action, path, id string) {
	f := p.settings
	req := recording.Request{Action: action, Path: path, BackupID: id}
	if action == "metadataRestore" {
		if !f.reviewCurrent() {
			f.preview = nil
			p.status = "Review the selected backup before restoring"
			return
		}
		if p.active() {
			p.status = "Stop playback before restoring"
			return
		}
		req.Token = f.preview.Token
	}
	f.preview = nil
	reply, err := p.r.backend.Request(req)
	if err == nil {
		err = p.refresh()
	}
	p.check(err)
	if err == nil {
		p.status = "Metadata updated"
		if action == "metadataPreview" {
			if reply.Preview == nil || p.snapshot.Metadata.Preview == nil || reply.Preview.Token != p.snapshot.Metadata.Preview.Token {
				p.status = "Preview unavailable or changed. Update the recorder and review again."
				return
			}
			f.preview, f.previewPath, f.previewID = reply.Preview, path, id
			f.backup.SetText(path)
			p.status = "Review the metadata above before confirming"
		} else if action == "metadataRestore" {
			f.loadStorage(p.snapshot.Settings)
		}
	}
}

// A split window may stay open while the shell edits the owner's catalog.
func (p *panel) reloadWidgetPreferences() error {
	data, err := recording.ReadPrivateFile(filepath.Join(p.dataDir, "desktop.json"), maxPreferencesBytes)
	if err != nil {
		return err
	}
	var next preferences
	if err = json.Unmarshal(data, &next); err != nil {
		return err
	}
	if next.Favorites == nil {
		next.Favorites = map[string]bool{}
	}
	p.r.stations = append(p.r.stations[:len(p.r.stations)-len(p.Custom)], next.Custom...)
	p.preferences = next
	p.nextBuffer, p.recordMinutes = next.Buffer, next.Minutes
	if p.index >= 0 && p.index < len(p.r.stations) {
		p.r.current = p.r.stations[p.index]
	}
	p.widgetRevision = p.state.WidgetRevision
	return nil
}
