//go:build gio && !windows

package main

import (
	"os"
	"path/filepath"
)

func downloadDirectory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Downloads"), nil
}
