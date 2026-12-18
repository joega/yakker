//go:build !linux && !darwin

package recording

import (
	"errors"
	"fmt"
	"os"
)

// LocalStorageSupported reports whether the private recorder store is
// implemented. Callers must still handle permission and I/O errors from Open.
func LocalStorageSupported() bool { return false }

// A mode-bit check cannot establish Windows ownership or restrict an ACL.
// Fail before creating or modifying the recording index until the native
// owner, lock and reparse-point checks are implemented together.
var errPrivateStorage = fmt.Errorf("secure recorder storage: %w", errors.ErrUnsupported)

func ownedDirectory(string, os.FileMode) error                 { return errPrivateStorage }
func lockFile(string, string) (*os.File, error)                { return nil, errPrivateStorage }
func openClipFile(string) (*os.File, error)                    { return nil, errPrivateStorage }
func openMetadataAt(*os.Root, string, int64) (*os.File, error) { return nil, errPrivateStorage }
func privateMetadataDirectory(os.FileInfo) bool                { return false }
func createMetadataFile(*os.Root, string) (*os.File, error)    { return nil, errPrivateStorage }
