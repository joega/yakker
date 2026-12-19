package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

type recorder struct {
	runtimeDir string
	backend    recording.Backend
	manager    *recording.Manager
	stations   []station
	current    station
	stop       func()
}

func openRecorder(ctx context.Context, base string, stations []station, current station, server, clientOnly bool) (*recorder, error) {
	// Reject unsupported service modes before opening or scheduling work
	// in a foreground library. Local recording does not use IPC.
	if (server || clientOnly) && !recording.BackgroundSupported() {
		return nil, recording.ErrServiceUnsupported
	}
	if base == "" {
		dir, err := recording.DataDirectory("")
		if err != nil {
			return nil, err
		}
		base = filepath.Dir(dir)
	}
	base, err := filepath.Abs(base)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(base, "yakker-go")
	c := recording.NewServiceClient(dir)
	r := &recorder{runtimeDir: c.RuntimeBase, backend: c, stations: stations, current: current}
	if clientOnly {
		return r, nil
	}
	native := &engine.Recorder{}
	manager, err := recording.Open(recording.Config{DataDir: dir, DefaultFolder: filepath.Join(dir, "audio"), Backend: native})
	if errors.Is(err, recording.ErrRecorderOwned) && !server && recording.BackgroundSupported() {
		if _, err = c.Request(recording.Request{Action: "snapshot"}); err == nil {
			return r, nil
		}
	}
	if err != nil {
		return nil, err
	}
	r.backend, err = recording.StandaloneBackground(dir).LocalBackend(manager)
	if err != nil {
		return nil, errors.Join(err, manager.Close())
	}
	r.manager = manager
	// Manager handles wall-clock jumps itself, including linked recovery.
	r.stop = watchEnvironment(ctx, func(reason error) {
		if errors.Is(reason, errNetworkChanged) {
			native.NetworkChanged()
		}
	}, func() {})
	return r, nil
}
func (r *recorder) close() error {
	if r.manager == nil {
		return nil
	}
	r.stop()
	return r.manager.Close()
}

func (r *recorder) station(key string) (recording.Schedule, error) {
	s := r.current
	if key != "." {
		s = station{}
		for _, v := range r.stations {
			if v.ID == key {
				s = v
				break
			}
		}
		if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
			s = station{"custom", "Custom stream", key}
		}
	}
	if s.ID == "" {
		return recording.Schedule{}, fmt.Errorf("unknown recording station %q", key)
	}
	return recording.Schedule{StationID: s.ID, StationName: s.Name, StreamURL: s.StreamURL, Label: s.Name, Enabled: true}, nil
}
func (r *recorder) draft(a []string) (recording.Schedule, error) {
	var s recording.Schedule
	if len(a) < 6 || len(a) == 7 {
		return s, errors.New("expected once|weekly STATION DATE|DAYS START END TIMEZONE [EARLY_SEC LATE_SEC [TITLE]]")
	}
	s, err := r.station(a[1])
	if err != nil {
		return s, err
	}
	s.Kind, s.StartTime, s.EndTime, s.Timezone = a[0], a[3], a[4], a[5]
	s.PreRollSeconds, s.PostRollSeconds = 30, 60
	if s.Kind == "once" {
		s.Date = a[2]
	} else if s.Kind == "weekly" {
		for _, v := range strings.Split(strings.ToLower(a[2]), ",") {
			day := -1
			for i, name := range []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"} {
				if v == name {
					day = i
				}
			}
			if day < 0 {
				return s, fmt.Errorf("invalid weekday %q", v)
			}
			s.Weekdays = append(s.Weekdays, day)
		}
	} else {
		return s, errors.New("expected once or weekly")
	}
	if len(a) >= 8 {
		s.PreRollSeconds, err = strconv.Atoi(a[6])
		if err != nil {
			return s, err
		}
		s.PostRollSeconds, err = strconv.Atoi(a[7])
		if err != nil {
			return s, err
		}
	}
	if len(a) > 8 {
		s.Label = strings.Join(a[8:], " ")
	}
	return s, nil
}

const recorderCommands = "record STATION MINUTES [TITLE], stop ID, recordings, schedules, preview, schedule, edit, enable, disable, unschedule, storage, sleep on|off, delete-recording ID confirm, snapshot"

func recordingCommand(name string) bool {
	switch name {
	case "record", "stop", "recordings", "schedules", "preview", "schedule", "edit", "enable", "disable", "unschedule", "storage", "sleep", "delete-recording", "snapshot":
		return true
	}
	return false
}

func (r *recorder) command(args []string) error {
	return r.commandTo(args, os.Stdout)
}
func (r *recorder) commandTo(args []string, output io.Writer) error {
	if len(args) == 0 || !recordingCommand(args[0]) {
		return errors.New(recorderCommands)
	}
	out := json.NewEncoder(output)
	snapshot := func() (*recording.Snapshot, error) {
		reply, err := r.backend.Request(recording.Request{Action: "snapshot"})
		if err != nil {
			return nil, err
		}
		if reply.Snapshot == nil {
			return nil, errors.New("recorder returned no snapshot")
		}
		return reply.Snapshot, nil
	}
	state, err := snapshot()
	if err != nil {
		return err
	}
	req := recording.Request{Revision: state.Revision}
	name, a := args[0], args[1:]
	switch name {
	case "snapshot":
		return out.Encode(state)
	case "recordings":
		return out.Encode(state.Recordings)
	case "schedules":
		return out.Encode(state.Schedules)
	case "sleep":
		if len(a) != 1 || (a[0] != "on" && a[0] != "off") {
			return errors.New("sleep on|off controls optional sleep protection")
		}
		req.Action, req.Enabled = "recordingSleepProtection", a[0] == "on"
	case "delete-recording":
		if len(a) != 2 || a[1] != "confirm" {
			return errors.New("to delete one recording part, use delete-recording ID confirm")
		}
		req.Action, req.ID = "deleteRecording", a[0]
	case "storage":
		if len(a) == 0 {
			return out.Encode(state.Settings)
		}
		if len(a) < 3 {
			return errors.New("storage CAP_MiB RESERVE_MiB SLOTS [FOLDER]")
		}
		settings := state.Settings
		cap, e1 := strconv.ParseInt(a[0], 10, 40)
		reserve, e2 := strconv.ParseInt(a[1], 10, 40)
		slots, e3 := strconv.Atoi(a[2])
		if err := errors.Join(e1, e2, e3); err != nil {
			return err
		}
		settings.StorageCapBytes, settings.FreeSpaceReserveBytes, settings.Concurrency = cap<<20, reserve<<20, slots
		if len(a) > 3 {
			settings.Folder = strings.Join(a[3:], " ")
		}
		req.Action, req.Settings = "recordingSettings", &settings
	case "record":
		if len(a) == 1 {
			a = []string{".", a[0]}
		}
		if len(a) < 2 {
			return errors.New("record STATION MINUTES [TITLE]")
		}
		s, err := r.station(a[0])
		if err != nil {
			return err
		}
		mins, err := strconv.Atoi(a[1])
		if err != nil || mins < 1 || mins > 720 {
			return errors.New("duration must be 1 to 720 minutes")
		}
		if len(a) > 2 {
			s.Label = strings.Join(a[2:], " ")
		}
		req.Action, req.Minutes, req.Schedule = "startRecording", mins, &s
	case "schedule", "edit", "preview":
		var id string
		if name == "edit" {
			if len(a) == 0 {
				return errors.New("edit needs a schedule ID")
			}
			id, a = a[0], a[1:]
		}
		s, err := r.draft(a)
		if err != nil {
			return err
		}
		if name == "edit" {
			for _, rule := range state.Schedules {
				if rule.ID == id {
					s.ID = id
					s.Enabled = rule.Enabled
				}
			}
			if s.ID == "" {
				return errors.New("unknown schedule")
			}
		}
		next, err := recording.PreviewSchedule(s, time.Now())
		if err != nil {
			return err
		}
		check, err := r.backend.Request(recording.Request{Action: "schedulePreflight", Schedule: &s})
		if err != nil {
			return err
		}
		if name == "preview" {
			return out.Encode(struct {
				Next      recording.Schedule
				Preflight *recording.SchedulePreflight
			}{next, check.Preflight})
		}
		if s.Enabled && next.NextCaptureEnd == "" {
			return errors.New("no upcoming recording window for this schedule")
		}
		if c := check.Preflight; c != nil {
			if c.Conflict != nil {
				fmt.Fprintln(os.Stderr, "Recording slot conflict at", c.Conflict.At, c.Conflict.Shows)
			}
			if c.LibraryBytes < c.EstimatedBytes || c.DiskChecked && c.DiskBytes < c.EstimatedBytes {
				fmt.Fprintln(os.Stderr, "Estimated recording exceeds available storage")
			}
		}
		req.Action, req.Schedule = "upsertSchedule", &s
	case "enable", "disable", "stop", "unschedule":
		if len(a) != 1 {
			return errors.New("specify exactly one ID")
		}
		req.ID = a[0]
		switch name {
		case "stop":
			req.Action = "stopRecording"
		case "unschedule":
			req.Action = "deleteSchedule"
		default:
			for _, s := range state.Schedules {
				if s.ID == req.ID {
					s.Enabled = name == "enable"
					req.Action, req.Schedule = "upsertSchedule", &s
					break
				}
			}
			if req.Schedule == nil {
				return errors.New("unknown schedule")
			}
		}
	}
	if _, err = r.backend.Request(req); err != nil {
		return err
	}
	updated, err := snapshot()
	if err != nil {
		return err
	}
	switch name {
	case "storage":
		return out.Encode(updated.Settings)
	case "sleep":
		return out.Encode(updated.SleepProtection)
	case "stop", "record", "delete-recording":
		return out.Encode(updated.Recordings)
	default:
		return out.Encode(updated.Schedules)
	}
}
