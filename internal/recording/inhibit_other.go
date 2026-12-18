//go:build !linux

package recording

import (
	"context"
	"errors"
)

func inhibitSleep(context.Context) (sleepLease, error) {
	return nil, errors.New("sleep protection is unavailable on this platform")
}
