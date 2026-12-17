package radio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"time"

	"github.com/joega/yakker/internal/recording"
)

func unavailableRecordings(message string) *recording.Snapshot {
	return &recording.Snapshot{Error: message, SchedulerReadiness: "unavailable", Schedules: []recording.Schedule{}, Recordings: []recording.Recording{}}
}

func (r *controller) initRecordings() {
	cfg := r.recordingConfig()
	dir, err := recording.DataDirectory(cfg.DataDir)
	if err != nil {
		r.state.Recordings = unavailableRecordings("Recording storage could not be located. Check the data folder and restart Yakker.")
		return
	}
	r.background = recording.Background{DataDir: dir, RuntimeBase: r.cfg.RuntimeBase}
	r.syncRecordingOwner()
}

func (r *controller) recordingConfig() recording.Config {
	if r.cfg.RecordingConfig != nil {
		return *r.cfg.RecordingConfig
	}
	return recording.Config{}
}

func (r *controller) syncRecordingOwner() {
	if r.background.DataDir == "" {
		return
	}
	wasBackground := r.backgroundOn
	r.backgroundOn, _ = r.background.Enabled()
	if r.backgroundOn {
		r.retryLocalRecorder = false
		if r.localRecorder != nil {
			_ = r.localRecorder.Close()
			r.localRecorder = nil
		}
		r.recorder = r.background.Client()
		r.refreshRecordings()
		return
	}
	r.state.BackgroundRecording = "off"
	r.state.BackgroundRefresh = ""
	if r.localRecorder != nil {
		r.refreshRecordings()
		return
	}
	cfg := r.recordingConfig()
	cfg.CheckOwnership = func() error {
		if enabled, _ := r.background.Enabled(); enabled {
			return errors.New("Background recording owns the recording index")
		}
		return nil
	}
	manager, err := recording.Open(cfg)
	if err != nil {
		r.recorder = nil
		r.retryLocalRecorder = errors.Is(err, recording.ErrRecorderOwned)
		r.state.Recordings = unavailableRecordings("Recording storage could not be opened. Check diagnostics and restart Yakker.")
		fmt.Fprintln(r.logs, "recordings:", err)
		return
	}
	r.localRecorder, r.recorder = manager, manager
	if wasBackground || r.retryLocalRecorder {
		manager.SetSleepProtection(r.background.SleepProtection())
	}
	r.retryLocalRecorder = false
	r.refreshRecordings()
}

func (r *controller) pollRecorder() bool {
	if r.background.DataDir == "" || r.backgroundDone != nil {
		return false
	}
	previous, mode, refresh := r.state.Recordings, r.state.BackgroundRecording, r.state.BackgroundRefresh
	if enabled, _ := r.background.Enabled(); enabled != r.backgroundOn || r.retryLocalRecorder {
		r.syncRecordingOwner()
	} else if r.backgroundOn || (previous != nil && len(previous.Clips) > 0) {
		// Moved clip files can change availability without a recorder event.
		r.refreshRecordings()
	}
	changed := mode != r.state.BackgroundRecording || refresh != r.state.BackgroundRefresh || !reflect.DeepEqual(previous, r.state.Recordings)
	if !changed {
		// Preserve identity so the next position tick stays incremental.
		r.state.Recordings = previous
	}
	return changed
}

func (r *controller) refreshRecordings() {
	if r.recorder == nil || r.backgroundDone != nil {
		return
	}
	reply, err := r.recorder.Request(recording.Request{Action: "snapshot"})
	if err != nil || reply.Snapshot == nil {
		if err == nil {
			err = recording.ErrServiceProtocol
		}
		snapshot := unavailableRecordings(err.Error())
		if r.state.Recordings != nil {
			// Keep the previous rows as the notification baseline while the
			// socket is unavailable. Never authorize mutations from that view.
			*snapshot = *r.state.Recordings
			snapshot.Available, snapshot.Error, snapshot.SchedulerReadiness = false, err.Error(), "unavailable"
			snapshot.Metadata.Writable = false
		}
		r.state.Recordings, r.recordingHold = snapshot, err.Error()
		r.state.BackgroundRecording = "unavailable"
		r.state.BackgroundRefresh = ""
		return
	}
	r.state.Recordings, r.recordingHold = reply.Snapshot, reply.Hold
	if r.backgroundOn {
		r.state.BackgroundRecording = "running"
		if r.backgroundDigest == "" {
			r.backgroundDigest, _ = recording.ControllerDigest()
		}
		r.state.BackgroundRefresh = ""
		if r.backgroundDigest != "" && reply.ServiceDigest != r.backgroundDigest {
			r.state.BackgroundRefresh = "pending"
		}
	}
}

func (r *controller) refreshBackgroundWhenIdle(ctx context.Context) bool {
	if r.state.BackgroundRefresh != "pending" || r.backgroundDone != nil || r.recordingHold != "" ||
		r.state.ClipBusy || (r.state.Wanted && r.state.PlaybackKind == "recording") || time.Now().Before(r.backgroundRetryAt) {
		return false
	}
	r.backgroundRetryAt = time.Now().Add(3 * time.Second)
	background, desired := r.background, r.backgroundDigest
	finished := make(chan error, 1)
	r.backgroundDone = finished
	r.state.BackgroundRefresh = "refreshing"
	r.state.BackgroundRecording = "changing"
	go func() { finished <- background.Refresh(ctx, desired) }()
	return true
}

func (r *controller) recordingRequest(req recording.Request) error {
	if r.backgroundDone != nil {
		return errors.New("Recording mode is changing. Try again shortly.")
	}
	if r.recorder == nil {
		return errors.New("Recording storage is unavailable.")
	}
	if r.state.BackgroundRefresh == "pending" {
		switch req.Action {
		case "addClip", "locateClip", "addBookmark", "removeClip", "removeBookmark":
			return errors.New("Clip Library and bookmarks become available after the background recorder refreshes.")
		}
	}
	_, err := r.recorder.Request(req)
	return err
}

func (r *controller) changeBackground(ctx context.Context, data map[string]json.RawMessage) {
	if r.backgroundDone != nil {
		return
	}
	r.state.BackgroundError = ""
	var operation string
	if err := decodeRecordingField(data, "operation", &operation); err != nil {
		r.state.BackgroundError = err.Error()
		return
	}
	if r.background.DataDir == "" {
		r.state.BackgroundError = "Recording storage is unavailable."
		return
	}
	background, manager := r.background, r.localRecorder
	var change func() error
	switch operation {
	case "enable":
		if r.backgroundOn || manager == nil {
			r.state.BackgroundError = "The shell recorder must be available to enable background recording."
			return
		}
		executable, err := os.Executable()
		if err != nil {
			r.state.BackgroundError = "The Yakker controller could not be located."
			return
		}
		change = func() error { return background.Enable(ctx, manager, executable) }
	case "retry":
		change = func() error { return background.Start(ctx) }
	case "disable":
		change = func() error { return background.Disable(ctx) }
	default:
		r.state.BackgroundError = "Unknown background recording action."
		return
	}
	finished := make(chan error, 1)
	r.backgroundDone = finished
	r.state.BackgroundRecording = "changing"
	go func() { finished <- change() }()
}
