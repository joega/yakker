//go:build gio && !windows && (!darwin || yakker_portable)

package main

// Preserve Linux's session-only levels and automatic Omarchy palette.
type platformPreferences struct {
	Background string `json:",omitempty"`
}

func (*panel) restoreListening()                     {}
func (p *panel) listeningState() platformPreferences { return p.platformPreferences }
func (*panel) flushListening() error                 { return nil }
