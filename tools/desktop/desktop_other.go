//go:build gio && (!linux || yakker_portable)

package main

import (
	"context"
	"errors"
	"time"
)

// Keep text paths and the built-in palettes usable before a target
// provides a native chooser, notifications or a theme source.
const nativeFiles = false
const recordingAlerts = false

func choose(context.Context, string, string, string) (string, error) {
	return "", errors.New("no native file chooser")
}
func showInFolder(context.Context, string) error { return errors.New("no native file manager") }

type themeSource struct{}

func platformTheme() themeSource                { return themeSource{} }
func (themeSource) refresh(time.Time, *palette) {}
func (themeSource) name() string                { return "System" }
