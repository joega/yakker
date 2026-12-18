package engine

import (
	"crypto/rand"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Windows cannot reliably unlink a file opened with os.CreateTemp. Create
// it exclusively and request deletion in the same system call, so no
// other reader can open it and no later cleanup process is needed.
func createRewindFile(dir string) (*os.File, error) {
	name := filepath.Join(dir, "yakker-rewind-"+rand.Text())
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE,
		0, nil, windows.CREATE_NEW, windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err != nil {
		return nil, &os.PathError{Op: "create rewind file", Path: name, Err: err}
	}
	return os.NewFile(uintptr(handle), name), nil
}
