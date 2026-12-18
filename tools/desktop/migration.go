//go:build gio

package main

import (
	hexenc "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/joega/yakker/internal/recording"
)

// Import only when the user asks. Never load shell preferences at startup
// or write to either of the widget's files.
type widgetImport struct {
	stations  []station
	details   map[string]stationDetails
	favorites []string
	skipped   int
}

// Quickshell stores the settings inline with each bar entry. Inspect only
// favorites belonging to the exact widget ID, including multiple monitors.
func widgetFavorites(v any, ids map[string]bool) {
	switch x := v.(type) {
	case []any:
		for _, elem := range x {
			widgetFavorites(elem, ids)
		}
	case map[string]any:
		if x["id"] == "io.github.joega.yakker" {
			favorites, _ := x["favorites"].([]any)
			for _, entry := range favorites {
				if id, ok := entry.(string); ok {
					ids[id] = true
				}
			}
		}
		for _, elem := range x {
			widgetFavorites(elem, ids)
		}
	}
}

func validWidgetURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && len(raw) <= 2048 && !strings.ContainsAny(raw, " \t\r\n")
}

func validWidgetDetails(d stationDetails) bool {
	if len(d.City) > 100 || len(d.Country) > 100 || strings.IndexFunc(d.City+d.Country, unicode.IsControl) >= 0 {
		return false
	}
	return d.Website == "" || validWidgetURL(d.Website)
}

func validWidgetStation(s station) bool {
	id, err := hexenc.DecodeString(strings.TrimPrefix(s.ID, "user-"))
	if err != nil || len(id) != 16 || !strings.HasPrefix(s.ID, "user-") || strings.TrimSpace(s.Name) == "" || len(s.Name) > 160 || strings.IndexFunc(s.Name, unicode.IsControl) >= 0 {
		return false
	}
	return validWidgetURL(s.StreamURL)
}

func (p *panel) reviewWidget(config string) (*widgetImport, error) {
	var stations []struct {
		station
		stationDetails
	}
	var shell any
	for _, file := range []struct {
		path  string
		limit int64
		value any
	}{
		{"yakker/stations.json", 256 << 10, &stations}, {"omarchy/shell.json", maxPreferencesBytes, &shell},
	} {
		data, err := recording.ReadPrivateFile(filepath.Join(config, file.path), file.limit)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || json.Unmarshal(data, file.value) != nil {
			return nil, fmt.Errorf("cannot safely read %s", file.path)
		}
	}
	if len(stations) > 100 {
		return nil, errors.New("expected at most 100 widget stations")
	}
	plan := &widgetImport{details: map[string]stationDetails{}}
	known, streams := map[string]station{}, map[string]string{}
	for _, s := range p.r.stations {
		known[s.ID] = s
		streams[s.StreamURL] = s.ID
	}
	aliases := map[string]string{}
	for _, row := range stations {
		s, d := row.station, row.stationDetails
		if !validWidgetStation(s) || !validWidgetDetails(d) {
			plan.skipped++
			continue
		}
		if existing, ok := known[s.ID]; ok {
			if existing.StreamURL != s.StreamURL {
				plan.skipped++
				aliases[s.ID] = ""
			}
			continue
		}
		if id, ok := streams[s.StreamURL]; ok {
			aliases[s.ID] = id
			continue
		}
		known[s.ID] = s
		streams[s.StreamURL] = s.ID
		plan.stations = append(plan.stations, s)
		if d != (stationDetails{}) {
			plan.details[s.ID] = d
		}
	}
	favorites := map[string]bool{}
	widgetFavorites(shell, favorites)
	selected := map[string]bool{}
	for id := range favorites {
		if alias, ok := aliases[id]; ok {
			id = alias
		}
		if _, ok := known[id]; ok && !p.Favorites[id] {
			selected[id] = true
		}
	}
	plan.favorites = slices.Sorted(maps.Keys(selected))
	return plan, nil
}

func (p *panel) importWidget(config string, reviewed *widgetImport) error {
	if p.Listening == nil {
		return errors.New("cannot import until desktop preferences are readable")
	}
	next, err := p.reviewWidget(config)
	if err != nil {
		return err
	}
	if reviewed == nil || !maps.Equal(next.details, reviewed.details) || !slices.Equal(next.stations, reviewed.stations) || !slices.Equal(next.favorites, reviewed.favorites) || next.skipped != reviewed.skipped {
		return errors.New("stations changed, review the import again")
	}
	if len(next.stations)+len(next.favorites) == 0 {
		return errors.New("no new stations or favorites")
	}
	old := p.preferences
	p.Custom = append(slices.Clone(p.Custom), next.stations...)
	p.Details = make(map[string]stationDetails, len(old.Details)+len(next.details))
	maps.Copy(p.Details, old.Details)
	maps.Copy(p.Details, next.details)
	p.Favorites = make(map[string]bool, len(old.Favorites)+len(next.favorites))
	maps.Copy(p.Favorites, old.Favorites)
	for _, id := range next.favorites {
		p.Favorites[id] = true
	}
	if err := p.savePreferences(); err != nil {
		p.preferences = old
		return err
	}
	p.r.stations = append(p.r.stations, next.stations...)
	return nil
}

// The ordinary restore workflow intentionally replaces schedules and storage
// settings. Restrict the 1.11 shortcut to an empty, healthy library and a
// verified export containing both indexes. The backend binds confirmation to
// the reviewed snapshot, library revision and availability of the audio.
func (p *panel) migrateLibrary(confirm bool) {
	f := p.settings
	if p.active() {
		p.status = "Stop playback before importing"
		return
	}
	if err := p.refresh(); err != nil {
		p.check(err)
		return
	}
	s := p.snapshot
	if !s.Available || s.LibraryError != "" || s.Error != "" || len(s.Recordings)+len(s.Clips)+len(s.Schedules) > 0 {
		f.preview = nil
		p.status = "Import requires an empty, available library. Existing data kept."
		return
	}
	if confirm {
		if f.preview == nil || f.preview.LegacyIndex || f.preview.RecoveringCorruptIndex || f.support.reviewedPath != f.backup.Text() {
			f.preview = nil
			p.status = "Review a widget export before importing"
			return
		}
		p.metadata("metadataRestore", "", "")
		// Keep Storage in sync with the newly imported folder and limits.
		settings := p.snapshot.Settings
		f.folder.SetText(settings.Folder)
		f.cap.SetText(fmt.Sprint(settings.StorageCapBytes >> 20))
		f.reserve.SetText(fmt.Sprint(settings.FreeSpaceReserveBytes >> 20))
		f.slots.SetText(fmt.Sprint(settings.Concurrency))
		return
	}
	p.metadata("metadataPreview", f.backup.Text(), "")
	if f.preview != nil {
		if f.preview.LegacyIndex || f.preview.RecoveringCorruptIndex {
			f.preview = nil
			p.status = "Use a checked 1.11 metadata export and a healthy library"
			return
		}
		f.support.reviewedPath = f.backup.Text()
	}
}
