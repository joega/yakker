//go:build gio && !windows && (!darwin || yakker_portable)

package main

type platformPreferences struct {
	Background string                `json:",omitempty"`
	Listening  *listeningPreferences `json:",omitempty"`
}
