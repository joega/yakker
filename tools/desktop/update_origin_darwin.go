//go:build gio && darwin

package main

import (
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// Leave the normal Gatekeeper assessment in place when Finder extracts the ZIP.
func markDownloaded(path string) error {
	value := fmt.Sprintf("0083;%x;Yakker;", time.Now().Unix())
	return unix.Setxattr(path, "com.apple.quarantine", []byte(value), 0)
}
