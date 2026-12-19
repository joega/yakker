//go:build gio

package main

import (
	"errors"
	"os/exec"
	"runtime"
)

// Only open the official list on an explicit click. The stable widget
// manages its own beta channel and rollback receipt.
func openReleases() error {
	const releases = "https://github.com/joega/yakker/releases"
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", releases)
	case "darwin":
		cmd = exec.Command("/usr/bin/open", releases)
	default:
		cmd = exec.Command("xdg-open", releases)
	}
	if err := cmd.Start(); err != nil {
		return errors.New("Visit github.com/joega/yakker/releases to check for updates")
	}
	go cmd.Wait()
	return nil
}
