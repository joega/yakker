//go:build !windows

package recording

import (
	"os"
	"path/filepath"
)

const syncAudioAccess = os.O_RDONLY

// PublishAudio moves a completed temporary file to its final name in the
// same directory. A competing writer can never replace an existing file.
func PublishAudio(temp, final string) error {
	if err := os.Link(temp, final); err != nil {
		return err
	}
	return os.Remove(temp)
}

func syncAudioDirectory(final string) error {
	dir, err := os.Open(filepath.Dir(final))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
