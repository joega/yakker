//go:build gio && !yakker_portable

package main

type platformPreferences struct {
	Listening *listeningPreferences `json:",omitempty"`
}
