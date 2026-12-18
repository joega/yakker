package recording

import (
	"errors"
	"path/filepath"
)

func DataDirectory(override string) (string, error) {
	if override != "" {
		if !filepath.IsAbs(override) {
			return "", errors.New("recording data directory must be absolute")
		}
		return override, nil
	}
	base, err := recordingDataHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "yakker"), nil
}

var ErrRecorderOwned = errors.New("The recording index is already owned by another Yakker recorder")
