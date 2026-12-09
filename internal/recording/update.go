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
	if m.config.Now().Before(m.handoffUntil) {
		return "Recording mode is changing. Try again shortly."
	}
	return m.idleHoldLocked("updating")
}

func (m *Manager) idleHoldLocked(operation string) string {
	if len(m.jobs) > 0 {
		return "Finish active recordings before " + operation + "."
	}
	for _, r := range m.state.Recordings {
		if r.Resume {
			if operation == "updating" {
				return "Recording recovery is pending. Update after it finishes."
			}
			return "Recording recovery is pending. Try again after it finishes."
		}
	}
	now := m.config.Now()
	for _, s := range m.state.Schedules {
		if !s.Enabled {
			continue
		}
		next := preview(s, now)
		if next.NextCaptureStart != "" && !parseTime(next.NextCaptureStart).After(now.Add(3*time.Minute)) {
			if operation == "updating" {
				return "A recording starts within three minutes. Update after it finishes."
			}
			return "A recording starts within three minutes. Try again after it finishes."
		}
	}
	return ""
}

func (m *Manager) reserveHandoff() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.schedulerReserved(m.config.Now()) {
		return errors.New("The recording scheduler is busy. Try again shortly.")
	}
	if hold := m.idleHoldLocked("switching recording modes"); hold != "" {
		return errors.New(hold)
	}
	m.handoffUntil = m.config.Now().Add(time.Minute)
	m.readinessAt = time.Time{}
	m.notify()
	return nil
}

func (m *Manager) releaseHandoff() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.handoffUntil = time.Time{}
	m.readinessAt = time.Time{}
	m.notify()
}

func (m *Manager) schedulerReserved(now time.Time) bool {
	return now.Before(m.updateUntil) || now.Before(m.handoffUntil)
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
