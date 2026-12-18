//go:build gio && !yakker_portable

package main

type platformPreferences struct {
	CloseToTray   bool                  `json:",omitempty"`
	AlertsEnabled bool                  `json:",omitempty"`
	Listening     *listeningPreferences `json:",omitempty"`
}
