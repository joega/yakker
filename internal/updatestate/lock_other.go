//go:build !linux

// Package updatestate coordinates the Linux widget updater with recorder
// changes. Other platforms cannot participate in its lock protocol.
package updatestate

import (
	"errors"
	"os"
)

func LockIdle() (*os.File, error) { return nil, errors.ErrUnsupported }
