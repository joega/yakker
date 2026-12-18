//go:build gio && ((!linux && !windows && (!darwin || ios)) || yakker_portable)

package main

// Media integration is optional. Playback and in-window controls remain active.
func startMedia(*panel) mediaPublisher { return nil }
