package recording

import "time"

type Settings struct {
	Folder                string `json:"folder"`
	StorageCapBytes       int64  `json:"storageCapBytes"`
	FreeSpaceReserveBytes int64  `json:"freeSpaceReserveBytes"`
	Concurrency           int    `json:"concurrency"`
}

type Schedule struct {
	ID               string `json:"id"`
	Kind             string `json:"kind,omitempty"`
	Date             string `json:"date,omitempty"`
	Label            string `json:"label"`
	StationID        string `json:"stationId"`
	StationName      string `json:"stationName"`
	StreamURL        string `json:"streamUrl"`
	Weekdays         []int  `json:"weekdays"`
	StartTime        string `json:"startTime"`
	EndTime          string `json:"endTime"`
	Timezone         string `json:"timezone"`
	Enabled          bool   `json:"enabled"`
	NextStart        string `json:"nextStart"`
	NextEnd          string `json:"nextEnd"`
	PreRollSeconds   int    `json:"preRollSeconds,omitempty"`
	PostRollSeconds  int    `json:"postRollSeconds,omitempty"`
	NextCaptureStart string `json:"nextCaptureStart,omitempty"`
	NextCaptureEnd   string `json:"nextCaptureEnd,omitempty"`
}

type Recording struct {
	ID              string  `json:"id"`
	ScheduleID      string  `json:"scheduleId"`
	Label           string  `json:"label"`
	StationID       string  `json:"stationId"`
	StationName     string  `json:"stationName"`
	PlannedStart    string  `json:"plannedStart"`
	PlannedEnd      string  `json:"plannedEnd"`
	CaptureStart    string  `json:"captureStart,omitempty"`
	CaptureEnd      string  `json:"captureEnd,omitempty"`
	StartedAt       string  `json:"startedAt"`
	EndedAt         string  `json:"endedAt"`
	Status          string  `json:"status"`
	Reason          string  `json:"reason"`
	Bytes           int64   `json:"bytes"`
	DurationSeconds float64 `json:"durationSeconds"`
	ResumePosition  float64 `json:"resumePosition"`
	Folder          string  `json:"folder"`
	Filename        string  `json:"filename"`
	ParentID        string  `json:"parentId,omitempty"`
	// ShowID is derived for snapshots; the index retains the original occurrence.
	ShowID            string     `json:"showId,omitempty"`
	LastPlayedAt      string     `json:"lastPlayedAt,omitempty"`
	PlaybackCompleted bool       `json:"playbackCompleted,omitempty"`
	Playable          bool       `json:"playable"`
	Bookmarks         []Bookmark `json:"bookmarks,omitempty"`
}

type Bookmark struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Position float64 `json:"position"`
}

type Clip struct {
	ID                string  `json:"id"`
	Title             string  `json:"title"`
	Path              string  `json:"path"`
	CreatedAt         string  `json:"createdAt"`
	DurationSeconds   float64 `json:"durationSeconds"`
	Bytes             int64   `json:"bytes"`
	ModifiedAt        string  `json:"modifiedAt"`
	AudioSHA256       string  `json:"audioSha256,omitempty"`
	StationName       string  `json:"stationName"`
	SourceRecordingID string  `json:"sourceRecordingId,omitempty"`
	SourceTitle       string  `json:"sourceTitle,omitempty"`
	SourceStart       float64 `json:"sourceStart"`
	Playable          bool    `json:"playable,omitempty"`
	CanLocate         bool    `json:"canLocate,omitempty"`
}

// Older indexes have only the program interval. Keep their timing unchanged.
func (r Recording) captureStart() time.Time {
	if r.CaptureStart != "" {
		return parseTime(r.CaptureStart)
	}
	return parseTime(r.PlannedStart)
}
func (r Recording) captureEnd() time.Time {
	if r.CaptureEnd != "" {
		return parseTime(r.CaptureEnd)
	}
	return parseTime(r.PlannedEnd)
}

type Snapshot struct {
	// RecorderUpdate is computed by the Desktop owner and travels over its
	// private GUI pipe. It is not persisted or part of the service protocol.
	RecorderUpdate         string         `json:"-"`
	ClipVersion            string         `json:"clipVersion,omitempty"`
	SchedulerReadiness     string         `json:"schedulerReadiness"`
	SleepProtection        string         `json:"sleepProtection"`
	SleepProtectionEnabled bool           `json:"sleepProtectionEnabled"`
	Metadata               MetadataStatus `json:"metadata"`
	LocalTimezone          string         `json:"localTimezone"`
	Revision               int64          `json:"revision"`
	Settings               Settings       `json:"settings"`
	Schedules              []Schedule     `json:"schedules"`
	Recordings             []Recording    `json:"recordings"`
	Clips                  []Clip         `json:"clips,omitempty"`
	LibraryError           string         `json:"libraryError,omitempty"`
	Available              bool           `json:"available"`
	Error                  string         `json:"error"`
	UsedBytes              int64          `json:"usedBytes"`
	ActiveCount            int            `json:"activeCount"`
}

type Config struct {
	Backend                                 CaptureBackend
	DataDir, DefaultFolder, FFmpeg, FFprobe string
	PollInterval, StopGrace                 time.Duration
	Now                                     func() time.Time
	// CheckOwnership runs under the index lock, before reading the index.
	CheckOwnership func() error
}
