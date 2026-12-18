//go:build gio && !yakker_portable

package main

import "testing"

func TestWindowsListeningTrayPreference(t *testing.T) {
	p := testPanel(t)
	p.CloseToTray = true
	if !p.listeningState().CloseToTray {
		t.Fatal("listening update reset tray behavior")
	}
}
