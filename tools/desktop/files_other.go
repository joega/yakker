//go:build gio && ((!linux && !windows && (!darwin || ios)) || yakker_portable)

package main

import (
	"context"
	"errors"
)

const nativeFiles = false
const recordingAlerts = false

func choose(context.Context, string, string, string, bool) (string, error) {
	return "", errors.New("no native file chooser")
}
func showInFolder(context.Context, string) error { return errors.New("no native file manager") }
