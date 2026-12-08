package recording

import (
	"errors"
	"time"
)

// UpdateHold checks eligibility without reserving or changing scheduler state.
// The same policy is checked again under the scheduler lock at reservation.
func (m *Manager) UpdateHold() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.updateHoldLocked()
}
func (m *Manager) updateHoldLocked() string {
	if m.closed || m.readOnly {
		return "Recording status is unavailable. Restart Yakker before updating."
	}
	if len(m.jobs) > 0 {
		return "Finish active recordings before updating."
	}
	for _, r := range m.state.Recordings {
		if r.Resume {
			return "Recording recovery is pending. Update after it finishes."
		}
	}
	now := m.config.Now()
	for _, s := range m.state.Schedules {
		if !s.Enabled {
			continue
		}
		next := preview(s, now)
		if next.NextCaptureStart != "" && !parseTime(next.NextCaptureStart).After(now.Add(3*time.Minute)) {
			return "A recording starts within three minutes. Update after it finishes."
		}
	}
	return ""
}

// ReserveUpdate atomically closes the scheduling gate only while idle. A short
// lease recovers automatically if the detached updater dies before restarting.
func (m *Manager) ReserveUpdate() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if hold := m.updateHoldLocked(); hold != "" {
		return errors.New(hold)
	}
	m.updateUntil = m.config.Now().Add(30 * time.Second)
	m.readinessAt = time.Time{}
	m.notify()
	return nil
}
func (m *Manager) ReleaseUpdate() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updateUntil = time.Time{}
	m.readinessAt = time.Time{}
	m.notify()
}
