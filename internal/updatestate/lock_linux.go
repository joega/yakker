// Package updatestate coordinates changes that can affect a widget update.
package updatestate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func Directory(home string) string {
	base := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "yakker", "updates")
}

func Open(dir string) (*os.Root, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || stat.Uid != uint32(os.Getuid()) {
		return nil, errors.New("update state directory must be owned by you")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}

func Lock(dir *os.Root) (*os.File, error) {
	f, err := dir.OpenFile("worker.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("invalid update lock")
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("update worker busy: %w", err)
	}
	return f, nil
}

// LockIdle prevents opting into a recorder that an in-flight or interrupted
// legacy updater might roll back to a widget without service support.
func LockIdle() (*os.File, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir, err := Open(Directory(home))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	lock, err := Lock(dir)
	if err != nil {
		return nil, err
	}
	if err := checkJournal(dir); err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

func checkJournal(dir *os.Root) error {
	var transaction struct{ Phase string }
	err := ReadFile(dir, "transaction.json", &transaction)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if transaction.Phase != "complete" && transaction.Phase != "rolled_back" {
		return errors.New("update recovery is pending")
	}
	return nil
}

func ReadFile(dir *os.Root, name string, dst any) error {
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || stat.Uid != uint32(os.Getuid()) || stat.Nlink != 1 || info.Size() > 32768 {
		return errors.New("invalid update state file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, 32769))
	if err != nil {
		return err
	}
	if len(raw) > 32768 {
		return errors.New("update state exceeds bound")
	}
	return json.Unmarshal(raw, dst)
}
