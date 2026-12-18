//go:build gio && !yakker_portable

package main

import (
	"context"
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/joega/yakker/internal/recording"
)

func init() { watchNotices = recordingNotices }

const recordingAlerts = true

// Only the recording owner posts notifications, including in -recorder mode.
// Baseline the existing library and tolerate desktops without a notification bus.
func recordingNotices(ctx context.Context, m *recording.Manager, dir string) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	last := m.NoticeSnapshot(nil)
	go func() {
		defer close(done)
		var marker captureMarker
		defer marker.publish(false, time.Time{})
		marker.publish(last.ActiveCount > 0, time.Now())
		tick := time.NewTicker(3 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			next := m.NoticeSnapshot(&last)
			marker.publish(next.ActiveCount > 0, time.Now())
			if next.Recordings == nil {
				continue
			}
			var prefs preferences
			if b, err := recording.ReadPrivateFile(filepath.Join(dir, "desktop.json"), maxPreferencesBytes); err == nil {
				_ = json.Unmarshal(b, &prefs)
			}
			for _, msg := range updates(last, next, prefs) {
				if ctx.Err() != nil || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
					break
				}
				bus, err := dbus.SessionBus()
				if err != nil {
					break
				}
				call, stop := context.WithTimeout(ctx, time.Second)
				obj := bus.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
				err = obj.CallWithContext(call, "org.freedesktop.Notifications.Notify", 0, "Yakker", uint32(0), "audio-x-generic", msg.title, html.EscapeString(msg.body), []string{}, map[string]dbus.Variant{}, int32(-1)).Err
				stop()
				if err != nil {
					break
				}
			}
			last = next
		}
	}()
	return func() { cancel(); <-done }
}
