package recording

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// FlushFileBuffers needs a writable file handle. A directory handle cannot
// be flushed the same way, so request a write-through move instead.
const syncAudioAccess = os.O_WRONLY

func syncAudioDirectory(string) error { return nil }

// PublishAudio moves a completed temporary file to its final name in the
// same directory. Do not allow replacement or cross-volume copy. This also
// works on removable drives without hard-link support.
func PublishAudio(temp, final string) error {
	name := filepath.Base(final)
	stem, _, _ := strings.Cut(name, ".")
	if !filepath.IsLocal(name) || (stem != "" && !filepath.IsLocal(strings.TrimRight(stem, " "))) {
		return &os.PathError{Op: "publish", Path: final, Err: os.ErrInvalid}
	}
	from, err := windows.UTF16PtrFromString(temp)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(final)
	if err != nil {
		return err
	}
	if err = windows.MoveFileEx(from, to, windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return &os.LinkError{Op: "move", Old: temp, New: final, Err: err}
	}
	return nil
}
