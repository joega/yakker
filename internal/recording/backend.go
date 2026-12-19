package recording

import (
	"errors"
	"time"
)

// Request is shared by the local recorder and the background service. The
// widget's controller still resolves station IDs and owns playback.
type Request struct {
	Action        string
	HistoryFrames int64      `json:",omitempty"`
	LiveBookmarks []Bookmark `json:",omitempty"`
	RetroSeconds  int64      `json:",omitempty"`
	MarkID        int64      `json:",omitempty"`
	Generation    uint64     `json:",omitempty"`
	Revision      int64
	ID            string
	Settings      *Settings
	Schedule      *Schedule
	Minutes       int
	Path          string
	BackupID      string
	Token         string
	Position      float64
	Completed     bool
	Enabled       bool
	Clip          *Clip
	Bookmark      *Bookmark
}

type Reply struct {
	ServiceDigest string `json:",omitempty"`
	Snapshot      *Snapshot
	Preview       *MetadataRestorePreview `json:",omitempty"`
	Preflight     *SchedulePreflight      `json:",omitempty"`
	Hold          string
	Recording     Recording
	Clip          Clip
	Path          string
}

type Backend interface {
	Request(Request) (Reply, error)
}

func (m *Manager) Request(req Request) (Reply, error) {
	var reply Reply
	switch req.Action {
	case "snapshot":
		snapshot := m.Snapshot()
		reply.Snapshot, reply.Hold = &snapshot, m.UpdateHold()
	case "recordingSleepProtection":
		m.SetSleepProtection(req.Enabled)
	case "schedulePreflight":
		if req.Schedule == nil {
			return reply, errors.New("Missing recording schedule")
		}
		var err error
		reply.Preflight, err = m.schedulePreflight(*req.Schedule)
		return reply, err
	case "reserveUpdate":
		return reply, m.ReserveUpdate()
	case "reserveHandoff":
		return reply, m.reserveHandoff()
	case "releaseHandoff":
		m.releaseHandoff()
	case "releaseUpdate":
		m.ReleaseUpdate()
	case "startRecording":
		if req.Schedule != nil {
			return reply, m.StartNow(req.Revision, *req.Schedule, time.Duration(req.Minutes)*time.Minute)
		}
		return reply, errors.New("Missing recording station")
	case "recordingSettings":
		if req.Settings != nil {
			return reply, m.SetSettings(req.Revision, *req.Settings)
		}
		return reply, errors.New("Missing recording settings")
	case "upsertSchedule":
		if req.Schedule != nil {
			return reply, m.UpsertSchedule(req.Revision, *req.Schedule)
		}
		return reply, errors.New("Missing recording schedule")
	case "deleteSchedule":
		return reply, m.DeleteSchedule(req.Revision, req.ID)
	case "stopRecording":
		return reply, m.StopRecording(req.Revision, req.ID)
	case "deleteRecording":
		return reply, m.DeleteRecording(req.Revision, req.ID)
	case "metadataBackup":
		return reply, m.MetadataBackup()
	case "metadataExport":
		return reply, m.MetadataExport(req.Path)
	case "metadataPreview":
		var err error
		reply.Preview, err = m.reviewMetadata(req.Path, req.BackupID)
		return reply, err
	case "metadataRestore":
		return reply, m.MetadataRestore(req.Token)
	case "playbackProgress":
		return reply, m.SetPlaybackProgress(req.ID, req.Position, req.Completed)
	case "recordingPath":
		var err error
		reply.Recording, reply.Path, err = m.RecordingPath(req.ID)
		return reply, err
	case "addClip":
		if req.Clip == nil {
			return reply, errors.New("Missing clip metadata")
		}
		return reply, m.AddClip(*req.Clip)
	case "clipPath":
		var err error
		reply.Clip, err = m.ClipPath(req.ID)
		return reply, err
	case "editClip":
		if req.Clip == nil {
			return reply, errors.New("Missing clip title")
		}
		return reply, m.editClip(req.Revision, req.ID, &req.Clip.Title, req.Path, req.Token)
	case "locateClip":
		return reply, m.LocateClip(req.Revision, req.ID, req.Path)
	case "removeClip":
		return reply, m.RemoveClip(req.Revision, req.ID)
	case "addBookmark":
		if req.Bookmark == nil {
			return reply, errors.New("Missing bookmark")
		}
		return reply, m.AddBookmark(req.ID, *req.Bookmark)
	case "removeBookmark":
		if req.Bookmark == nil {
			return reply, errors.New("Missing bookmark")
		}
		return reply, m.RemoveBookmark(req.Revision, req.ID, req.Bookmark.ID)
	default:
		return reply, errors.New("Unknown recording command")
	}
	return reply, nil
}
