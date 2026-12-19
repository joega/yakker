//go:build gio && windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

func downloadDirectory() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
}

// Preserve the same Internet origin Explorer expects on a downloaded ZIP.
func markDownloaded(path string) error {
	return os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0600)
}
