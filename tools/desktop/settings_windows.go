//go:build gio

package main

type platformPreferences struct {
	CloseToTray bool                  `json:",omitempty"`
	Listening   *listeningPreferences `json:",omitempty"`
}
