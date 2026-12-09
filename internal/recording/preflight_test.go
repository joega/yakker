package recording

import (
	"slices"
	"testing"
	"time"
)

func TestSchedulePreflightOvernightPaddingAndStorage(t *testing.T) {
	m, _, _ := engineFixture(t)
	settings := m.Snapshot().Settings
	settings.Concurrency = 1
	settings.StorageCapBytes = 3_000_000
	m.freeBytes = func(string) (int64, error) { return settings.FreeSpaceReserveBytes + 2_000_000, nil }
	if err := m.SetSettings(m.Snapshot().Revision, settings); err != nil {
		t.Fatal(err)
	}
	saved := rule("overnight")
	saved.Label = "Overnight show"
	saved.Kind, saved.Date = "once", "2030-01-05"
	saved.StartTime, saved.EndTime = "23:50", "00:00"
	saveRule(t, m, saved)
	draft := rule("draft")
	draft.Kind, draft.Date = "once", "2030-01-05"
	draft.Timezone = "America/New_York"
	draft.StartTime, draft.EndTime = "19:00", "19:20"
	draft.PreRollSeconds, draft.PostRollSeconds = 30, 60
	saveRule(t, m, draft)

	revision := m.Snapshot().Revision
	p, err := m.schedulePreflight(draft)
	if err != nil || p == nil || p.Conflict == nil {
		t.Fatalf("padding across midnight should conflict: %+v %v", p, err)
	}
	if p.Conflict.At != "2030-01-05T18:59:30-05:00" || !slices.Equal(p.Conflict.Shows, []string{"Overnight show"}) {
		t.Fatalf("wrong conflict time or participants: %+v", p.Conflict)
	}
	if p.EstimatedBytes != 3_870_000 || p.LibraryBytes != 3_000_000 || p.DiskBytes != 2_000_000 || !p.DiskChecked {
		t.Fatalf("wrong storage projection: %+v", p)
	}
	if m.Snapshot().Revision != revision {
		t.Fatal("preflight changed the schedule revision")
	}
	draft.PreRollSeconds = 0
	p, err = m.schedulePreflight(draft)
	if err != nil || p == nil || p.Conflict != nil {
		t.Fatalf("touching intervals and the existing version of the draft should not count: %+v %v", p, err)
	}
	draft.Enabled = false
	if p, err := m.schedulePreflight(draft); p != nil || err != nil {
		t.Fatalf("disabled draft produced preflight warnings: %+v %v", p, err)
	}
}

func TestSchedulePreflightChecksLaterWeeklyOccurrencesForSimultaneousUse(t *testing.T) {
	m, _, _ := engineFixture(t)
	settings := m.Snapshot().Settings
	settings.Concurrency = 2
	if err := m.SetSettings(m.Snapshot().Revision, settings); err != nil {
		t.Fatal(err)
	}
	early := rule("early")
	early.Kind, early.Date = "once", "2026-01-06"
	early.EndTime, early.Label = "10:30", "First show"
	late := early
	late.ID, late.Label, late.StartTime, late.EndTime = "late", "Second show", "10:30", "11:00"
	saveRule(t, m, early)
	saveRule(t, m, late)
	weekly := rule("")
	weekly.Weekdays = []int{1, 2}
	p, err := m.schedulePreflight(weekly)
	if err != nil || p == nil || p.Conflict != nil {
		t.Fatalf("non-simultaneous overlaps filled both slots: %+v %v", p, err)
	}

	early.PostRollSeconds = 30
	saveRule(t, m, early)
	p, err = m.schedulePreflight(weekly)
	if err != nil || p == nil || p.Conflict == nil || p.Conflict.At != "2026-01-06T10:30:00Z" ||
		!slices.Equal(p.Conflict.Shows, []string{"First show", "Second show"}) {
		t.Fatalf("conflict on the second weekly occurrence was missed: %+v %v", p, err)
	}
}

func TestSchedulePreflightCountsActiveManualCapture(t *testing.T) {
	m, _, _ := engineFixture(t)
	settings := m.Snapshot().Settings
	settings.Concurrency = 1
	if err := m.SetSettings(m.Snapshot().Revision, settings); err != nil {
		t.Fatal(err)
	}
	manual := rule("")
	manual.Label = "Manual capture"
	if err := m.StartNow(m.Snapshot().Revision, manual, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	draft := rule("")
	draft.StartTime, draft.EndTime = "09:03", "09:20"
	p, err := m.schedulePreflight(draft)
	if err != nil || p == nil || p.Conflict == nil || !slices.Equal(p.Conflict.Shows, []string{"Manual capture"}) {
		t.Fatalf("active capture was omitted: %+v %v", p, err)
	}
}
