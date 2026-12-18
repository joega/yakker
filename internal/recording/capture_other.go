//go:build !linux

package recording

import (
	"context"
	"errors"
)

var errExternalCapture = errors.New("external capture requires Linux, use the in-process recording backend")

func StartCapture(context.Context, CaptureOptions) (*Capture, error) {
	return nil, errExternalCapture
}

func ProbeRecording(context.Context, string, string) (CaptureResult, error) {
	return CaptureResult{}, errExternalCapture
}
