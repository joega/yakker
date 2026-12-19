package tool

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Slot is a sibling of plugins, never a path supplied by a release. A rename
// exchanges whole trees, so Quickshell never observes a partially copied plugin.
type betaReceipt struct {
	// Older receipts describe a separate, manually placed widget.
	InBar                                              bool
	Slot, Version, Tree, PreviousVersion, PreviousTree string
}

var betaSlot = regexp.MustCompile(`^\.yakker-desktop-[0-9]+$`)

func betaTree(dir string) (string, error) {
	sum := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(sum, "%q %o ", name, info.Mode())
		if d.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			return errors.New("unexpected Desktop plugin entry")
		}
		h, err := digest(path)
		if err == nil {
			fmt.Fprintln(sum, h)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sum.Sum(nil)), nil
}
func betaMatches(dir, version, tree string) bool {
	v, err := betaVersion(dir)
	if err != nil || v != version {
		return false
	}
	if v == "" {
		return tree == ""
	}
	h, err := betaTree(dir)
	return err == nil && tree == h
}
func betaLock(parent string) (*os.File, error) {
	// Coordinate with the direct AppImage installer as well as the 1.x updater.
	f, err := os.OpenFile(filepath.Join(parent, ".yakker-install.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	if info, e := f.Stat(); e != nil || !info.Mode().IsRegular() || unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		f.Close()
		return nil, errors.New("Another Desktop installation is running.")
	}
	return f, nil
}
func betaRunning(dest string) bool {
	exe, err := os.Stat(filepath.Join(dest, "yakker-controller"))
	if err != nil {
		return !os.IsNotExist(err)
	}
	matches, _ := filepath.Glob("/proc/[0-9]*/exe")
	for _, path := range matches {
		if f, e := os.Stat(path); e == nil && os.SameFile(f, exe) {
			return true
		}
	}
	return false
}
func swapBeta(from, to string, replace bool) error {
	flag := uint(unix.RENAME_NOREPLACE)
	if replace {
		flag = unix.RENAME_EXCHANGE
	}
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, flag)
}

func stageBeta(ctx context.Context, work string, data []byte, version string) (string, error) {
	image := filepath.Join(work, "Yakker.AppImage")
	if err := os.WriteFile(image, data, 0700); err != nil {
		return "", err
	}
	// Execute only the bounded, SHA-256 verified image in a private directory.
	cmd := exec.CommandContext(ctx, image, "--appimage-extract")
	cmd.Dir = work
	if err := cmd.Run(); err != nil {
		return "", errors.New("Cannot extract the verified beta. Check available disk space and execution permissions.")
	}
	dir := filepath.Join(work, "squashfs-root", "usr", "share", "omarchy", "plugins", betaID)
	v, err := betaVersion(dir)
	if err != nil || v != version {
		return "", errors.New("Desktop widget version does not match the selected release.")
	}
	if resolved, e := filepath.EvalSymlinks(dir); e != nil || resolved != dir {
		return "", errors.New("Unexpected Desktop package path.")
	}
	if _, err := betaTree(dir); err != nil {
		return "", err
	}
	if out, e := updateCommand(ctx, filepath.Join(dir, "yakker-controller"), "-version"); e != nil || out != "Yakker "+version {
		return "", errors.New("The Desktop engine failed its version check.")
	}
	if _, err := updateCommand(ctx, "omarchy", "plugin", "validate", dir); err != nil {
		return "", errors.New("Omarchy could not validate the Desktop widget.")
	}
	return dir, nil
}

func (u *updater) installBeta(ctx context.Context, dest, old string, p betaPin, state *betaState) error {
	if err := u.desktop.Hold(ctx); err != nil {
		return err
	}
	managed := state.Active != nil && state.Active.InBar && state.Active.Version == old && old != ""
	if !managed && betaRunning(dest) {
		return errors.New("Remove Desktop from the bar and quit the Desktop player before updating.")
	}
	parent := filepath.Dir(filepath.Dir(dest))
	lock, err := betaLock(parent)
	if err != nil {
		return err
	}
	defer lock.Close()
	receipt := &betaReceipt{InBar: old == "" || managed, Version: p.Version, PreviousVersion: old}
	if old != "" {
		if receipt.PreviousTree, err = betaTree(dest); err != nil {
			return errors.New("Cannot back up the existing Desktop widget.")
		}
		if state.Active != nil && state.Active.Version == old && state.Active.Tree != receipt.PreviousTree {
			return errors.New("Desktop files changed. Keep your edits and install manually.")
		}
	}
	data, err := u.source.betaImage(ctx, p)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, ".yakker-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	dir, err := stageBeta(ctx, work, data, p.Version)
	if err != nil {
		return err
	}
	receipt.Tree, err = betaTree(dir)
	if err != nil {
		return err
	}
	if err = u.desktop.Hold(ctx); err != nil {
		return err
	}
	originalTree := receipt.PreviousTree
	if !betaMatches(dest, old, originalTree) {
		return errors.New("Desktop changed during download. Check again.")
	}
	if managed {
		// A beta-to-beta update still rolls back to stable. Keep the original
		// empty destination for rollback, and retain the outgoing build separately.
		if !betaSlot.MatchString(state.Active.Slot) || state.Active.PreviousVersion != "" {
			return errors.New("Cannot verify the original stable rollback slot.")
		}
		base := filepath.Join(parent, state.Active.Slot)
		if info, e := os.Lstat(base); e != nil || !info.IsDir() || !betaMatches(filepath.Join(base, "widget"), "", "") {
			return errors.New("Desktop rollback slot changed. No files were replaced.")
		}
		receipt.Slot = state.Active.Slot
		receipt.PreviousTree, receipt.PreviousVersion = "", ""
		// Only run the installed controller after checking its receipt and
		// fully staging the replacement. Never stop an unmanaged installation.
		if err := stopVerifiedDesktop(ctx, dest); err != nil {
			return err
		}
	}
	if betaRunning(dest) || !betaMatches(dest, old, originalTree) {
		return errors.New("Desktop changed during download. Check again.")
	}
	slot, err := os.MkdirTemp(parent, ".yakker-desktop-")
	if err != nil {
		return err
	}
	if !managed {
		receipt.Slot = filepath.Base(slot)
	}
	next := filepath.Join(slot, "widget")
	if err = os.Rename(dir, next); err != nil {
		_ = os.Remove(slot)
		return err
	}
	// Until the exchange, this slot contains only our staged package.
	swapped := false
	defer func() {
		if !swapped && betaMatches(next, p.Version, receipt.Tree) {
			if os.Rename(next, dir) == nil {
				_ = os.Remove(slot)
			}
		}
	}()
	state.Pending = receipt
	if err = u.writeState(betaFile, state); err != nil {
		return err
	}
	if err = swapBeta(next, dest, old != ""); err != nil {
		return errors.New("Atomic install failed. Your previous widget is still in place.")
	}
	swapped = true
	// The pending receipt is already durable if the process exits right here.
	state.Active, state.Pending = receipt, nil
	if err := u.writeState(betaFile, state); err == nil && managed {
		u.retainBetaBackup(slot, old, originalTree, receipt.Slot)
	}
	return nil
}

func (u *updater) rollbackBeta(ctx context.Context, dest string, r *betaReceipt) error {
	if !betaSlot.MatchString(r.Slot) || desktopRank(r.Version) == 0 {
		return errors.New("Invalid Desktop rollback receipt.")
	}
	parent := filepath.Dir(filepath.Dir(dest))
	lock, err := betaLock(parent)
	if err != nil {
		return err
	}
	defer lock.Close()
	slot := filepath.Join(parent, r.Slot)
	prev := filepath.Join(slot, "widget")
	if info, e := os.Lstat(slot); e != nil || !info.IsDir() || !betaMatches(prev, r.PreviousVersion, r.PreviousTree) || !betaMatches(dest, r.Version, r.Tree) {
		return errors.New("Desktop or its backup changed. No files were replaced.")
	}
	if err := u.desktop.Hold(ctx); err != nil {
		return err
	}
	if err := stopVerifiedDesktop(ctx, dest); err != nil {
		return err
	}
	return swapBeta(dest, prev, r.PreviousVersion != "")
}

func stopVerifiedDesktop(ctx context.Context, dest string) error {
	if betaRunning(dest) {
		if out, e := updateCommand(ctx, "omarchy-shell", betaID, "status"); e == nil && strings.Contains(out, "shellPid") {
			return errors.New("Desktop is still attached to the bar. Close any separate widget and retry.")
		}
		// The verified engine refuses to quit with a window or local capture open.
		if _, err := updateCommand(ctx, filepath.Join(dest, "yakker-controller"), "-quit-background"); err != nil {
			return errors.New("Finish captures and close the Desktop window before continuing.")
		}
		for i := 0; i < 40 && betaRunning(dest); i++ {
			if err := updateWait(ctx, 50*time.Millisecond); err != nil {
				return err
			}
		}
		if betaRunning(dest) {
			return errors.New("Desktop is still running. Close it and retry.")
		}
	}
	return nil
}
