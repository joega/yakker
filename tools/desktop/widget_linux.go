//go:build gio && !yakker_portable

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"
)

func widgetString(m map[string]any, k string) string  { v, _ := m[k].(string); return v }
func widgetNumber(m map[string]any, k string) float64 { v, _ := m[k].(float64); return v }
func widgetBool(m map[string]any, k string) bool      { v, _ := m[k].(bool); return v }

var widgetCatalog = func() map[string]map[string]any {
	var list []map[string]any
	if err := json.Unmarshal(catalog, &list); err != nil {
		panic(err)
	}
	byID := make(map[string]map[string]any)
	for _, s := range list {
		byID[widgetString(s, "id")] = s
	}
	return byID
}()

func (p *panel) widgetState(out map[string]any) {
	out["version"] = desktopVersion
	out["quickSeconds"] = p.quickSeconds()
	out["quickBusy"], out["quickSerial"] = p.quick.Busy, p.quick.Serial
	if p.quick.Serial != 0 {
		out["quickMessage"], out["quickFailed"] = p.quick.Message, p.quick.Failed
	}
	stations := make([]map[string]any, 0, len(p.r.stations))
	favorites := []string{}
	for _, s := range p.r.stations {
		item := widgetCatalog[s.ID]
		if item == nil {
			d := p.Details[s.ID]
			item = map[string]any{"id": s.ID, "name": s.Name, "streamUrl": s.StreamURL, "custom": s.ID != "fixture", "city": d.City, "country": d.Country, "website": d.Website, "subtitle": d.City}
		}
		if p.Favorites[s.ID] {
			favorites = append(favorites, s.ID)
		}
		stations = append(stations, item)
		if p.r.current.ID == s.ID {
			out["station"] = item
		}
	}
	out["stations"], out["favorites"] = stations, favorites
	out["recordingNotifications"], out["recordingStartNotifications"] = !p.Quiet, p.AnnounceStarts
	out["volume"], out["muted"], out["bufferMinutes"] = p.volume, p.muted, max(0, p.Buffer)
	out["activeBufferMinutes"] = max(0, p.Buffer)
	out["sleepRemaining"] = max(0, int(math.Ceil(time.Until(p.sleepUntil).Seconds())))
	state := "stopped"
	if h := p.head(); h.ID != "" {
		state = "playing"
		if h.Paused || h.Completed {
			state = "paused"
		}
	} else if p.active() {
		end, pos, _ := p.stats()
		size := p.available(end)
		if marks := p.liveMarks(); len(marks) > 0 {
			type marker struct {
				ID       int64   `json:"id"`
				Position float64 `json:"position"`
				Name     string  `json:"name,omitempty"`
				Expiring bool    `json:"expiring,omitempty"`
			}
			list := make([]marker, len(marks))
			for i, mark := range marks {
				list[i] = marker{mark.ID, seconds(mark.Frame), mark.Name, p.markRemaining(mark) <= 60*sampleRate}
			}
			out["liveMarks"] = list
		}
		out["activeBufferMinutes"], out["bufferExpired"] = max(0, p.bufferMinutes), p.historyExpired()
		out["position"], out["bufferStart"], out["bufferEnd"] = seconds(pos), seconds(end-size), seconds(end)
		out["temporaryBuffer"], out["dvr"] = p.bufferMinutes < 0 && !p.liveOnly, !p.liveOnly && size > 0
		if title := p.program.Load(); title != nil {
			out["title"] = *title
		}
		reason := p.retryReason(end)
		switch {
		case p.paused:
			state = "paused"
		case reason != "":
			state = "retrying"
			if out["error"] == nil {
				out["error"] = reason
			}
		case end == 0:
			state = "connecting"
		default:
			state = "playing"
		}
	}
	out["state"], out["wanted"], out["paused"] = state, state != "stopped", state == "paused"
	p.widgetLibraryState(out)
}

func (p *panel) widgetAction(req, out map[string]any) error {
	action := widgetString(req, "action")
	if p.changing && action != "status" {
		return errors.New("recorder is changing, try again")
	}
	if handled, err := p.widgetLibrary(req, out); handled {
		return err
	}
	value := widgetNumber(req, "value")
	id := widgetString(req, "stationId")
	index := slices.IndexFunc(p.r.stations, func(s station) bool { return s.ID == id })
	h := p.head()
	paused := p.paused
	if h.ID != "" {
		paused = h.Paused || h.Completed
	}
	switch action {
	case "status":
		return nil
	case "replay", "quickSave", "markLive", "jumpLive", "removeLive", "renameLive", "saveMark":
		// Bind all live actions to the same source token as the clip editor.
		// A stale popup must never save or seek the next station.
		if source := p.widgetSource(); source == 0 || float64(source) != widgetNumber(req, "source") || h.ID != "" {
			out["liveError"] = "Live audio changed. Try again."
			return nil
		}
		if action != "markLive" {
			n, ok := req["value"].(float64)
			minValue, maxValue := 1.0, float64(1<<53-1)
			switch action {
			case "jumpLive":
				minValue = 0
			case "quickSave":
				minValue, maxValue = -1, 1800
			}
			if !ok || n < minValue || n > maxValue || math.Trunc(n) != n {
				out["liveError"] = "Invalid live playback request"
				return nil
			}
		}
		var err error
		if action == "renameLive" {
			err = p.renameLive(int64(value), widgetString(req, "name"))
		} else {
			err = p.liveAction(action, int64(value))
		}
		if err != nil {
			out["liveError"] = err.Error()
		} else if action != "quickSave" && action != "saveMark" {
			out["liveMessage"] = p.status
		}
	case "openDesktop":
		if p.hidden && !p.quitting {
			p.hidden = false
			p.wakeOwner()
		}
	case "play", "pause":
		if action == "play" && p.active() && !paused {
			return p.retryStream()
		}
		if (action == "play" && (!p.active() || paused)) || (action == "pause" && p.active() && !paused) {
			return p.toggle()
		}
	case "stop":
		p.stopAudio()
	case "live":
		return p.live()
	case "skip", "seek":
		if h.ID != "" {
			if action == "seek" {
				return p.adjust("seek", fmt.Sprint(value))
			}
			dir := "forward"
			if value < 0 {
				dir = "back"
			}
			return p.adjust(dir, fmt.Sprint(math.Abs(value)))
		}
		if p.active() && !p.liveOnly {
			end, pos, _ := p.stats()
			if action == "skip" {
				value += seconds(pos)
			}
			if size := p.available(end); size > 0 {
				target := min(seconds(end), max(seconds(end-size), value))
				p.p.SeekFrames(int64(math.Round(target*sampleRate)) - pos)
			}
		}
	case "volume":
		p.gain(int(min(100, max(0, value))))
	case "mute":
		if widgetBool(req, "value") != p.muted {
			p.mute()
		}
	case "sleepTimer":
		p.setTimer(min(720, max(0, int(widgetNumber(req, "minutes")))))
	case "configure", "favorite", "recordingNotifications", "recordingStartNotifications", "upsertStation", "deleteStation":
		err := p.widgetPreferences(action, id, index, req)
		if action == "upsertStation" || action == "deleteStation" {
			out["customMutationSerial"], out["customMutationOK"], out["customStationError"] = req["serial"], err == nil, ""
			if err != nil {
				out["customStationError"] = err.Error()
			}
		}
		return err
	default:
		return fmt.Errorf("unsupported shell action %q", action)
	}
	return nil
}

func (p *panel) widgetPreferences(action, id string, index int, req map[string]any) error {
	if p.Listening == nil {
		return errors.New("cannot change unreadable desktop settings")
	}
	old := p.preferences
	enabled := widgetBool(req, "enabled")
	switch action {
	case "upsertStation", "deleteStation":
		item, _ := req["station"].(map[string]any)
		remove := action == "deleteStation"
		if !remove {
			id = widgetString(item, "id")
		}
		if id != "" && !slices.ContainsFunc(p.Custom, func(s station) bool { return s.ID == id }) {
			return errors.New("unknown custom station")
		}
		if remove && id == "" {
			return errors.New("missing station")
		}
		settings, status := p.settings, p.status
		defer func() { p.settings, p.status = settings, status }()
		p.openSettings()
		p.settings.loadStation(station{id, widgetString(item, "name"), widgetString(item, "streamUrl")}, stationDetails{widgetString(item, "city"), widgetString(item, "country"), widgetString(item, "website")})
		if err := p.customStation(remove); err != nil {
			return err
		}
		p.widgetRevision++
		return nil
	case "configure":
		if id == "" {
			index = p.index
		}
		if index < 0 {
			return errors.New("unknown station")
		}
		if raw, ok := req["bufferMinutes"]; ok {
			n, valid := raw.(float64)
			if !valid || !slices.Contains([]float64{0, 5, 15, 30}, n) {
				return errors.New("unsupported rewind duration")
			}
			p.Buffer = int(n)
			if n == 0 {
				p.Buffer = -1
			}
		}
	case "favorite":
		if index < 0 {
			return errors.New("unknown favorite")
		}
		p.Favorites = maps.Clone(p.Favorites)
		if enabled {
			p.Favorites[id] = true
		} else {
			delete(p.Favorites, id)
		}
	case "recordingNotifications":
		p.Quiet = !enabled
	case "recordingStartNotifications":
		p.AnnounceStarts = enabled
	}
	if err := p.savePreferences(); err != nil {
		p.preferences = old
		return err
	}
	p.widgetRevision++
	if action == "configure" {
		p.nextBuffer = p.Buffer
		if index != p.index {
			if p.active() {
				if err := p.tune(index); err != nil {
					return err
				}
			} else {
				p.selectStation(index)
			}
			return p.flushListening()
		}
	}
	return nil
}
