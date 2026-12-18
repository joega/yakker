//go:build !windows && !linux && !darwin

package recording

import "errors"

func recordingDataHome() (string, error)   { return "", errors.ErrUnsupported }
func availableBytes(string) (int64, error) { return 0, errors.ErrUnsupported }
