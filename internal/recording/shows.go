package recording

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"time"
)

// Show identity belongs to a frozen occurrence, never to a label or station
// alone. Parent links cover indexes written before occurrence keys were saved.
// Virtual parent nodes keep siblings together when their original file is gone.
func recordingShowIDs(records []entry) map[string]string {
	parents := map[string]string{}
	var find func(string) string
	find = func(key string) string {
		parent, ok := parents[key]
		if !ok {
			parents[key] = key
			return key
		}
		if parent != key {
			parents[key] = find(parent)
		}
		return parents[key]
	}
	join := func(a, b string) {
		a, b = find(a), find(b)
		// Occurrence keys sort before IDs, so identity survives part deletion.
		if a > b {
			a, b = b, a
		}
		parents[b] = a
	}
	scope := func(r entry) string {
		return r.ScheduleID + "\x00" + r.StationID + "\x00" + r.PlannedStart + "\x00" + r.PlannedEnd + "\x00"
	}
	for _, r := range records {
		base := scope(r)
		key := base + "id:" + r.ID
		find(key)
		if r.Occurrence != "" {
			join(key, base+"0occurrence:"+r.Occurrence)
		}
		if r.ParentID != "" {
			join(key, base+"id:"+r.ParentID)
		}
	}
	ids := make(map[string]string, len(records))
	for _, r := range records {
		key := find(scope(r) + "id:" + r.ID)
		ids[r.ID] = fmt.Sprintf("show-%x", sha256.Sum256([]byte(key)))
	}
	return ids
}

// PlayablePartsAfter returns later, available parts of the same recovered show.
func PlayablePartsAfter(recordings []Recording, id string) []Recording {
	at := slices.IndexFunc(recordings, func(part Recording) bool { return part.ID == id })
	if at < 0 || recordings[at].ShowID == "" {
		return nil
	}
	current := recordings[at]
	var next []Recording
	for _, part := range recordings {
		if part.ShowID == current.ShowID && part.Playable && compareParts(current, part) < 0 {
			next = append(next, part)
		}
	}
	slices.SortFunc(next, compareParts)
	return next
}

func compareParts(a, b Recording) int {
	start := func(part Recording) time.Time {
		if part.StartedAt != "" {
			return parseTime(part.StartedAt)
		}
		return parseTime(part.PlannedStart)
	}
	if order := start(a).Compare(start(b)); order != 0 {
		return order
	}
	return cmp.Compare(a.ID, b.ID)
}

// Only these fields determine show grouping and chronological order. Audio
// availability, job state, bookmarks and progress are still read on every scan.
type showKey struct {
	id, schedule, station, start, end, occurrence, parent, started string
}

func groupKey(r *entry) showKey {
	return showKey{r.ID, r.ScheduleID, r.StationID, r.PlannedStart, r.PlannedEnd, r.Occurrence, r.ParentID, r.StartedAt}
}

type snapshotOrder struct {
	keys    []showKey
	indices []int
	shows   []string
}

func (o *snapshotOrder) update(rows []entry) {
	if len(o.keys) == len(rows) {
		valid := true
		for i := range rows {
			if groupKey(&rows[i]) != o.keys[i] {
				valid = false
				break
			}
		}
		if valid {
			return
		}
	}
	ids := recordingShowIDs(rows)
	n := len(rows)
	o.keys = make([]showKey, n)
	o.indices = make([]int, n)
	o.shows = make([]string, n)
	dates := make([]time.Time, n)
	for i := range rows {
		r := &rows[i]
		o.keys[i] = groupKey(r)
		o.indices[i] = i
		o.shows[i] = ids[r.ID]
		dates[i] = parseTime(cmp.Or(r.StartedAt, r.PlannedStart))
	}
	slices.SortStableFunc(o.indices, func(i, j int) int { return dates[j].Compare(dates[i]) })
}
