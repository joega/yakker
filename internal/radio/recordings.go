package radio

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"time"

	"github.com/joega/yakker/internal/recording"
	"golang.org/x/sys/unix"
)

func decodeRecordingField(data map[string]json.RawMessage, field string, target any) error {
	raw := data[field]
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return errors.New("Missing " + field)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return errors.New("Invalid " + field)
	}
	return nil
}

func (r *controller) recordingCommand(action string, data map[string]json.RawMessage) {
	r.state.RecordingMutationSerial = r.state.Serial
	r.state.RecordingMutationOK = false
	r.state.RecordingError = ""
	err := r.applyRecordingCommand(action, data)
	if err != nil {
		r.state.RecordingError = head(err.Error(), 240)
	} else {
		r.state.RecordingMutationOK = true
	}
	r.refreshRecordings()
}

func (r *controller) resolveRecordingStation(schedule *recording.Schedule, refresh bool) error {
	if refresh {
		for _, station := range r.stations {
			if station["id"] == schedule.StationID {
				schedule.StationName, _ = station["name"].(string)
				schedule.StreamURL, _ = station["streamUrl"].(string)
				return nil
			}
		}
	}
	if r.state.Recordings != nil {
		for _, saved := range r.state.Recordings.Schedules {
			if saved.ID == schedule.ID && saved.StationID == schedule.StationID {
				schedule.StationName, schedule.StreamURL = saved.StationName, saved.StreamURL
				return nil
			}
		}
	}
	for _, station := range r.stations {
		if station["id"] == schedule.StationID {
			schedule.StationName, _ = station["name"].(string)
			schedule.StreamURL, _ = station["streamUrl"].(string)
			return nil
		}
	}
	return errors.New("Choose an available station for this schedule.")
}

func (r *controller) previewScheduleCommand(data map[string]json.RawMessage) {
	r.state.SchedulePreviewSerial = r.state.Serial
	r.state.SchedulePreview, r.state.SchedulePreviewError = nil, ""
	r.state.SchedulePreflight = nil
	var schedule recording.Schedule
	err := decodeRecordingField(data, "schedule", &schedule)
	if err == nil {
		err = r.resolveRecordingStation(&schedule, false)
	}
	draft := schedule
	if err == nil {
		now := time.Now()
		if r.cfg.RecordingConfig != nil && r.cfg.RecordingConfig.Now != nil {
			now = r.cfg.RecordingConfig.Now()
		}
		schedule, err = recording.PreviewSchedule(schedule, now)
	}
	if err != nil {
		r.state.SchedulePreviewError = head(err.Error(), 240)
	} else {
		r.state.SchedulePreview = &schedule
		if schedule.NextCaptureStart != "" && r.recorder != nil && r.backgroundDone == nil {
			if reply, err := r.recorder.Request(recording.Request{Action: "schedulePreflight", Schedule: &draft}); err == nil {
				r.state.SchedulePreflight = reply.Preflight
			}
		}
	}
}

func (r *controller) applyRecordingCommand(action string, data map[string]json.RawMessage) error {
	if r.recorder == nil {
		return errors.New("Recordings are unavailable. Reopen the bar player and try again.")
	}
	var revision int64
	if err := decodeRecordingField(data, "revision", &revision); err != nil {
		return err
	}
	req := recording.Request{Action: action, Revision: revision}
	switch action {
	case "metadataBackup":
	case "metadataExport", "metadataPreview", "metadataRestore":
		if (action == "metadataPreview" || action == "metadataRestore") && r.state.Wanted {
			return errors.New("Stop listening before restoring recording metadata.")
		}
		for key, destination := range map[string]*string{"path": &req.Path, "backupId": &req.BackupID, "token": &req.Token} {
			if _, present := data[key]; present {
				if err := decodeRecordingField(data, key, destination); err != nil {
					return err
				}
			}
		}
	case "startRecording":
		var stationID string
		var minutes int
		if err := decodeRecordingField(data, "stationId", &stationID); err != nil {
			return err
		}
		if err := decodeRecordingField(data, "durationMinutes", &minutes); err != nil {
			return err
		}
		if minutes < 1 || minutes > 720 {
			return errors.New("Recording duration must be between 1 and 720 minutes.")
		}
		schedule := recording.Schedule{StationID: stationID}
		if err := r.resolveRecordingStation(&schedule, true); err != nil {
			return err
		}
		req.Schedule, req.Minutes = &schedule, minutes
	case "recordingSettings":
		var settings recording.Settings
		if err := decodeRecordingField(data, "settings", &settings); err != nil {
			return err
		}
		req.Settings = &settings
	case "upsertSchedule":
		var schedule recording.Schedule
		if err := decodeRecordingField(data, "schedule", &schedule); err != nil {
			return err
		}
		if schedule.ID != "" {
			found := false
			for _, saved := range r.state.Recordings.Schedules {
				if saved.ID == schedule.ID {
					found = true
					break
				}
			}
			if !found {
				return errors.New("This schedule was removed. Create a new schedule instead.")
			}
		}
		// Resolve identity independently of metadata supplied over IPC.
		refresh := false
		if _, present := data["refreshStation"]; present {
			if err := decodeRecordingField(data, "refreshStation", &refresh); err != nil {
				return err
			}
		}
		if err := r.resolveRecordingStation(&schedule, refresh); err != nil {
			return err
		}
		req.Schedule = &schedule
	case "deleteSchedule", "stopRecording", "deleteRecording", "locateClip", "removeClip", "addBookmark", "removeBookmark":
		var id string
		if err := decodeRecordingField(data, "id", &id); err != nil {
			return err
		}
		if action == "deleteRecording" && r.state.Wanted && r.state.PlaybackKind == "recording" && r.state.RecordingID == id {
			return errors.New("Stop playback before deleting this recording.")
		}
		req.ID = id
		if action == "locateClip" {
			if err := decodeRecordingField(data, "path", &req.Path); err != nil {
				return err
			}
		}
		if action == "addBookmark" || action == "removeBookmark" {
			var mark recording.Bookmark
			if err := decodeRecordingField(data, "bookmark", &mark); err != nil {
				return err
			}
			req.Bookmark = &mark
		}
	default:
		return errors.New("Unknown recording command")
	}
	return r.recordingRequest(req)
}

func (r *controller) playRecordingCommand(data map[string]json.RawMessage) error {
	if r.recorder == nil {
		return errors.New("Recordings are unavailable.")
	}
	var id string
	if err := decodeRecordingField(data, "id", &id); err != nil {
		return err
	}
	var fromStart bool
	if _, ok := data["fromStart"]; ok {
		if err := decodeRecordingField(data, "fromStart", &fromStart); err != nil {
			return err
		}
	}
	var position float64
	_, atPosition := data["position"]
	if atPosition {
		if err := decodeRecordingField(data, "position", &position); err != nil {
			return err
		}
		if position < 0 {
			return errors.New("Choose a position inside the recording.")
		}
	}
	req := recording.Request{Action: "recordingPath", ID: id}
	_, err := r.recorder.Request(req)
	if err != nil {
		return err
	}
	r.stop()
	// Stopping may have just checkpointed this same recording.
	reply, err := r.recorder.Request(req)
	if err != nil {
		return err
	}
	item, path := reply.Recording, reply.Path
	if atPosition {
		item.ResumePosition = min(position, max(0, item.DurationSeconds-.05))
	} else if fromStart {
		if err := r.recordingRequest(recording.Request{Action: "playbackProgress", ID: id}); err != nil {
			return err
		}
		item.ResumePosition = 0
	}
	r.state.PlaybackSpeed = 1
	r.playSavedRecording(item, path, item.ResumePosition)
	return nil
}

func (r *controller) playSavedRecording(item recording.Recording, path string, position float64) {
	title := item.Label
	if title == "" {
		title = item.StationName
	}
	r.beginFilePlayback(item.ID, title, path, item.DurationSeconds, position, nil)
}

func (r *controller) beginFilePlayback(id, title, path string, duration, position float64, clip *recording.Clip) {
	r.state.PlaybackProgressError = ""
	r.state.PlaybackKind, r.state.RecordingID, r.state.RecordingTitle = "recording", id, title
	r.state.Duration, r.recordingPath, r.recordingStart = duration, path, position
	r.playingClip, r.state.PlayingClip = clip, clip != nil
	r.lastCheckpoint = time.Time{}
	r.startRecordingPlayback()
}

func (r *controller) finishRecording() {
	id := r.state.RecordingID
	preview := r.state.ClipPreview
	advance := r.state.Wanted && !r.state.Paused && r.playingClip == nil && !preview
	r.stopWithCompletion(!preview)
	if r.sleepExpired() {
		r.cancelSleep()
		return
	}
	if !advance || r.recorder == nil || r.backgroundDone != nil || r.state.Recordings == nil {
		return
	}
	for _, next := range recording.PlayablePartsAfter(r.state.Recordings.Recordings, id) {
		reply, err := r.recorder.Request(recording.Request{Action: "recordingPath", ID: next.ID})
		if err != nil {
			continue
		}
		// Resolving a recording path or retiring mpv can outlast the timer.
		if r.sleepExpired() {
			r.cancelSleep()
			return
		}
		r.playSavedRecording(reply.Recording, reply.Path, 0)
		if r.state.Wanted {
			r.state.ContinuedRecording = true
			// Make the new part the resume target even if the widget closes
			// before the first periodic checkpoint.
			r.checkpoint(true, false)
		}
		return
	}
}

func (r *controller) libraryClip(data map[string]json.RawMessage) (recording.Clip, error) {
	if r.recorder == nil || r.backgroundDone != nil {
		return recording.Clip{}, errors.New("Clip Library is unavailable.")
	}
	var id string
	if err := decodeRecordingField(data, "id", &id); err != nil {
		return recording.Clip{}, err
	}
	reply, err := r.recorder.Request(recording.Request{Action: "clipPath", ID: id})
	return reply.Clip, err
}

func (r *controller) playClipCommand(data map[string]json.RawMessage) error {
	clip, err := r.libraryClip(data)
	if err != nil {
		return err
	}
	r.stop()
	r.state.PlaybackSpeed = 1
	r.beginFilePlayback(clip.ID, clip.Title, clip.Path, clip.DurationSeconds, 0, &clip)
	return nil
}

func openLibraryClip(clip recording.Clip) (*os.File, error) {
	fd, err := unix.Open(clip.Path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("The clip file is missing or has changed.")
	}
	file := os.NewFile(uintptr(fd), clip.Path)
	if stat, err := file.Stat(); err != nil || !clip.InfoMatches(stat) {
		_ = file.Close()
		return nil, errors.New("The clip file is missing or has changed.")
	}
	return file, nil
}

func (r *controller) startRecordingPlayback() {
	info, err := os.Lstat(r.recordingPath)
	if err != nil || !info.Mode().IsRegular() {
		r.state.Wanted, r.state.State = false, "error"
		r.state.Error = "The recording file is no longer available."
		return
	}
	r.state.Wanted = true
	r.state.Error, r.state.Retry, r.state.RetryDelay = "", 0, 0
	r.start()
}

func (r *controller) selectLivePlayback() {
	r.state.PlaybackProgressError = ""
	r.state.PlaybackKind = "live"
	r.playingClip, r.state.PlayingClip = nil, false
	r.state.RecordingID, r.state.RecordingTitle, r.recordingPath = "", "", ""
	r.state.Duration = 0
	r.state.PlaybackSpeed, r.recordingStart = 1, 0
}

func (r *controller) seekRecordingCommand(data map[string]json.RawMessage) error {
	var value float64
	if err := decodeRecordingField(data, "value", &value); err != nil {
		return err
	}
	return r.seekFile(value)
}

func (r *controller) seekFile(value float64) error {
	if !r.state.Wanted || r.player == nil || r.player.conn == nil || r.state.PlaybackKind != "recording" {
		return errors.New("Play a recording before seeking.")
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return errors.New("Seek must be a finite number of seconds.")
	}
	if r.state.Duration <= 0 {
		return errors.New("The recording duration is not available yet.")
	}
	value = math.Max(0, math.Min(math.Max(0, r.state.Duration-.05), value))
	return r.seekPlayback(value)
}

func (r *controller) fileDuration(value any) {
	if r.state.PlaybackKind != "recording" {
		return
	}
	if duration, ok := value.(float64); ok && !math.IsNaN(duration) && !math.IsInf(duration, 0) && duration > 0 {
		r.state.Duration = duration
	}
}

// Local files do not receive network-intake heartbeats while paused.
func (r *controller) pausedFile() bool { return r.state.PlaybackKind == "recording" && r.state.Paused }

func (r *controller) fileTicker() {
	if r.dvrTicker == nil {
		r.dvrTicker = time.NewTicker(r.cfg.DVRPollInterval)
	}
}

// Progress belongs to the current player and is written only by the manager.
func (r *controller) checkpoint(force, completed bool) {
	if r.recorder == nil || r.player == nil || r.state.PlaybackKind != "recording" || r.state.RecordingID == "" || r.playingClip != nil {
		return
	}
	now := r.playbackNow()
	if !force && !r.lastCheckpoint.IsZero() && now.Sub(r.lastCheckpoint) < 10*time.Second {
		return
	}
	position := r.currentPosition()
	if completed {
		position = 0
	}
	if err := r.recordingRequest(recording.Request{Action: "playbackProgress", ID: r.state.RecordingID, Position: position, Completed: completed}); err != nil {
		r.state.PlaybackProgressError = head("Unable to save playback position: "+err.Error(), 240)
		return
	}
	r.state.PlaybackProgressError = ""
	r.recordingStart = position
	r.lastCheckpoint = now
	r.refreshRecordings()
}

func (r *controller) speedCommand(data map[string]json.RawMessage) error {
	var value float64
	if err := decodeRecordingField(data, "value", &value); err != nil {
		return err
	}
	if value != .75 && value != 1 && value != 1.25 && value != 1.5 && value != 2 {
		return errors.New("Choose a supported playback speed.")
	}
	if r.state.PlaybackKind != "recording" || !r.state.Wanted {
		return errors.New("Play a recording before changing speed.")
	}
	if err := r.ipc([]any{"set_property", "speed", value}); err != nil {
		return err
	}
	r.state.PlaybackSpeed = value
	return nil
}

func (r *controller) sleepCommand(data map[string]json.RawMessage) error {
	var minutes int
	if err := decodeRecordingField(data, "minutes", &minutes); err != nil {
		return err
	}
	if minutes < 0 || minutes > 240 {
		return errors.New("Sleep timer must be between 0 and 240 minutes.")
	}
	r.cancelSleep()
	if minutes == 0 {
		return nil
	}
	r.sleepDeadline = r.playbackNow().Add(time.Duration(minutes) * time.Minute)
	r.state.SleepRemaining = minutes * 60
	r.sleepTicker = time.NewTicker(time.Second)
	return nil
}

func (r *controller) cancelSleep() {
	if r.sleepTicker != nil {
		r.sleepTicker.Stop()
		r.sleepTicker = nil
	}
	r.sleepDeadline = time.Time{}
	r.state.SleepRemaining = 0
}

func (r *controller) playbackNow() time.Time {
	if r.cfg.Now != nil {
		return r.cfg.Now()
	}
	return time.Now()
}

func (r *controller) sleepExpired() bool {
	return !r.sleepDeadline.IsZero() && !r.playbackNow().Before(r.sleepDeadline)
}

func (r *controller) updateSleep() {
	if r.sleepDeadline.IsZero() {
		return
	}
	remaining := r.sleepDeadline.Sub(r.playbackNow())
	if remaining <= 0 {
		r.cancelSleep()
		r.stop()
		return
	}
	r.state.SleepRemaining = int(math.Ceil(remaining.Seconds()))
}
