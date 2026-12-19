package tool

import (
	"os"
	"path/filepath"
	"syscall"
)

const betaBackupFile = "desktop-retired.json"

// Only the last managed build retired by this updater is eligible for cleanup.
// Older untracked slots may contain a manual install. Never discover by glob.
type betaBackup struct {
	Slot, Version, Tree     string
	Device, Inode           uint64
	ChangedSec, ChangedNsec int64
}

func backupIdentity(slot, version, tree string) (betaBackup, bool) {
	info, err := os.Lstat(slot)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return betaBackup{}, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return betaBackup{}, false
	}
	entries, err := os.ReadDir(slot)
	if err != nil || len(entries) != 1 || entries[0].Name() != "widget" || !entries[0].IsDir() {
		return betaBackup{}, false
	}
	return betaBackup{
		Slot: filepath.Base(slot), Version: version, Tree: tree,
		Device: uint64(stat.Dev), Inode: stat.Ino,
		ChangedSec: int64(stat.Ctim.Sec), ChangedNsec: int64(stat.Ctim.Nsec),
	}, true
}

// Called after rollback and its state write both succeeded. Coordinate again
// with the standalone installer, which does not take the widget updater lock.
func (u *updater) retireBeta(dest string, r *betaReceipt) {
	if !r.InBar || r.PreviousVersion != "" || r.PreviousTree != "" || !betaSlot.MatchString(r.Slot) {
		return
	}
	parent := filepath.Dir(filepath.Dir(dest))
	lock, err := betaLock(parent)
	if err != nil {
		return
	}
	defer lock.Close()
	u.retainBetaBackup(filepath.Join(parent, r.Slot), r.Version, r.Tree, r.Slot)
}

// The caller holds both installer locks. Cleanup is best effort. An interrupted
// update, inaccessible receipt or modified backup should cost disk space only.
func (u *updater) retainBetaBackup(slot, version, tree, protected string) {
	next, ok := backupIdentity(slot, version, tree)
	if !ok || !betaSlot.MatchString(next.Slot) || desktopRank(version) == 0 || tree == "" ||
		!betaMatches(filepath.Join(slot, "widget"), version, tree) {
		return
	}
	var prev betaBackup
	if err := u.readState(betaBackupFile, &prev); err != nil && !os.IsNotExist(err) {
		return
	}
	if u.writeState(betaBackupFile, next) != nil || !betaSlot.MatchString(prev.Slot) ||
		prev.Slot == next.Slot || prev.Slot == protected || desktopRank(prev.Version) == 0 || prev.Tree == "" {
		return
	}
	old := filepath.Join(filepath.Dir(slot), prev.Slot)
	widget := filepath.Join(old, "widget")
	current, ok := backupIdentity(old, prev.Version, prev.Tree)
	if !ok || current != prev || !betaMatches(widget, prev.Version, prev.Tree) || betaRunning(widget) {
		return
	}
	root, err := os.OpenRoot(old)
	if err != nil {
		return
	}
	defer root.Close()
	info, err := root.Stat(".")
	if err != nil {
		return
	}
	stat := info.Sys().(*syscall.Stat_t)
	if stat.Ino != prev.Inode || uint64(stat.Dev) != prev.Device ||
		int64(stat.Ctim.Sec) != prev.ChangedSec || int64(stat.Ctim.Nsec) != prev.ChangedNsec {
		return
	}
	if root.RemoveAll("widget") == nil {
		_ = os.Remove(old) // only if still empty
	}
}
