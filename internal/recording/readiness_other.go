//go:build !linux && !darwin && !windows

package recording

import "errors"

// Readiness is non-mutating. Do not claim that a directory is writable
// until its platform access check is implemented.
func checkRecordingAccess(string) error {
	return errors.New("recording directory access check unavailable on this platform")
}
