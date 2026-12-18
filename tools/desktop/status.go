//go:build gio && linux && !yakker_portable

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// One expiring marker per recording owner, so stopping one library cannot
// clear another's indicator. Only a deadline is visible to the shell.
type captureMarker struct{ path string }

func (m *captureMarker) publish(active bool, now time.Time) {
	if !active {
		if m.path != "" {
			if err := os.Remove(m.path); err == nil || os.IsNotExist(err) {
				m.path = ""
			}
		}
		return
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(dir) {
		return
	}
	tmp, err := os.CreateTemp(dir, ".yakker-status-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(strconv.FormatInt(now.Add(15*time.Second).UnixMilli(), 10))
	if closeErr := tmp.Close(); err != nil || closeErr != nil {
		return
	}
	path := m.path
	if path == "" {
		path = filepath.Join(dir, "yakker-active-"+strings.TrimPrefix(filepath.Base(tmp.Name()), ".yakker-status-")+".lease")
	}
	if os.Rename(tmp.Name(), path) == nil {
		m.path = path
	}
}
