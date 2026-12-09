package recording

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

func DataDirectory(override string) (string, error) {
	if override != "" {
		if !filepath.IsAbs(override) {
			return "", errors.New("recording data directory must be absolute")
		}
		return override, nil
	}
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "yakker"), nil
}

func ownedDirectory(path string, insecure os.FileMode) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || stat.Uid != uint32(os.Getuid()) || info.Mode().Perm()&insecure != 0 {
		return fmt.Errorf("%s must be a directory owned by you with restricted permissions", path)
	}
	return nil
}

var ErrRecorderOwned = errors.New("The recording index is already owned by another Yakker recorder")

func lockFile(dir, name string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := ownedDirectory(dir, 0022); err != nil {
		return nil, err
	}
	fd, err := unix.Open(filepath.Join(dir, name), unix.O_CREAT|unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	info, err := file.Stat()
	if err == nil {
		stat := info.Sys().(*syscall.Stat_t)
		if !info.Mode().IsRegular() || stat.Uid != uint32(os.Getuid()) || stat.Nlink != 1 || info.Mode().Perm()&0077 != 0 {
			err = fmt.Errorf("Invalid Yakker lock file %s", name)
		}
	}
	if err == nil {
		err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
		if errors.Is(err, unix.EWOULDBLOCK) {
			err = ErrRecorderOwned
		}
	}
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}
