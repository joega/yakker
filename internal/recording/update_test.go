package recording

import (
	"testing"
	"time"
)

func TestUpdateReservationProtectsSchedulerAndExpires(t *testing.T) {
	m, now, count := engineFixture(t)
	if err := m.ReserveUpdate(); err != nil {
		t.Fatal(err)
	}
	if err := m.UpsertSchedule(m.Snapshot().Revision, rule("blocked")); err == nil {
		t.Fatal("edited scheduler during update")
	}
	if err := m.StartNow(m.Snapshot().Revision, rule("blocked"), time.Minute); err == nil {
		t.Fatal("started recording during update")
	}
	// Even a scheduler tick reaching a due row cannot start a capture while the
	// gate is held. The lease automatically releases after a lost worker.
	s := rule("due")
	s.StartTime = "09:00"
	s.EndTime = "09:10"
	m.mu.Lock()
	m.state.Schedules = []Schedule{s}
	m.mu.Unlock()
	*now = now.Add(5 * time.Second)
	tick(m)
	if *count != 0 {
		t.Fatal("scheduler crossed update gate")
	}
	*now = now.Add(26 * time.Second)
	tick(m)
	if *count != 1 {
		t.Fatal("lost worker left scheduler blocked", *count)
	}
}
func TestUpdateReservationRejectsActiveAndNearCaptures(t *testing.T) {
	t.Run("active", func(t *testing.T) {
		m, _, _ := engineFixture(t)
		if err := m.StartNow(m.Snapshot().Revision, rule("live"), time.Minute); err != nil {
			t.Fatal(err)
		}
		if err := m.ReserveUpdate(); err == nil {
			t.Fatal("reserved while recording")
		}
	})
	t.Run("near", func(t *testing.T) {
		m, _, _ := engineFixture(t)
		s := rule("near")
		s.StartTime = "09:01"
		saveRule(t, m, s)
		if err := m.ReserveUpdate(); err == nil {
			t.Fatal("reserved before near capture")
		}
	})
	t.Run("padded", func(t *testing.T) {
		m, _, _ := engineFixture(t)
		s := rule("padded")
		s.StartTime = "09:05"
		s.PreRollSeconds = 240
		saveRule(t, m, s)
		if err := m.ReserveUpdate(); err == nil {
			t.Fatal("ignored pre-roll")
		}
	})
	t.Run("release", func(t *testing.T) {
		m, _, _ := engineFixture(t)
		if err := m.ReserveUpdate(); err != nil {
			t.Fatal(err)
		}
		m.ReleaseUpdate()
		if err := m.UpsertSchedule(m.Snapshot().Revision, rule("later")); err != nil {
			t.Fatal(err)
		}
	})
}

func TestUpdateHoldIsReadOnlyAndMatchesReservationBoundary(t *testing.T) {
	m, now, _ := engineFixture(t)
	s := rule("soon")
	s.StartTime = "09:05"
	s.PreRollSeconds = 60
	saveRule(t, m, s)
	if hold := m.UpdateHold(); hold != "" {
		t.Fatal("held too early", hold)
	}
	if !m.updateUntil.IsZero() {
		t.Fatal("preflight reserved the scheduler")
	}
	*now = now.Add(time.Minute)
	if hold := m.UpdateHold(); hold == "" {
		t.Fatal("three-minute boundary not held")
	}
	if !m.updateUntil.IsZero() {
		t.Fatal("hold inspection changed scheduler")
	}
	if err := m.ReserveUpdate(); err == nil {
		t.Fatal("reservation disagrees with preflight")
	}
	m.mu.Lock()
	m.state.Schedules[0].Enabled = false
	m.mu.Unlock()
	if hold := m.UpdateHold(); hold != "" {
		t.Fatal("disabled schedule holds update", hold)
	}
}
