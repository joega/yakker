//go:build gio && !windows

package main

// Preserve Linux's session-only levels and automatic Omarchy palette.
type platformPreferences struct{}

func (*panel) restoreListening()                   {}
func (*panel) listeningState() platformPreferences { return platformPreferences{} }
func (*panel) flushListening() error               { return nil }
