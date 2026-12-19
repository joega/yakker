package recording

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// CaptureJob owns one recording part. Stop is safe to call repeatedly
// and returns after the result is available on Done.
type CaptureJob interface {
	Done() <-chan CaptureResult
	Stop()
}
type captureJob = CaptureJob

// CaptureBackend supplies in-process recording and validation. A nil backend
// keeps the original FFmpeg and FFprobe behavior for the desktop controller.
type CaptureBackend interface {
	Start(context.Context, CaptureOptions) (CaptureJob, error)
	Probe(context.Context, string) (CaptureResult, error)
}

type activeJob struct {
	capture   captureJob
	discard   func()
	bookmarks []Bookmark
	reason    string
	resume    bool
	stopping  bool
	completed bool
}

type Manager struct {
	order                  snapshotOrder
	mu                     sync.Mutex
	config                 Config
	state                  diskState
	path                   string
	indexLock              *os.File
	readOnly, closed       bool
	err                    string
	libraryError           string
	dependencyError        string
	updates                chan struct{}
	stop, done             chan struct{}
	closeOnce              sync.Once
	closeErr               error
	jobs                   map[string]*activeJob
	lastNow                time.Time
	updateUntil            time.Time
	handoffUntil           time.Time
	startCapture           func(context.Context, CaptureOptions) (captureJob, error)
	freeBytes              func(string) (int64, error)
	persist                func(string, diskState) error
	metadata               MetadataStatus
	lastMetadataBackup     time.Time
	restorePlan            *metadataRestorePlan
	clipVersion            string
	newestMetadataSnapshot string
	newestMetadataOriginal string
	schedulerReadiness     string
	readinessAt            time.Time
	sleepEnabled           bool
	sleepFailed            bool
	sleepRequest           *sleepRequest
	sleepLease             sleepLease
	inhibit                func(context.Context) (sleepLease, error)
}

func Open(config Config) (*Manager, error) {
	if config.Now == nil {
		config.Now = time.Now
	}
	if config.PollInterval <= 0 {
		config.PollInterval = time.Second
	}
	if config.StopGrace <= 0 {
		config.StopGrace = 3 * time.Second
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	config.DataDir, err = DataDirectory(config.DataDir)
	if err != nil {
		return nil, err
	}
	if config.DefaultFolder == "" {
		config.DefaultFolder = filepath.Join(home, "Music", "Yakker")
	}
	if config.FFmpeg == "" {
		config.FFmpeg = "ffmpeg"
	}
	if config.FFprobe == "" {
		config.FFprobe = "ffprobe"
	}
	m := &Manager{config: config, path: filepath.Join(config.DataDir, "recordings.json"), updates: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}), jobs: map[string]*activeJob{}, lastNow: config.Now()}
	m.startCapture = func(ctx context.Context, o CaptureOptions) (captureJob, error) { return StartCapture(ctx, o) }
	if config.Backend != nil {
		m.startCapture = config.Backend.Start
	}
	m.persist = persistState
	m.inhibit = inhibitSleep
	m.freeBytes = availableBytes
	m.state = diskState{Version: 1, Revision: 1, Settings: Settings{Folder: config.DefaultFolder, StorageCapBytes: 5 << 30, FreeSpaceReserveBytes: 1 << 30, Concurrency: 3}, Schedules: []Schedule{}, Recordings: []entry{}, Seen: map[string]bool{}, RuleFrom: map[string]string{}, Cursor: timestamp(m.lastNow)}
	if err = validateSettings(m.state.Settings); err != nil {
		return nil, err
	}
	m.indexLock, err = lockFile(config.DataDir, "recordings.lock")
	if err != nil {
		return nil, err
	}
	if config.CheckOwnership != nil {
		if err = config.CheckOwnership(); err != nil {
			_ = m.indexLock.Close()
			return nil, err
		}
	}
	loaded, loadErr := loadState(m.path)
	if loadErr == nil {
		m.state = loaded
	} else if !errors.Is(loadErr, os.ErrNotExist) {
		m.readOnly = true
		m.err = indexError(loadErr)
	} else {
		err = persistState(m.path, m.state)
		if err != nil {
			m.readOnly = true
			m.err = indexError(err)
		}
	}
	if !m.readOnly {
		if err := m.loadLibrary(); err != nil {
			m.libraryError = "Clip and bookmark metadata is unavailable. Restore it from a metadata backup."
			if loaded.Version == libraryIndexVersion {
				m.readOnly, m.err = true, indexError(err)
			}
		}
	}
	m.metadata = MetadataStatus{Backups: []MetadataBackup{}, Keep: metadataKeep}
	if err := m.refreshMetadataLocked(); err != nil {
		m.metadata.Error = err.Error()
	}
	if !m.readOnly {
		if m.libraryError == "" && len(m.state.Clips) > 0 {
			m.fingerprintLegacyClips()
		}
		m.automaticMetadataLocked(true)
		m.recoverLocked()
	}
	if config.Backend == nil {
		m.dependencyError = checkDependencies(context.Background(), config.FFmpeg, config.FFprobe)
	}
	go m.run()
	return m, nil
}

func (m *Manager) Updates() <-chan struct{} { return m.updates }
func (m *Manager) notify() {
	select {
	case m.updates <- struct{}{}:
	default:
	}
}
func (m *Manager) fail(err error) {
	m.err = err.Error()
	m.readinessAt = time.Time{}
	m.notify()
}
func (m *Manager) persistenceFailed(s diskState, err error) error {
	if errors.Is(err, errIndexFull) {
		// Capacity rejection happens before any disk replacement. Keep deletion
		// available so the user can make room, while stopping further media growth.
		for _, job := range m.jobs {
			m.stopForStorage(job, "recording history index is full")
		}
		m.fail(err)
		return err
	}
	var committed committedWriteError
	if errors.As(err, &committed) {
		m.state = s
	}
	m.readOnly = true
	m.fail(errors.New(err.Error() + ". Repair the metadata location and reopen the plugin"))
	// A recorder must not keep writing media once its durable transitions can
	// no longer be saved. Stop/reap in parallel without holding the state lock.
	jobs := make(map[string]*activeJob, len(m.jobs))
	captures := make([]captureJob, 0, len(m.jobs))
	for id, job := range m.jobs {
		jobs[id] = job
		job.discardBacklog()
		captures = append(captures, job.capture)
		job.stopping = true
	}
	if len(jobs) > 0 {
		go func() {
			var wg sync.WaitGroup
			for _, capture := range captures {
				wg.Add(1)
				go func(c captureJob) { defer wg.Done(); c.Stop() }(capture)
			}
			wg.Wait()
			m.mu.Lock()
			defer m.mu.Unlock()
			for id, job := range jobs {
				if m.jobs[id] == job {
					delete(m.jobs, id)
				}
			}
			m.syncSleepLocked()
			m.notify()
		}()
	}
	return err
}
func (m *Manager) commit(s diskState) error {
	s.Revision = m.state.Revision + 1
	if err := m.persistRecordingIndex(s); err != nil {
		return m.persistenceFailed(s, err)
	}
	forceBackup := s.Version != m.state.Version || s.Settings != m.state.Settings || !bytes.Equal(mustMetadataJSON(s.Schedules), mustMetadataJSON(m.state.Schedules)) || len(s.Recordings) != len(m.state.Recordings) || len(s.Clips) != len(m.state.Clips)
	if !forceBackup {
		for i := range s.Recordings {
			if s.Recordings[i].Status != m.state.Recordings[i].Status {
				forceBackup = true
				break
			}
		}
	}
	m.state = s
	m.restorePlan, m.metadata.Preview = nil, nil
	m.automaticMetadataLocked(forceBackup)
	m.err = ""
	m.readinessAt = time.Time{}
	m.notify()
	return nil
}
func (m *Manager) writable(revision int64) error {
	if m.config.Now().Before(m.handoffUntil) {
		return errors.New("Recording mode is changing. Try again shortly.")
	}
	if m.config.Now().Before(m.updateUntil) {
		return errors.New("Yakker is restarting for an update; try again shortly")
	}
	if m.closed {
		return errors.New("recording manager is closed")
	}
	if m.readOnly {
		return errors.New(m.err)
	}
	if revision != m.state.Revision {
		return errors.New("recording state changed; refresh and try again")
	}
	return nil
}

func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Snapshot{Revision: m.state.Revision, Settings: m.state.Settings, Schedules: []Schedule{}, Recordings: make([]Recording, 0, len(m.state.Recordings)), Available: !m.readOnly && !m.closed && m.dependencyError == "", Error: m.err, ActiveCount: len(m.jobs), LocalTimezone: machineTimezone()}
	m.refreshReadinessLocked(m.config.Now())
	s.SchedulerReadiness, s.SleepProtection = m.schedulerReadiness, m.sleepStatusLocked()
	s.SleepProtectionEnabled = m.sleepEnabled
	s.Metadata = m.metadata
	s.LibraryError = m.libraryError
	s.Metadata.Writable = !m.readOnly && !m.closed
	s.Metadata.Backups = append([]MetadataBackup{}, m.metadata.Backups...)
	if m.metadata.Preview != nil {
		preview := *m.metadata.Preview
		s.Metadata.Preview = &preview
	}
	if s.Error == "" {
		s.Error = m.dependencyError
	}
	for _, r := range m.state.Schedules {
		r.Weekdays = append([]int{}, r.Weekdays...)
		s.Schedules = append(s.Schedules, preview(r, m.config.Now()))
	}
	var scan folderScan
	defer scan.close()
	m.order.update(m.state.Recordings)
	for _, i := range m.order.indices {
		r := m.state.Recordings[i]
		rec := r.Recording
		rec.Bookmarks = append([]Bookmark(nil), rec.Bookmarks...)
		rec.ShowID = m.order.shows[i]
		rec.Playable = false
		if info, _, err := scan.info(r); err == nil {
			rec.Bytes = info.Size()
			s.UsedBytes += info.Size()
			rec.Playable = r.Status != "recording" && r.DurationSeconds > 0 && info.Size() > 0
			if r.Status == "missing" && rec.Playable {
				rec.Status = "partial"
				rec.Reason = "Retained audio is available again"
			}
		} else if r.Filename != "" && (r.Status == "complete" || r.Status == "partial" || r.Status == "missing") {
			rec.Status, rec.Bytes, rec.Reason = "missing", 0, "Recording audio is currently unavailable"
		}
		if r.Status == "recording" && m.readOnly && m.jobs[r.ID] == nil {
			rec.Status = "partial"
			rec.Reason = "Capture stopped because recording metadata could not be saved"
		}
		s.Recordings = append(s.Recordings, rec)
	}
	if len(m.state.Clips) > 0 {
		if m.clipVersion == "" {
			m.clipVersion = newID()
		}
		s.ClipVersion = m.clipVersion
	}
	for _, clip := range m.state.Clips {
		clip.Playable = clip.audioAvailable()
		clip.CanLocate = clip.AudioSHA256 != ""
		clip.Path, clip.ModifiedAt, clip.AudioSHA256 = "", "", ""
		s.Clips = append(s.Clips, clip)
	}
	sort.SliceStable(s.Clips, func(i, j int) bool {
		return parseTime(s.Clips[i].CreatedAt).After(parseTime(s.Clips[j].CreatedAt))
	})
	return s
}

func (m *Manager) SetSettings(revision int64, settings Settings) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(revision); err != nil {
		return err
	}
	if err := validateSettings(settings); err != nil {
		return err
	}
	s := m.state.clone()
	s.Settings = settings
	return m.commit(s)
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("system random source unavailable")
	}
	return hex.EncodeToString(b[:])
}

func (m *Manager) UpsertSchedule(revision int64, schedule Schedule) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(revision); err != nil {
		return err
	}
	if schedule.ID == "" {
		schedule.ID = newID()
	}
	if schedule.Timezone == "" {
		schedule.Timezone = machineTimezone()
	}
	if err := validateSchedule(schedule); err != nil {
		return err
	}
	schedule.Weekdays = append([]int{}, schedule.Weekdays...)
	sort.Ints(schedule.Weekdays)
	schedule.NextStart = ""
	schedule.NextEnd = ""
	schedule.NextCaptureStart, schedule.NextCaptureEnd = "", ""
	s := m.state.clone()
	found := false
	for i, r := range s.Schedules {
		if r.ID == schedule.ID {
			s.Schedules[i] = schedule
			found = true
			break
		}
	}
	if !found {
		if len(s.Schedules) >= maxSchedules {
			return boundsError("schedule", maxSchedules)
		}
		s.Schedules = append(s.Schedules, schedule)
		s.RuleFrom[schedule.ID] = timestamp(m.config.Now())
	}
	// An edit takes effect from now; re-enabling a rule must not backfill the
	// intervals during which it was disabled. Already running jobs own snapshots.
	s.RuleFrom[schedule.ID] = timestamp(m.config.Now())
	return m.commit(s)
}

// StartNow starts an independent capture without adding a schedule.
func (m *Manager) StartNow(revision int64, station Schedule, duration time.Duration) error {
	return m.startNow(revision, station, duration, nil)
}

// StartBuffered takes ownership of the input only on success. Minutes
// describes future airtime, independent of the amount of retained history.
func (m *Manager) StartBuffered(q Request, input *BufferedCapture) error {
	if m.config.Backend == nil || q.Schedule == nil || q.Minutes < 1 || q.Minutes > 720 || input == nil || input.Source == nil || input.Frames <= 0 || input.Frames > 1800*48000 {
		return errors.New("invalid buffered recording")
	}
	copyInput := *input
	copyInput.Bookmarks = append([]Bookmark(nil), input.Bookmarks...)
	for i := range copyInput.Bookmarks {
		copyInput.Bookmarks[i].ID = newID()
	}
	if err := validateBookmarks(copyInput.Bookmarks, float64(input.Frames)/48000, libraryIndexVersion); err != nil {
		return err
	}
	sort.SliceStable(copyInput.Bookmarks, func(i, j int) bool { return copyInput.Bookmarks[i].Position < copyInput.Bookmarks[j].Position })
	return m.startNow(q.Revision, *q.Schedule, time.Duration(q.Minutes)*time.Minute, &copyInput)
}

func (m *Manager) startNow(revision int64, station Schedule, duration time.Duration, input *BufferedCapture) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(revision); err != nil {
		return err
	}
	if duration < time.Minute || duration > 12*time.Hour {
		return errors.New("recordings must last between 1 minute and 12 hours")
	}
	if !identifier.MatchString(station.StationID) || !textOK(station.StationName, 256) || strings.TrimSpace(station.StationName) == "" || !textOK(station.Label, 256) || !validStreamURL(station.StreamURL) {
		return errors.New("invalid recording station")
	}
	station.ID = newID()
	now := m.config.Now()
	start := now
	if input != nil {
		start = now.Add(-time.Duration(input.Frames) * time.Second / 48000)
	}
	return m.startWithAudioLocked(station, occurrence{Key: station.ID + ":" + now.UTC().Format("2006-01-02"), Start: start, End: now.Add(duration)}, now, "", input)
}

// SetPlaybackPosition checkpoints progress without invalidating editing drafts.
func (m *Manager) SetPlaybackPosition(id string, seconds float64) error {
	return m.SetPlaybackProgress(id, seconds, false)
}

// SetPlaybackProgress distinguishes an unstarted part from one that finished.
// Playback bookmarks do not change the scheduler's optimistic revision.
func (m *Manager) SetPlaybackProgress(id string, seconds float64, completed bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("recording manager is closed")
	}
	if m.readOnly {
		return errors.New(m.err)
	}
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return errors.New("invalid playback position")
	}
	s := m.state.clone()
	for i := range s.Recordings {
		r := &s.Recordings[i]
		if r.ID != id {
			continue
		}
		if r.Deleting || r.Status == "recording" {
			return errors.New("recording is not available for playback")
		}
		seconds = math.Max(0, math.Min(seconds, r.DurationSeconds))
		if completed {
			seconds = 0
		}
		r.ResumePosition = seconds
		r.PlaybackCompleted = completed
		// Keep ordering deterministic even for rapid switches or a clock correction.
		playedAt := m.config.Now().UTC().Truncate(time.Millisecond)
		for _, other := range s.Recordings {
			if previous := parseTime(other.LastPlayedAt); !playedAt.After(previous) {
				playedAt = previous.Add(time.Millisecond)
			}
		}
		r.LastPlayedAt = playedAt.Format(time.RFC3339Nano)
		if err := m.checkpointLocked(s); err != nil {
			return err
		}
		m.notify()
		return nil
	}
	return errors.New("recording not found")
}

func (m *Manager) DeleteSchedule(revision int64, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(revision); err != nil {
		return err
	}
	s := m.state.clone()
	for i, r := range s.Schedules {
		if r.ID == id {
			s.Schedules = append(s.Schedules[:i], s.Schedules[i+1:]...)
			delete(s.RuleFrom, id)
			return m.commit(s)
		}
	}
	return errors.New("schedule not found")
}

// This reason is already durable in the v1 recording index while a
// stopped encoder is draining. Preserve its meaning across upgrades.
const userStopReason = "stopped by user"

func (m *Manager) StopRecording(revision int64, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(revision); err != nil {
		return err
	}
	job, ok := m.jobs[id]
	if !ok {
		return errors.New("recording is not active")
	}
	s := m.state.clone()
	for i := range s.Recordings {
		if s.Recordings[i].ID == id {
			s.Recordings[i].Reason = userStopReason
			s.Recordings[i].Resume = false
		}
	}
	if err := m.commit(s); err != nil {
		return err
	}
	m.requestStop(job, userStopReason, false)
	return nil
}

func (m *Manager) DeleteRecording(revision int64, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(revision); err != nil {
		return err
	}
	if _, ok := m.jobs[id]; ok {
		return errors.New("stop an active recording before deleting it")
	}
	s := m.state.clone()
	for i, r := range s.Recordings {
		if r.ID == id {
			s.Recordings[i].Deleting = true
			if err := m.commit(s); err != nil {
				return err
			}
			if err := removeManaged(r); err != nil {
				m.fail(err)
				return err
			}
			s = m.state.clone()
			s.Recordings = append(s.Recordings[:i], s.Recordings[i+1:]...)
			return m.commit(s)
		}
	}
	return errors.New("recording not found")
}

func (m *Manager) RecordingPath(id string) (Recording, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.state.Recordings {
		if r.ID == id {
			if r.Deleting || r.Status == "recording" {
				return r.Recording, "", errors.New("recording is not available for playback")
			}
			_, path, err := managedInfo(r)
			if err != nil {
				return r.Recording, "", errors.New("recording audio is missing or unsafe")
			}
			return r.Recording, path, nil
		}
	}
	return Recording{}, "", errors.New("recording not found")
}

// Normal stops finish encoding queued history, which can mean minutes of
// audio. On storage failure discard the backlog even when a graceful stop
// is already draining. The encoder still finalizes its retained pages.
func (j *activeJob) discardBacklog() {
	if j.discard != nil {
		go j.discard()
		j.discard = nil
	}
}

func (m *Manager) stopForStorage(job *activeJob, reason string) {
	job.discardBacklog()
	m.requestStop(job, reason, false)
}

func (m *Manager) requestStop(job *activeJob, reason string, resume bool) {
	if job.stopping {
		if !resume && reason != "" {
			job.reason = reason
			job.resume = false
		}
		return
	}
	job.stopping = true
	job.reason = reason
	job.resume = resume
	go job.capture.Stop()
}

func (m *Manager) run() {
	defer close(m.done)
	ticker := time.NewTicker(m.config.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-ticker.C:
			m.mu.Lock()
			if !m.closed && !m.readOnly {
				m.tickLocked()
			}
			m.refreshReadinessLocked(m.config.Now())
			m.mu.Unlock()
		}
	}
}

func (m *Manager) Close() error {
	m.closeOnce.Do(func() {
		defer m.indexLock.Close()
		m.mu.Lock()
		m.closed = true
		close(m.stop)
		m.mu.Unlock()
		<-m.done
		m.mu.Lock()
		jobs := make(map[string]*activeJob, len(m.jobs))
		for id, j := range m.jobs {
			if !j.stopping {
				j.reason = "plugin stopped"
				j.resume = true
				j.stopping = true
			}
			jobs[id] = j
		}
		m.mu.Unlock()
		var wg sync.WaitGroup
		for _, j := range jobs {
			wg.Add(1)
			go func(j *activeJob) { defer wg.Done(); j.capture.Stop() }(j)
		}
		wg.Wait()
		m.mu.Lock()
		defer m.mu.Unlock()
		m.releaseSleepLocked()
		for id, j := range jobs {
			result := <-j.capture.Done()
			if err := m.finishLocked(id, j, result); err != nil {
				m.closeErr = err
			}
		}
		if !m.readOnly {
			s := m.state.clone()
			if now := m.config.Now(); now.After(parseTime(s.Cursor)) {
				s.Cursor = timestamp(now)
			}
			pruneSeen(&s)
			if err := m.commit(s); err != nil {
				m.closeErr = err
			}
		}
		m.notify()
	})
	return m.closeErr
}

func (m *Manager) usedLocked() int64 {
	var used int64
	for _, r := range m.state.Recordings {
		if info, _, err := managedInfo(r); err == nil {
			used += info.Size()
		} else if r.Status != "missing" && r.Status != "missed" {
			used += r.Bytes
		}
	}
	return used
}

func (m *Manager) tickLocked() {
	if m.schedulerReserved(m.config.Now()) {
		m.lastNow = m.config.Now()
		return
	}
	if m.closed || m.readOnly {
		return
	}
	now := m.config.Now()
	if len(m.jobs) == 0 {
		work := false
		for _, rule := range m.state.Schedules {
			if rule.Enabled {
				work = true
				break
			}
		}
		if !work {
			for _, row := range m.state.Recordings {
				if row.Resume {
					work = true
					break
				}
			}
		}
		if !work {
			m.lastNow = now
			return
		}
	}
	if err := m.compactLocked(); err != nil {
		return
	}
	gap := now.Round(0).Sub(m.lastNow.Round(0))
	threshold := 5 * time.Second
	if m.config.PollInterval*4 > threshold {
		threshold = m.config.PollInterval * 4
	}
	if gap > threshold || gap < -2*time.Second {
		for _, j := range m.jobs {
			m.requestStop(j, "wall clock or suspend interruption", true)
		}
	}
	m.lastNow = now
	for id, j := range m.jobs {
		select {
		case result := <-j.capture.Done():
			if err := m.finishLocked(id, j, result); err != nil {
				return
			}
		default:
		}
	}
	if m.usedLocked() >= m.state.Settings.StorageCapBytes {
		for _, j := range m.jobs {
			m.stopForStorage(j, "library storage cap reached")
		}
	}
	for id, j := range m.jobs {
		for _, r := range m.state.Recordings {
			if r.ID != id {
				continue
			}
			if !now.Before(r.captureEnd()) {
				m.requestStop(j, "", false)
			}
			if _, _, err := managedInfo(r); err != nil {
				m.stopForStorage(j, "recording file became unavailable")
			}
			free, err := m.freeBytes(r.Folder)
			if err != nil {
				m.stopForStorage(j, "cannot inspect recording free space")
			} else if free <= m.state.Settings.FreeSpaceReserveBytes {
				m.stopForStorage(j, "free-space reserve reached")
			}
		}
	}
	// Persisted resume intent creates a separate, linked remainder segment.
	for _, r := range append([]entry{}, m.state.Recordings...) {
		if !r.Resume {
			continue
		}
		if _, ok := m.jobs[r.ID]; ok {
			continue
		}
		if r.ResumeAfter != "" && now.Before(parseTime(r.ResumeAfter)) && now.Before(r.captureEnd()) {
			continue
		}
		if now.Before(r.captureEnd()) && !now.Before(r.captureStart()) {
			rule := Schedule{ID: r.ScheduleID, Label: r.Label, StationID: r.StationID, StationName: r.StationName, StreamURL: r.StreamURL}
			o := occurrence{Key: r.Occurrence, Start: parseTime(r.PlannedStart), End: parseTime(r.PlannedEnd), CaptureStart: r.captureStart(), CaptureEnd: r.captureEnd()}
			if err := m.startLocked(rule, o, now, r.ID); err != nil {
				m.fail(err)
				return
			}
		} else if !now.Before(r.captureEnd()) {
			s := m.state.clone()
			for i := range s.Recordings {
				if s.Recordings[i].ID == r.ID {
					s.Recordings[i].Resume = false
				}
			}
			if err := m.commit(s); err != nil {
				return
			}
		}
	}
	enabled := false
	for _, s := range m.state.Schedules {
		if s.Enabled {
			enabled = true
			break
		}
	}
	if !enabled && len(m.jobs) == 0 {
		return
	}
	if err := m.boundCatchupLocked(now); err != nil {
		m.fail(err)
		return
	}
	if err := m.scheduleLocked(now); err != nil {
		m.fail(err)
		return
	}
	// Checkpoint a bounded clock window without writing every poll.
	if now.After(parseTime(m.state.Cursor).Add(time.Minute)) {
		s := m.state.clone()
		s.Cursor = timestamp(now)
		pruneSeen(&s)
		if err := m.persistRecordingIndex(s); err != nil {
			m.persistenceFailed(s, err)
			return
		}
		m.state = s
	}
	if len(m.jobs) > 0 {
		m.notify()
	}
}

func (m *Manager) scheduleLocked(now time.Time) error {
	for _, rule := range m.state.Schedules {
		if !rule.Enabled {
			continue
		}
		loc, _ := time.LoadLocation(rule.Timezone)
		from := parseTime(m.state.Cursor)
		created := parseTime(m.state.RuleFrom[rule.ID])
		if from.Before(created) {
			from = created
		}
		if from.After(now) {
			continue
		}
		localFrom, localNow := from.In(loc), now.In(loc)
		day := time.Date(localFrom.Year(), localFrom.Month(), localFrom.Day(), 12, 0, 0, 0, loc).AddDate(0, 0, -1)
		last := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 12, 0, 0, 0, loc).AddDate(0, 0, 1)
		for scanned := 0; !day.After(last); scanned++ {
			if scanned > maxOccurrences {
				return boundsError("scheduler catch-up days", maxOccurrences)
			}
			if chosenDay(rule, day) {
				o := occurrenceOn(rule, day)
				if !o.captureStart().After(now) && !o.captureEnd().Before(created) && (!o.captureEnd().Before(from) || o.captureStart().After(from)) && !m.state.Seen[o.Key] {
					if err := m.startLocked(rule, o, now, ""); err != nil {
						return err
					}
				}
			}
			day = day.AddDate(0, 0, 1)
		}
	}
	return nil
}

func (m *Manager) startLocked(rule Schedule, o occurrence, now time.Time, parent string) error {
	return m.startWithAudioLocked(rule, o, now, parent, nil)
}

func (m *Manager) startWithAudioLocked(rule Schedule, o occurrence, now time.Time, parent string, input *BufferedCapture) error {
	if len(m.state.Recordings) >= maxRecordings {
		return boundsError("recording history", maxRecordings)
	}
	if !m.state.Seen[o.Key] && len(m.state.Seen) >= maxOccurrences {
		return boundsError("occurrence ledger", maxOccurrences)
	}
	r := entry{Recording: Recording{ID: newID(), ScheduleID: rule.ID, Label: rule.Label, StationID: rule.StationID, StationName: rule.StationName, PlannedStart: timestamp(o.Start), PlannedEnd: timestamp(o.End), CaptureStart: timestamp(o.captureStart()), CaptureEnd: timestamp(o.captureEnd()), Status: "recording", Folder: m.state.Settings.Folder, ParentID: parent}, StreamURL: rule.StreamURL, Occurrence: o.Key}
	reason := o.Reason
	if reason == "" && m.dependencyError != "" {
		reason = m.dependencyError
	}
	if reason == "" && !now.Before(o.captureEnd()) {
		reason = "scheduled interval elapsed while plugin was unavailable"
	}
	if reason == "" && len(m.jobs) >= m.state.Settings.Concurrency {
		reason = "simultaneous recording limit reached"
	}
	// An entire rewind prefix may be encoded in a few scheduler ticks.
	// Estimate the immediate cost using the same nominal VBR rate as
	// schedule preflight. The periodic checks still guard actual usage.
	var prefixBytes int64
	if input != nil {
		prefixBytes = (input.Frames*(captureBitsPerSecond/8) + 47999) / 48000
	}
	if reason == "" && m.usedLocked() >= m.state.Settings.StorageCapBytes-prefixBytes {
		reason = "library storage cap reached"
	}
	if reason == "" {
		if err := os.MkdirAll(r.Folder, 0700); err != nil {
			reason = "recording folder is unavailable or unwritable"
		} else if free, err := m.freeBytes(r.Folder); err != nil {
			reason = "cannot inspect recording free space"
		} else if free <= m.state.Settings.FreeSpaceReserveBytes+prefixBytes {
			reason = "free-space reserve reached"
		}
	}
	if reason != "" {
		if input != nil {
			return errors.New(reason)
		}
		r.Status = "missed"
		r.Reason = reason
		r.EndedAt = timestamp(now)
	} else {
		r.Filename = r.ID + ".partial"
		r.StartedAt = timestamp(now)
		if input != nil {
			r.StartedAt = timestamp(o.Start)
		} else if now.Sub(o.captureStart()) > 2*time.Second {
			r.Reason = "started after scheduled beginning"
			if o.captureStart().Before(o.Start) {
				r.Reason = "started after capture window began"
			}
		}
	}
	s := m.state.clone()
	if parent != "" {
		for i := range s.Recordings {
			if s.Recordings[i].ID == parent {
				r.Failures = s.Recordings[i].Failures
				s.Recordings[i].Resume = false
				s.Recordings[i].ResumeAfter = ""
			}
		}
	}
	s.Recordings = append(s.Recordings, r)
	s.Seen[o.Key] = true
	if err := m.commit(s); err != nil {
		return err
	}
	if reason != "" {
		return nil
	}
	// Persist the identity before creating media or launching any process.
	job, err := m.startCapture(context.Background(), CaptureOptions{Buffered: input, FFmpeg: m.config.FFmpeg, FFprobe: m.config.FFprobe, URL: r.StreamURL, Path: filepath.Join(r.Folder, r.Filename), End: o.captureEnd(), StopGrace: m.config.StopGrace})
	if err != nil {
		s = m.state.clone()
		i := len(s.Recordings) - 1
		s.Recordings[i].Status = "error"
		s.Recordings[i].Reason = "cannot start recording encoder"
		s.Recordings[i].EndedAt = timestamp(now)
		commitErr := m.commit(s)
		if input != nil {
			return errors.Join(err, commitErr)
		}
		return commitErr
	}
	m.jobs[r.ID] = &activeJob{capture: job}
	if input != nil {
		m.jobs[r.ID].bookmarks = input.Bookmarks
		m.jobs[r.ID].discard = input.Source.Close
	}
	m.readinessAt = time.Time{}
	m.syncSleepLocked()
	m.notify()
	return nil
}

func (m *Manager) finishLocked(id string, job *activeJob, result CaptureResult) error {
	job.completed = true
	m.readinessAt = time.Time{}
	m.syncSleepLocked()
	if m.readOnly {
		delete(m.jobs, id)
		m.notify()
		return errors.New(m.err)
	}
	s := m.state.clone()
	found := -1
	for i := range s.Recordings {
		if s.Recordings[i].ID == id {
			found = i
			break
		}
	}
	if found < 0 {
		return errors.New("active recording missing from index")
	}
	r := &s.Recordings[found]
	now := m.config.Now()
	endedAt := result.EndedAt
	if endedAt.IsZero() {
		endedAt = now
	}
	r.EndedAt = timestamp(endedAt)
	if !result.StartedAt.IsZero() {
		r.StartedAt = timestamp(result.StartedAt)
		if result.StartedAt.Sub(r.captureStart()) > 2*time.Second && r.Reason == "" {
			r.Reason = "started after scheduled beginning"
			if r.captureStart().Before(parseTime(r.PlannedStart)) {
				r.Reason = "started after capture window began"
			}
		}
	}
	early := endedAt.Before(r.captureEnd().Add(-2 * time.Second))
	r.Bytes = result.Bytes
	r.DurationSeconds = result.DurationSeconds
	r.Resume = job.resume
	if job.reason != "" {
		r.Reason = job.reason
	}
	if errors.Is(result.Err, errCaptureStopTimeout) || errors.Is(result.Err, errCaptureEncoderFailed) {
		const warning = "recording could not finish cleanly; ending audio may be missing"
		if r.Reason == "" {
			r.Reason = warning
		} else {
			r.Reason += "; " + warning
		}
	} else if errors.Is(result.Err, errCaptureReaderTimeout) {
		const warning = "stream reader stalled; saved audio was finalized but the ending may be incomplete"
		if r.Reason == "" {
			r.Reason = warning
		} else {
			r.Reason += "; " + warning
		}
	} else if result.Err != nil && r.Reason == "" {
		r.Reason = "stream or encoder interrupted"
	}
	if job.reason == "" && early && now.Before(r.captureEnd()) {
		// Unexpected EOF and stream/encoder failures retry at most twice, while
		// explicit user/storage/lifecycle stops keep their own resume policy.
		r.Failures++
		if r.Failures < 3 {
			r.Resume = true
			r.ResumeAfter = timestamp(now.Add(time.Duration(r.Failures) * time.Second))
		} else {
			r.Resume = false
			r.Reason = "stream interrupted; recording retry limit reached"
		}
	}
	if result.Bytes > 0 && result.DurationSeconds > 0 {
		r.Status = "complete"
		if r.Reason != "" || early {
			r.Status = "partial"
			if r.Reason == "" {
				r.Reason = "recording ended before scheduled end"
				if r.captureEnd().After(parseTime(r.PlannedEnd)) {
					r.Reason = "recording ended before capture window finished"
				}
			}
		}
		if info, path, err := managedInfo(*r); err == nil && info.Size() > 0 {
			if filepath.Ext(path) == ".partial" {
				if err = finalizeFile(path, filepath.Join(r.Folder, r.ID+".opus")); err != nil {
					r.Status = "partial"
					r.Reason = "could not finalize recording filename"
				} else {
					r.Filename = r.ID + ".opus"
				}
			} else {
				r.Filename = r.ID + ".opus"
			}
		} else {
			r.Status = "missing"
			r.Reason = "recorded audio file is missing or unsafe"
		}
	} else {
		r.Status = "error"
		if r.Reason == "" {
			r.Reason = "recording produced no recoverable audio"
		}
	}
	// Bookmarks live in a separate index. Write them first so a normal
	// scheduler commit cannot report success while leaving them only in RAM.
	// On recovery, loadLibrary filters offsets against the actual duration.
	if len(job.bookmarks) > 0 && (r.Status == "complete" || r.Status == "partial") {
		for _, mark := range job.bookmarks {
			if mark.Position <= r.DurationSeconds {
				r.Bookmarks = append(r.Bookmarks, mark)
			}
		}
		if len(r.Bookmarks) > 0 {
			s.Version = libraryIndexVersion
			_, library := splitLibrary(s)
			if m.libraryError != "" || len(mustMetadataJSON(s)) > maxIndexBytes || m.writeLibrary(library) != nil {
				r.Bookmarks = nil
				r.Reason = strings.TrimPrefix(r.Reason+"; could not save live bookmarks", "; ")
			}
		}
	}
	// Retain the active runtime until the durable transition succeeds. Its Done
	// result is cached by replacing the completed capture below on write failure.
	if err := m.commit(s); err != nil {
		job.capture = &finishedCapture{result: result, done: resultChannel(result)}
		return err
	}
	delete(m.jobs, id)
	return nil
}

type finishedCapture struct {
	result CaptureResult
	done   chan CaptureResult
}

func resultChannel(r CaptureResult) chan CaptureResult {
	c := make(chan CaptureResult, 1)
	c <- r
	close(c)
	return c
}
func (c *finishedCapture) Done() <-chan CaptureResult { return c.done }
func (c *finishedCapture) Stop()                      {}

func (m *Manager) recoverLocked() {
	s := m.state.clone()
	changed := false
	for i := 0; i < len(s.Recordings); i++ {
		r := &s.Recordings[i]
		if r.Deleting {
			if err := removeManaged(*r); err != nil {
				m.fail(err)
				continue
			}
			s.Recordings = append(s.Recordings[:i], s.Recordings[i+1:]...)
			i--
			changed = true
			continue
		}
		if r.Filename == "" {
			continue
		}
		info, path, err := managedInfo(*r)
		if err != nil {
			wasRecording := r.Status == "recording" && r.Reason != userStopReason
			if r.Status != "missing" {
				r.Status = "missing"
				r.Reason = "recorded audio file is missing or unsafe"
				r.Resume = wasRecording || r.Resume
				changed = true
			}
			continue
		}
		if r.Status == "recording" {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			var result CaptureResult
			var probeErr error
			if m.config.Backend != nil {
				result, probeErr = m.config.Backend.Probe(ctx, path)
			} else {
				result, probeErr = ProbeRecording(ctx, m.config.FFprobe, path)
			}
			cancel()
			r.Status = "partial"
			r.Resume = r.Reason != userStopReason
			if r.Resume {
				r.Reason = "plugin interrupted; recovered retained audio"
			}
			// Recovery happens after the reader died. Its restart/probe time is
			// not the capture end. Preserve a durable end if present; otherwise
			// leave it unknown instead of inventing audio coverage during downtime.
			r.Bytes = info.Size()
			r.DurationSeconds = result.DurationSeconds
			if probeErr != nil || result.DurationSeconds <= 0 {
				r.Status = "error"
				r.Reason = "interrupted output could not be validated"
			}
			if filepath.Ext(path) == ".opus" {
				r.Filename = r.ID + ".opus"
			}
			changed = true
		}
	}
	if changed {
		if err := m.commit(s); err != nil {
			m.readOnly = true
			m.fail(err)
		}
	}
}

func finalizeFile(partial, final string) error {
	f, err := os.OpenFile(partial, syncAudioAccess, 0)
	if err != nil {
		return err
	}
	if err = errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	if err = PublishAudio(partial, final); err != nil {
		return err
	}
	return syncAudioDirectory(final)
}

func (m *Manager) compactLocked() error {
	cutoff := parseTime(m.state.Cursor).UTC().AddDate(0, 0, -3).Format("2006-01-02")
	eligible := false
	for key := range m.state.Seen {
		if _, date, ok := strings.Cut(key, ":"); ok && date < cutoff {
			eligible = true
			break
		}
	}
	if !eligible {
		return nil
	}
	s := m.state.clone()
	if !pruneSeen(&s) {
		return nil
	}
	return m.checkpointLocked(s)
}

func (m *Manager) checkpointLocked(s diskState) error {
	if err := m.persistRecordingIndex(s); err != nil {
		return m.persistenceFailed(s, err)
	}
	m.state = s
	return nil
}

func (m *Manager) boundCatchupLocked(now time.Time) error {
	from := parseTime(m.state.Cursor)
	boundary := now.Add(-7 * 24 * time.Hour)
	if !boundary.After(from) {
		return nil
	}
	// A one-time rule has exactly one interval; preserve its actual missed
	// occurrence even when the general weekly catch-up window is bounded.
	for _, rule := range m.state.Schedules {
		if !rule.Enabled || rule.Kind != "once" {
			continue
		}
		day, _ := time.Parse("2006-01-02", rule.Date)
		o := occurrenceOn(rule, day)
		created := parseTime(m.state.RuleFrom[rule.ID])
		if o.Start.Before(boundary) && !o.End.Before(created) && (!o.End.Before(from) || o.Start.After(from)) && !m.state.Seen[o.Key] {
			if err := m.startLocked(rule, o, now, ""); err != nil {
				return err
			}
		}
	}
	s := m.state.clone()
	summaries := 0
	for _, rule := range s.Schedules {
		if !rule.Enabled || rule.Kind == "once" {
			continue
		}
		start := from
		if created := parseTime(s.RuleFrom[rule.ID]); created.After(start) {
			start = created
		}
		if !start.Before(boundary) {
			continue
		}
		if len(s.Recordings) >= maxRecordings {
			return boundsError("recording history", maxRecordings)
		}
		s.Recordings = append(s.Recordings, entry{Recording: Recording{ID: newID(), ScheduleID: rule.ID, Label: rule.Label, StationID: rule.StationID, StationName: rule.StationName, PlannedStart: timestamp(start), PlannedEnd: timestamp(boundary), EndedAt: timestamp(now), Status: "missed", Reason: "plugin unavailable for more than seven days; older missed intervals grouped in this row"}, StreamURL: rule.StreamURL, Occurrence: rule.ID + ":summary"})
		summaries++
	}
	s.Cursor = timestamp(boundary)
	pruneSeen(&s)
	if summaries > 0 {
		return m.commit(s)
	}
	return m.checkpointLocked(s)
}

// DependencyIssue checks the same default encoder and probe used by the recorder.
func DependencyIssue(ctx context.Context) string {
	return checkDependencies(ctx, "ffmpeg", "ffprobe")
}

// NoticeSnapshot reports capture transitions without probing audio files,
// previewing schedules or sorting the library. A nil row slice means reuse
// the last baseline. Always report activity to renew the shell's lease.
func (m *Manager) NoticeSnapshot(last *Snapshot) Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Snapshot{Revision: m.state.Revision, ActiveCount: len(m.jobs), Error: m.err}
	if s.Error == "" {
		s.Error = m.dependencyError
	}
	if last != nil && s.Revision == last.Revision && last.Error == s.Error && last.ActiveCount == s.ActiveCount {
		return s
	}
	s.Recordings = make([]Recording, 0, len(m.state.Recordings))
	for _, r := range m.state.Recordings {
		// Use only committed duration. Live progress must not wake idle
		// notification consumers or require probing the audio.
		rec := Recording{
			ID: r.ID, ParentID: r.ParentID, Status: r.Status, Reason: r.Reason,
			StationID: r.StationID, StationName: r.StationName, Label: r.Label,
			DurationSeconds: r.DurationSeconds,
		}
		if r.Status == "recording" && m.readOnly && m.jobs[r.ID] == nil {
			rec.Status = "partial"
			rec.Reason = "Capture stopped because recording metadata could not be saved"
		}
		s.Recordings = append(s.Recordings, rec)
	}
	return s
}
