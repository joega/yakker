//go:build gio && !yakker_portable

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// Only the desktop loop changes these fields. Retain asynchronous replies until
// the next request so a slow shell polling the owner cannot miss completion.
type widgetLibrarySession struct {
	generation         uint64
	item               string
	source             int64
	save, wave, reveal map[string]any
	previewCancel      context.CancelFunc
	previewNext        func()
	previewError       string
	serviceRequested   bool
}

func (p *panel) widgetSource() int64 {
	if !p.active() || p.liveOnly {
		return 0
	}
	w := &p.widgetLib
	id := p.head().ID
	if w.source == 0 || w.generation != p.generation || w.item != id {
		w.generation, w.item = p.generation, id
		w.source++
	}
	return w.source
}

func (p *panel) widgetLibraryState(out map[string]any) {
	w := &p.widgetLib
	out["recordings"] = p.snapshot
	out["clipSource"] = p.widgetSource()
	p.l.preview.mu.Lock()
	on := len(p.l.preview.pcm) > 0
	out["clipPreview"], out["clipEdgePreview"] = on, on && p.l.preview.once
	p.l.preview.mu.Unlock()
	out["clipPreviewError"] = w.previewError
	for _, result := range []map[string]any{w.save, w.wave, w.reveal} {
		for k, v := range result {
			out[k] = v
		}
	}
	if recording.BackgroundSupported() {
		mode := "off"
		switch {
		case p.changing:
			mode = "changing"
		case p.serviceDown:
			mode = "unavailable"
		case p.managed:
			mode = "running"
		}
		out["backgroundRecording"] = mode
		if mode == "running" {
			out["backgroundRefresh"] = p.snapshot.RecorderUpdate
		}
		if w.serviceRequested && !p.changing {
			out["backgroundError"] = p.status
		}
	}
	if h := p.head(); h.ID != "" && p.active() {
		out["playbackKind"], out["recordingId"], out["playingClip"] = "recording", h.ID, p.l.clip
		out["recordingTitle"], out["duration"], out["position"] = p.read().title, seconds(h.Length), seconds(h.Frame)
		out["paused"], out["playbackSpeed"] = h.Paused || h.Completed, h.Speed
		out["dvr"] = false
	}
}

func (p *panel) widgetLibrary(req, out map[string]any) (bool, error) {
	action, _ := req["action"].(string)
	id, _ := req["id"].(string)
	switch action {
	case "playRecording":
		if id == "" {
			return true, errors.New("choose a recording")
		}
		if _, ok := req["position"]; ok {
			return true, p.jumpSaved(id, widgetNumber(req, "position"))
		}
		if req["fromStart"] == true {
			return true, p.restartSaved(id, false)
		}
		return true, p.play(id)
	case "playClip":
		return true, p.restartSaved(id, true)
	case "seekRecording", "speed":
		if p.head().ID == "" {
			return true, errors.New("start saved playback first")
		}
		if action == "seekRecording" {
			action = "seek"
		}
		return true, p.adjust(action, fmt.Sprint(widgetNumber(req, "value")))
	case "backgroundRecording":
		op, _ := req["operation"].(string)
		switch op {
		case "enable", "disable", "update", "retry":
			if !recording.BackgroundSupported() {
				return true, errors.ErrUnsupported
			}
			p.widgetLib.serviceRequested = true
			p.manage(op)
			return true, nil
		}
		return true, errors.New("unknown recorder operation")
	case "initialRecordingSleepProtection":
		if p.managed {
			return true, nil
		}
		fallthrough
	case "recordingSleepProtection":
		enabled, ok := req["enabled"].(bool)
		if !ok {
			return true, errors.New("invalid sleep protection setting")
		}
		_, err := p.r.backend.Request(recording.Request{Action: "recordingSleepProtection", Enabled: enabled})
		if err == nil {
			err = p.refresh()
		}
		return true, err
	case "revealClip", "clipPlayhead", "previewClip", "previewClipEdge", "stopClipPreview", "clipWaveform", "saveClip":
		p.widgetCut(action, req, out)
		return true, nil
	case "previewSchedule", "upsertSchedule", "deleteSchedule", "recordingSettings", "startRecording", "stopRecording", "deleteRecording", "locateClip", "editClip", "removeClip", "addBookmark", "removeBookmark", "metadataBackup", "metadataExport", "metadataPreview", "metadataRestore":
		err := p.widgetMutation(action, req, out)
		if action == "previewSchedule" {
			out["schedulePreviewSerial"] = req["serial"]
			if err != nil {
				out["schedulePreviewError"] = err.Error()
			}
		} else {
			out["recordingMutationSerial"], out["recordingMutationOK"] = req["serial"], err == nil
			if err != nil {
				out["recordingError"] = err.Error()
			}
		}
		return true, nil
	}
	return false, nil
}

func (p *panel) widgetMutation(action string, req, out map[string]any) error {
	if p.changing || p.r == nil || p.r.backend == nil || p.snapshot == nil {
		return errors.New("recorder unavailable")
	}
	var q struct {
		recording.Request
		StationID       string
		DurationMinutes int
		RewindSeconds   int64
		LiveMarkID      int64
		RefreshStation  bool
	}
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &q); err != nil {
		return err
	}
	q.Action = action
	if action != "previewSchedule" && req["revision"] == nil {
		return errors.New("missing recording revision")
	}
	switch action {
	case "editClip":
		if q.Token == "" {
			return errors.New("Reopen the clip with the updated widget and recorder before renaming.")
		}
	case "startRecording", "previewSchedule", "upsertSchedule":
		if action == "startRecording" {
			if q.DurationMinutes < 1 || q.DurationMinutes > 720 {
				return errors.New("choose a duration between 1 and 720 minutes")
			}
			q.Schedule = &recording.Schedule{StationID: q.StationID}
			q.Minutes = q.DurationMinutes
		}
		if err := p.widgetResolveSchedule(q.Schedule, q.RefreshStation); err != nil {
			return err
		}
		if action == "previewSchedule" {
			s, err := recording.PreviewSchedule(*q.Schedule, time.Now())
			if err != nil {
				return err
			}
			out["schedulePreview"] = s
			if s.NextCaptureStart != "" {
				reply, err := p.r.backend.Request(recording.Request{Action: "schedulePreflight", Schedule: q.Schedule})
				if err == nil {
					out["schedulePreflight"] = reply.Preflight
				}
			}
			return nil
		}
	}
	if action == "startRecording" && (q.RewindSeconds != 0 || q.LiveMarkID != 0) {
		if source := p.widgetSource(); source == 0 || widgetNumber(req, "source") != float64(source) ||
			p.head().ID != "" || q.StationID != p.r.current.ID {
			return errors.New("live audio changed, reopen Record now")
		}
		_, err = p.startRetro(q.Request, q.RewindSeconds, q.LiveMarkID)
	} else {
		_, err = p.ownerLibrary(q.Request)
	}
	if err != nil {
		return err
	}
	return p.refresh()
}

// Never trust a URL from the widget. An unchanged rule retains the station
// captured when it was saved, even if that station has since left the list.
func (p *panel) widgetResolveSchedule(s *recording.Schedule, refresh bool) error {
	if s == nil {
		return errors.New("missing schedule")
	}
	if s.ID != "" {
		found := false
		for _, old := range p.snapshot.Schedules {
			if old.ID != s.ID {
				continue
			}
			found = true
			if !refresh && old.StationID == s.StationID {
				s.StationName, s.StreamURL = old.StationName, old.StreamURL
				return nil
			}
			break
		}
		if !found {
			return errors.New("this schedule was removed")
		}
	}
	for _, st := range p.r.stations {
		if st.ID == s.StationID {
			s.StationName, s.StreamURL = st.Name, st.StreamURL
			return nil
		}
	}
	return errors.New("choose an available station")
}

func (p *panel) cancelWidgetPreview() {
	w := &p.widgetLib
	w.previewNext = nil
	if w.previewCancel != nil {
		w.previewCancel()
	}
	w.previewError = ""
	_ = p.setPreview(nil, false)
}

// Keep just the latest request while a cancelled decoder unwinds. The
// desktop loop starts its replacement only after the worker has returned.
func (p *panel) widgetPreviewWork(source int64, c *cutEditor, work func() error, finish func(error)) {
	w := &p.widgetLib
	start := func() {
		if p.widgetSource() != source || p.ctx.Err() != nil {
			return
		}
		ctx, cancel := context.WithCancel(p.ctx)
		c.ctx, w.previewCancel = ctx, cancel
		p.cutWork(work, func(err error) {
			w.previewCancel = nil
			if ctx.Err() == nil {
				finish(err)
			}
			cancel()
			next := w.previewNext
			w.previewNext = nil
			if next != nil && p.ctx.Err() == nil {
				next()
			}
		})
	}
	if w.previewCancel != nil {
		w.previewNext = start
		return
	}
	start()
}

// Decode off the desktop loop. Live positions refer to absolute rewind frames,
// saved positions to the current part. Check both before freezing the source.
func (p *panel) widgetCut(action string, req, out map[string]any) {
	w := &p.widgetLib
	serial := req["serial"]
	if action == "revealClip" {
		id, _ := req["id"].(string)
		l := listener{backend: p.l.backend}
		p.cutWork(func() error {
			path, err := l.path(id, true)
			if err != nil {
				return err
			}
			return showInFolder(p.ctx, path)
		}, func(err error) {
			reply := map[string]any{"serial": serial}
			if err != nil {
				reply["error"] = err.Error()
			}
			w.reveal = map[string]any{"clipReveal": reply}
		})
		return
	}
	if action == "stopClipPreview" {
		p.cancelWidgetPreview()
		return
	}
	source := p.widgetSource()
	h := p.head()
	first, last, pos := int64(0), h.Length, h.Frame
	var err error
	if source == 0 || float64(source) != widgetNumber(req, "source") {
		err = errors.New("the audio source changed, reopen Clip")
	} else if h.ID == "" {
		last, pos, _ = p.stats()
		first = last - p.available(last)
	}
	reply := map[string]any{"serial": serial}
	if action == "clipPlayhead" {
		if err != nil {
			reply["error"] = err.Error()
		} else {
			reply["first"], reply["last"], reply["position"] = seconds(first), seconds(last), seconds(max(first, min(pos, last)))
		}
		out["clipPlayhead"] = reply
		return
	}
	a, b := frames(widgetNumber(req, "start")), frames(widgetNumber(req, "end"))
	if action == "clipWaveform" || action == "previewClipEdge" {
		at := frames(widgetNumber(req, "position"))
		radius := int64(2 * sampleRate)
		if action == "clipWaveform" {
			radius *= 2
		}
		a, b = max(first, at-radius), min(last, at+radius)
		if err == nil && (at < first || at > last || b <= a) {
			err = errors.New("marker outside the available audio")
		}
	} else if err == nil && (a < first || b > last || b-a < sampleRate/2 || b-a > 120*sampleRate) {
		err = errors.New("choose between 0.5 and 120 seconds of available audio")
	}

	var samples []int16
	var finish func(error)
	path, _ := req["path"].(string)
	switch action {
	case "saveClip":
		if w.save["clipBusy"] == true {
			return
		}
		w.save = map[string]any{"clipSaveSerial": serial, "clipBusy": true}
		if err == nil && !filepath.IsAbs(path) {
			err = errors.New("choose an absolute .opus path")
		}
		finish = func(e error) {
			w.save["clipBusy"] = false
			if e != nil {
				w.save["clipError"] = e.Error()
				return
			}
			w.save["clipSaved"], w.save["clipInLibrary"] = true, true
			p.check(p.refresh())
		}
	case "clipWaveform":
		if w.wave["clipWaveBusy"] == true {
			return
		}
		w.wave = map[string]any{"clipWaveBusy": true}
		finish = func(e error) {
			if e != nil {
				reply["error"] = e.Error()
			}
			w.wave = map[string]any{"clipWaveform": reply}
		}
	default:
		p.cancelWidgetPreview()
		finish = func(e error) {
			if p.widgetSource() != source {
				return
			}
			if e == nil {
				e = p.setPreview(samples, action == "previewClip")
			}
			if e != nil {
				w.previewError = e.Error()
			}
		}
	}
	if err != nil {
		finish(err)
		return
	}
	c := &cutEditor{ctx: p.ctx}
	l := listener{backend: p.l.backend, clip: p.l.clip, items: p.l.items}
	player, remote, name, folder := p.p, p.remote, p.r.current.Name, p.snapshot.Settings.Folder
	generation := p.generation
	work := func() error {
		if err := c.freeze(c.ctx, player, remote, generation, &l, name, h, a, b); err != nil {
			return err
		}
		if err := c.ctx.Err(); err != nil {
			return err
		}
		if action == "saveClip" {
			if c.source.SourceRecordingID != "" {
				c.source.SourceStart += seconds(a)
			}
			return c.export(&l, folder, path, c.source, 0, b-a)
		}
		var err error
		samples, err = c.audio.Samples(c.ctx, 0, b-a)
		if err == nil && action == "clipWaveform" {
			peaks := make([]uint16, 160)
			for i := range peaks {
				peaks[i] = engine.Peak(samples[i*len(samples)/len(peaks) : (i+1)*len(samples)/len(peaks)])
			}
			reply["first"], reply["last"], reply["peaks"] = seconds(a), seconds(b), peaks
		}
		return err
	}
	if action == "previewClip" || action == "previewClipEdge" {
		p.widgetPreviewWork(source, c, work, finish)
	} else {
		p.cutWork(work, finish)
	}
}
