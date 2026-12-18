//go:build !unix && !windows

package engine

import (
	"errors"
	"os"
)

// Hosts without a private temporary file strategy retain the RAM ring.
func createRewindFile(string) (*os.File, error) {
	return nil, errors.ErrUnsupported
}
