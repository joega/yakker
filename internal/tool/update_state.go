package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type UpdateStatus struct {
	State          string      `json:"state"`
	Installed      string      `json:"installed"`
	Available      string      `json:"available"`
	Message        string      `json:"message"`
	CheckedAt      int64       `json:"checkedAt"`
	Automatic      bool        `json:"automatic"`
	RecoveryNeeded bool        `json:"recoveryNeeded,omitempty"`
	Pin            *ReleasePin `json:"pin,omitempty"`
}
type updater struct {
	root, stateDir, target string
	source                 updateSource
	now                    func() time.Time
	desktop                updateDesktop
	validate               func(string) error
}

func newUpdater(root string) (*updater, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		state = filepath.Join(home, ".local/state")
	}
	return &updater{root: root, target: filepath.Join(home, ".config/omarchy/plugins/io.github.joega.yakker"), stateDir: filepath.Join(state, "yakker/updates"), now: time.Now, desktop: shellUpdateDesktop{}}, nil
}
func readRegular(path string, limit int64) ([]byte, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("invalid or oversized update file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(raw)) > limit {
		return nil, errors.New("update file exceeds bound")
	}
	return raw, err
}
func (u *updater) stateRoot() (*os.Root, error) {
	if err := os.MkdirAll(u.stateDir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(u.stateDir)
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || stat.Uid != uint32(os.Getuid()) || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("update state directory must be owned by you")
	}
	if err = os.Chmod(u.stateDir, 0700); err != nil {
		return nil, err
	}
	return os.OpenRoot(u.stateDir)
}
func (u *updater) readState(name string, object any) error {
	dir, err := u.stateRoot()
	if err != nil {
		return err
	}
	defer dir.Close()
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	if !ok || !st.Mode().IsRegular() || s.Uid != uint32(os.Getuid()) || s.Nlink != 1 || st.Size() > 32768 {
		return errors.New("invalid update state file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, 32769))
	if err != nil {
		return err
	}
	if len(raw) > 32768 {
		return errors.New("update state exceeds bound")
	}
	return json.Unmarshal(raw, object)
}
func (u *updater) writeState(name string, object any) error {
	dir, err := u.stateRoot()
	if err != nil {
		return err
	}
	defer dir.Close()
	raw, err := json.Marshal(object)
	if err != nil {
		return err
	}
	if len(raw) > 32768 {
		return errors.New("update state exceeds bound")
	}
	f, err := os.CreateTemp(u.stateDir, ".state-")
	if err != nil {
		return err
	}
	temp := filepath.Base(f.Name())
	defer dir.Remove(temp)
	_, err = f.Write(append(raw, '\n'))
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	if err = dir.Rename(temp, name); err != nil {
		return err
	}
	d, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
func (u *updater) lock() (*os.File, error) {
	dir, err := u.stateRoot()
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	f, err := dir.OpenFile("worker.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("invalid update lock")
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("update worker busy: %w", err)
	}
	return f, nil
}
func (u *updater) base() UpdateStatus {
	s := UpdateStatus{State: "idle", Automatic: true}
	var m struct{ ID, Version string }
	raw, err := readRegular(filepath.Join(u.root, "manifest.json"), 16384)
	if err != nil || json.Unmarshal(raw, &m) != nil || m.ID != "io.github.joega.yakker" {
		s.State = "unsupported"
		s.Message = "This is not a Yakker installation."
		return s
	}
	if _, err = compareVersions(m.Version, m.Version); err != nil {
		s.State = "unsupported"
		s.Message = "This installation has no stable version."
		return s
	}
	s.Installed = m.Version
	if filepath.Clean(u.root) != filepath.Clean(u.target) {
		s.State = "development"
		s.Message = "Install this checkout, then manage updates from the bar widget."
	}
	return s
}
func (u *updater) status() UpdateStatus {
	base := u.base()
	if base.State == "unsupported" || base.State == "development" {
		return base
	}
	var s UpdateStatus
	if err := u.readState("status.json", &s); err != nil {
		return base
	}
	switch s.State {
	case "idle", "current", "available", "publishing", "failed", "downloading", "verifying", "restarting", "updated", "rolled_back":
	default:
		return base
	}
	if s.CheckedAt < 0 || s.CheckedAt > u.now().Add(time.Minute).Unix() || len(s.Message) > 512 || len(s.Available) > 32 {
		return base
	}
	if s.Pin != nil && s.Pin.validate() != nil {
		return base
	}
	if s.Available != "" {
		if _, err := compareVersions(s.Available, s.Available); err != nil {
			return base
		}
	}
	if s.State == "restarting" || s.State == "downloading" || s.State == "verifying" || u.pendingRecovery() {
		lock, err := u.lock()
		if err == nil {
			lock.Close()
			s.RecoveryNeeded = u.pendingRecovery()
			if s.State != "failed" || s.Message == "" {
				s.Message = "The previous update stopped. Check for updates to recover or retry."
			}
			s.State = "failed"
		}
	}
	if s.Installed != base.Installed {
		base.Automatic = s.Automatic
		if s.RecoveryNeeded {
			base.RecoveryNeeded = true
			base.State = "failed"
			base.Message = s.Message
			return base
		}
		if s.State == "restarting" || s.State == "downloading" || s.State == "verifying" {
			s.Installed = base.Installed
			return s
		}
		return base
	}
	return s
}
func (u *updater) save(s UpdateStatus) error {
	s.RecoveryNeeded = false
	return u.writeState("status.json", s)
}
func (u *updater) check(ctx context.Context, force bool) (UpdateStatus, error) {
	s := u.status()
	if s.State == "development" || s.State == "unsupported" {
		return s, nil
	}
	lock, err := u.lock()
	if err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return s, nil
		}
		return s, err
	}
	defer lock.Close()
	if u.pendingRecovery() {
		s.State = "failed"
		s.RecoveryNeeded = true
		s.Message = "Recovering the previous update…"
		return s, nil
	}
	s = u.status()
	if !force && (!s.Automatic || s.CheckedAt > 0 && u.now().Sub(time.Unix(s.CheckedAt, 0)) < 24*time.Hour) {
		return s, nil
	}
	pin, latest, err := u.source.published(ctx, s.Installed)
	s.CheckedAt = u.now().Unix()
	if err != nil {
		if force {
			s.State = "failed"
			s.Message = "Could not check for updates. Check your connection and try again."
		}
		return s, u.save(s)
	}
	if pin.Tag == "" {
		s.Pin = nil
		s.Available = ""
		s.State = "current"
		s.Message = "You’re up to date."
		return s, u.save(s)
	}
	cmp, err := compareVersions(s.Installed, pin.Tag)
	if err != nil {
		return s, err
	}
	s.Pin = nil
	s.Available = ""
	s.Message = "You’re up to date."
	s.State = "current"
	if cmp < 0 {
		s.Pin = &pin
		s.Available = strings.TrimPrefix(pin.Tag, "v")
		s.State = "available"
		s.Message = "A verified update is available."
	}
	if n, _ := compareVersions(latest, pin.Tag); n > 0 && cmp >= 0 {
		s.State = "publishing"
		s.Message = "A new release is waiting for its verified release pin."
	}
	return s, u.save(s)
}
