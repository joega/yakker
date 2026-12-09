package recording

import (
	"slices"
	"strings"
	"time"
)

const preflightDays = 14

type SchedulePreflight struct {
	EstimatedBytes int64            `json:"estimatedBytes"`
	LibraryBytes   int64            `json:"libraryBytes"`
	DiskBytes      int64            `json:"diskBytes"`
	DiskChecked    bool             `json:"diskChecked"`
	Concurrency    int              `json:"concurrency"`
	Conflict       *CaptureConflict `json:"conflict,omitempty"`
}

type CaptureConflict struct {
	At    string   `json:"at"`
	Shows []string `json:"shows"`
}

type captureWindow struct {
	start, end time.Time
	label      string
}

func captureOccurrences(rule Schedule, from, to time.Time) []occurrence {
	if !rule.Enabled {
		return nil
	}
	loc, err := time.LoadLocation(rule.Timezone)
	if err != nil {
		return nil
	}
	if rule.Kind == "once" {
		day, err := time.Parse("2006-01-02", rule.Date)
		if err != nil {
			return nil
		}
		o := occurrenceOn(rule, day)
		if o.Reason == "" && o.captureStart().Before(to) && o.captureEnd().After(from) {
			return []occurrence{o}
		}
		return nil
	}
	// Include the previous local day for overnight captures and the next
	// local day for starts padded across midnight.
	localFrom, localTo := from.In(loc), to.In(loc)
	day := time.Date(localFrom.Year(), localFrom.Month(), localFrom.Day(), 12, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
	last := time.Date(localTo.Year(), localTo.Month(), localTo.Day(), 12, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	var occurrences []occurrence
	for ; !day.After(last); day = day.AddDate(0, 0, 1) {
		if chosenDay(rule, day) {
			o := occurrenceOn(rule, day)
			if o.Reason == "" && o.captureStart().Before(to) && o.captureEnd().After(from) {
				occurrences = append(occurrences, o)
			}
		}
	}
	return occurrences
}

func firstCaptureConflict(start, end time.Time, windows []captureWindow, limit int, loc *time.Location) *CaptureConflict {
	type boundary struct {
		at    time.Time
		index int
		start bool
	}
	var boundaries []boundary
	for i, w := range windows {
		if w.start.Before(end) && w.end.After(start) {
			at := w.start
			if at.Before(start) {
				at = start
			}
			boundaries = append(boundaries, boundary{at, i, true}, boundary{w.end, i, false})
		}
	}
	slices.SortStableFunc(boundaries, func(a, b boundary) int {
		if a.at.Equal(b.at) && a.start != b.start {
			if a.start {
				return 1
			}
			return -1
		}
		return a.at.Compare(b.at)
	})
	active := map[int]bool{}
	for _, event := range boundaries {
		if !event.start {
			delete(active, event.index)
			continue
		}
		active[event.index] = true
		if len(active) == limit {
			shows := make([]string, 0, limit)
			for i := range active {
				shows = append(shows, windows[i].label)
			}
			slices.Sort(shows)
			return &CaptureConflict{At: event.at.In(loc).Format(time.RFC3339), Shows: shows}
		}
	}
	return nil
}

func (m *Manager) schedulePreflight(draft Schedule) (*SchedulePreflight, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.config.Now()
	next, err := PreviewSchedule(draft, now)
	if err != nil || next.NextCaptureStart == "" {
		return nil, err
	}
	loc, _ := time.LoadLocation(next.Timezone)
	through := now.AddDate(0, 0, preflightDays)
	// Check even a one-off far in the future. For weekly drafts, still
	// include the next valid occurrence if a clock change puts it past the horizon.
	draftEnd := parseTime(next.NextCaptureEnd)
	if draftEnd.After(through) {
		through = draftEnd
	}
	from := now
	if draft.Kind == "once" && parseTime(next.NextCaptureStart).After(now) {
		from, through = parseTime(next.NextCaptureStart), draftEnd
	}
	drafts := captureOccurrences(next, from, through)
	if draft.ID != "" {
		drafts = slices.DeleteFunc(drafts, func(o occurrence) bool { return m.state.Seen[o.Key] })
	}
	if len(drafts) == 0 {
		return &SchedulePreflight{}, nil
	}
	through = drafts[len(drafts)-1].captureEnd()
	settings := m.state.Settings
	padded := drafts[0].captureEnd().Sub(drafts[0].captureStart())
	result := &SchedulePreflight{
		EstimatedBytes: int64(padded/time.Second) * (captureBitsPerSecond / 8),
		LibraryBytes:   max(0, settings.StorageCapBytes-m.usedLocked()),
		Concurrency:    settings.Concurrency,
	}
	if parent, err := writableRecordingParent(settings.Folder); err == nil {
		if free, err := m.freeBytes(parent); err == nil {
			result.DiskBytes = max(0, free-settings.FreeSpaceReserveBytes)
			result.DiskChecked = true
		}
	}

	var windows []captureWindow
	for _, rule := range m.state.Schedules {
		if rule.ID == draft.ID {
			continue
		}
		label := rule.Label
		if strings.TrimSpace(label) == "" {
			label = rule.StationName
		}
		for _, o := range captureOccurrences(rule, from, through) {
			if !m.state.Seen[o.Key] {
				windows = append(windows, captureWindow{o.captureStart(), o.captureEnd(), label})
			}
		}
	}
	// Active jobs retain their original window even when a rule is edited,
	// paused, or deleted. A queued recovery may also need the same slot.
	for _, rec := range m.state.Recordings {
		job := m.jobs[rec.ID]
		if (job == nil && !rec.Resume) || (job != nil && job.stopping && !job.resume) {
			continue
		}
		label := rec.Label
		if strings.TrimSpace(label) == "" {
			label = rec.StationName
		}
		windows = append(windows, captureWindow{rec.captureStart(), rec.captureEnd(), label})
	}
	for _, o := range drafts {
		start := o.captureStart()
		if start.Before(now) {
			start = now
		}
		if result.Conflict = firstCaptureConflict(start, o.captureEnd(), windows, settings.Concurrency, loc); result.Conflict != nil {
			break
		}
	}
	return result, nil
}
