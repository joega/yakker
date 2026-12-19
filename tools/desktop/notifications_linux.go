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

// Freedesktop image-data has wire type (iiibiiay). Send the pixels with
// the notice so a notification can outlive the recorder that posted it.
type notificationImage struct {
	Width, Height, RowStride int32
	Alpha                    bool
	Bits, Channels           int32
	RGBA                     []byte
}

func notificationHints() map[string]dbus.Variant {
	hints := map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant(desktopID)}
	const size = 128
	if img := waveformPixels(size); img != nil {
		hints["image-data"] = dbus.MakeVariant(notificationImage{size, size, int32(img.Stride), true, 8, 4, img.Pix})
	}
	return hints
}

func sendRecordingNotice(ctx context.Context, bus *dbus.Conn, msg notice, hints map[string]dbus.Variant) error {
	call, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	obj := bus.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	return obj.CallWithContext(call, "org.freedesktop.Notifications.Notify", 0,
		"Yakker", uint32(0), desktopID, msg.title, html.EscapeString(msg.body), []string{}, hints, int32(-1)).Err
}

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
			if msgs := updates(last, next, prefs); len(msgs) > 0 && ctx.Err() == nil && os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
				if bus, err := dbus.SessionBus(); err == nil {
					hints := notificationHints()
					for _, msg := range msgs {
						if sendRecordingNotice(ctx, bus, msg, hints) != nil {
							break
						}
					}
				}
			}
			last = next
		}
	}()
	return func() { cancel(); <-done }
}
