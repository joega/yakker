package recording

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

func (m *Manager) readinessLocked(now time.Time) string {
	switch {
	case m.closed:
		return "unavailable"
	case m.readOnly:
		return "index"
	case m.dependencyError != "":
		return "tools"
	case now.Before(m.updateUntil):
		return "updating"
	}
	upcoming := false
	for _, rule := range m.state.Schedules {
		if !rule.Enabled || rule.Kind == "once" && m.state.Seen[rule.ID+":"+rule.Date] {
			continue
		}
		if preview(rule, now).NextCaptureStart != "" {
			upcoming = true
			break
		}
	}
	if !upcoming {
		return "idle"
	}
	if len(m.state.Recordings) >= maxRecordings || m.err == errIndexFull.Error() || len(m.state.Seen) >= maxOccurrences {
		return "history"
	}
	if m.err != "" {
		return "attention"
	}
	if m.usedLocked() >= m.state.Settings.StorageCapBytes {
		return "cap"
	}
	parent, err := writableRecordingParent(m.state.Settings.Folder)
	if err != nil {
		return "folder"
	}
	free, err := m.freeBytes(parent)
	if err != nil {
		return "folder"
	}
	if free <= m.state.Settings.FreeSpaceReserveBytes {
		return "space"
	}
	if len(m.jobs) >= m.state.Settings.Concurrency {
		return "busy"
	}
	return "ready"
}

// A new folder is normally created at capture time. Inspect the closest
// existing parent without creating anything during a readiness check.
func writableRecordingParent(path string) (string, error) {
	for {
		info, err := os.Stat(path)
		if err == nil {
			if !info.IsDir() {
				return "", errors.New("recording path is not a directory")
			}
			if err := unix.Faccessat(unix.AT_FDCWD, path, unix.W_OK|unix.X_OK, unix.AT_EACCESS); err != nil {
				return "", err
			}
			return path, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		// A dangling symlink cannot be made into a directory by MkdirAll.
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			return "", errors.New("recording path is unavailable")
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", errors.New("recording folder has no accessible parent")
		}
		path = parent
	}
}

// Recheck even when no recording is active so mounting a drive or freeing
// disk space updates the panel without editing a schedule.
func (m *Manager) refreshReadinessLocked(now time.Time) {
	if !m.readinessAt.IsZero() && now.Sub(m.readinessAt) >= 0 && now.Sub(m.readinessAt) < 5*time.Second {
		return
	}
	status := m.readinessLocked(now)
	m.readinessAt = now
	if status != m.schedulerReadiness {
		m.schedulerReadiness = status
		m.notify()
	}
}
