//go:build linux || darwin

package recording

import "golang.org/x/sys/unix"

func checkRecordingAccess(path string) error {
	return unix.Faccessat(unix.AT_FDCWD, path, unix.W_OK|unix.X_OK, unix.AT_EACCESS)
}
