package recording

import (
	"errors"
	"time"
)

// ReserveUpdate atomically closes the scheduling gate only while idle. A short
// lease recovers automatically if the detached updater dies before restarting.
func (m *Manager) ReserveUpdate() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.readOnly {
		return errors.New("recording status is unavailable; restart Yakker before updating")
	}
	if len(m.jobs) > 0 {
		return errors.New("finish active recordings before updating")
	}
	now := m.config.Now()
	for _, r := range m.state.Recordings {
		if r.Resume {
			return errors.New("recording recovery is pending; try updating later")
		}
	}
	for _, s := range m.state.Schedules {
		if !s.Enabled {
			continue
		}
		next := preview(s, now)
		if next.NextCaptureStart != "" && parseTime(next.NextCaptureStart).Before(now.Add(3*time.Minute)) {
			return errors.New("a recording starts within three minutes; update after it finishes")
		}
	}
	m.updateUntil = now.Add(30 * time.Second)
	return nil
}
func (m *Manager) ReleaseUpdate() { m.mu.Lock(); defer m.mu.Unlock(); m.updateUntil = time.Time{} }
