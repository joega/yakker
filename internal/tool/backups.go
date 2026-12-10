package tool

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

const retainedBackups = 2
const maxBackupEntries = 512
const maxBackupBytes = 512 << 20

var backupNamePattern = regexp.MustCompile(`^io\.github\.joega\.yakker-[0-9]{8}-[0-9]{6}\.[0-9]{9}$`)

type BackupSummary struct {
	Available      bool   `json:"available"`
	Count          int    `json:"count"`
	Bytes          int64  `json:"bytes"`
	Keep           int    `json:"keep"`
	Protected      int    `json:"protected"`
	Preserved      int    `json:"preserved"`
	Removable      int    `json:"removable"`
	RemovableBytes int64  `json:"removableBytes"`
	Removed        int    `json:"removed"`
	FreedBytes     int64  `json:"freedBytes"`
	Message        string `json:"message"`
	Retry          bool   `json:"retry,omitempty"`
}
type backupCandidate struct {
	name       string
	bytes      int64
	info       os.FileInfo
	markerHash string
	verified   bool
	protected  bool
}

func (u *updater) backupRoot() string {
	return filepath.Join(filepath.Dir(filepath.Dir(u.target)), "plugin-backups")
}
func backupRead(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || st.Uid != uint32(os.Getuid()) || st.Nlink != 1 || info.Mode().Perm()&0022 != 0 || info.Size() > limit {
		return nil, errors.New("backup file is not a bounded owned regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(raw)) > limit {
		return nil, errors.New("backup file exceeds bound")
	}
	return raw, err
}
func backupHash(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
func verifyBackup(root *os.Root, owner string) (installMarker, string, int64, error) {
	var marker installMarker
	raw, err := backupRead(root, ".local-source.json", 64<<10)
	if err != nil {
		return marker, "", 0, err
	}
	markerHash := backupHash(raw)
	if json.Unmarshal(raw, &marker) != nil || marker.Source != owner || len(marker.Files) == 0 || len(marker.Files) > maxBackupEntries {
		return marker, "", 0, errors.New("unmanaged backup")
	}
	dirs := map[string]bool{".": true}
	for name, want := range marker.Files {
		if !filepath.IsLocal(name) || strings.ContainsAny(name, "\\\x00") || name == ".local-source.json" || !digestPattern.MatchString(want) {
			return marker, "", 0, errors.New("invalid backup inventory")
		}
		for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
			dirs[dir] = true
		}
	}
	var total int64
	count, found := 0, 0
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		count++
		if count > maxBackupEntries {
			return errors.New("backup contains too many entries")
		}
		if d.IsDir() {
			if !dirs[name] {
				return errors.New("backup contains an unmanaged directory")
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return errors.New("backup contains a link or special file")
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		total += info.Size()
		if total > maxBackupBytes {
			return errors.New("backup exceeds verification bound")
		}
		if name == ".local-source.json" {
			return nil
		}
		want, ok := marker.Files[name]
		if !ok {
			return errors.New("backup contains an unmanaged file")
		}
		data, e := backupRead(root, name, 32<<20)
		if e != nil {
			return e
		}
		if backupHash(data) != want {
			return errors.New("backup was edited")
		}
		found++
		return nil
	})
	if err != nil {
		return marker, "", total, err
	}
	if found != len(marker.Files) {
		return marker, "", total, errors.New("backup inventory is incomplete")
	}
	raw, err = backupRead(root, "manifest.json", 16384)
	if err != nil {
		return marker, "", total, err
	}
	var manifest struct{ ID string }
	if json.Unmarshal(raw, &manifest) != nil || manifest.ID != "io.github.joega.yakker" {
		return marker, "", total, errors.New("backup belongs to another plugin")
	}
	return marker, markerHash, total, nil
}

// backupSize reports logical storage without following links or reading contents.
func backupSize(root *os.Root) (int64, error) {
	var size int64
	entries := 0
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		entries++
		if entries > maxBackupEntries {
			return errors.New("backup scan exceeds entry bound")
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		size += info.Size()
		return nil
	})
	return size, err
}
func (u *updater) protectedBackup() (string, error) {
	var t updateTransaction
	err := u.readState("transaction.json", &t)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("cleanup waits until recovery state can be verified")
	}
	if u.validateTransaction(t) != nil || !backupNamePattern.MatchString(filepath.Base(t.Backup)) {
		return "", errors.New("cleanup waits until recovery state can be verified")
	}
	switch t.Phase {
	case "complete", "rolled_back":
		return "", nil
	case "prepared", "activated":
		return filepath.Base(t.Backup), nil
	default:
		return "", errors.New("cleanup waits until recovery state can be verified")
	}
}
func (u *updater) scanBackups() (BackupSummary, *os.Root, []backupCandidate, error) {
	result := BackupSummary{Available: true, Keep: retainedBackups}
	info, err := os.Lstat(u.backupRoot())
	if errors.Is(err, os.ErrNotExist) {
		return result, nil, nil, nil
	}
	if err != nil {
		return result, nil, nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || st.Uid != uint32(os.Getuid()) || info.Mode().Perm()&0022 != 0 {
		return result, nil, nil, errors.New("backup folder must be a real directory owned by you")
	}
	parent, err := os.OpenRoot(u.backupRoot())
	if err != nil {
		return result, nil, nil, err
	}
	fail := func(err error) (BackupSummary, *os.Root, []backupCandidate, error) {
		parent.Close()
		return result, nil, nil, err
	}
	file, err := parent.Open(".")
	if err != nil {
		return fail(err)
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		file.Close()
		return fail(errors.New("backup folder changed during scan"))
	}
	entries, err := file.ReadDir(maxBackupEntries + 1)
	file.Close()
	if err != nil && err != io.EOF {
		return fail(err)
	}
	if len(entries) > maxBackupEntries {
		return fail(errors.New("backup folder exceeds scan bound; no cleanup performed"))
	}
	owner, err := markerSource(u.target)
	if err != nil {
		return fail(errors.New("current installation ownership could not be verified"))
	}
	protected, protectionErr := u.protectedBackup()
	if protectionErr != nil {
		result.Message = protectionErr.Error()
	}
	var candidates []backupCandidate
	for _, entry := range entries {
		if !backupNamePattern.MatchString(entry.Name()) && !strings.HasPrefix(entry.Name(), ".yakker-cleanup-") {
			continue
		}
		item := backupCandidate{name: entry.Name(), protected: entry.Name() == protected || protectionErr != nil}
		item.info, err = parent.Lstat(item.name)
		if err != nil {
			return fail(err)
		}
		result.Count++
		dirStat, owned := item.info.Sys().(*syscall.Stat_t)
		if item.info.IsDir() && item.info.Mode()&os.ModeSymlink == 0 && owned && dirStat.Uid == uint32(os.Getuid()) && item.info.Mode().Perm()&0022 == 0 {
			child, e := parent.OpenRoot(item.name)
			if e == nil {
				item.bytes, e = backupSize(child)
				if e != nil && result.Message == "" {
					result.Message = "Some backup sizes could not be measured completely. Those backups were kept."
				}
				if e == nil && backupNamePattern.MatchString(item.name) {
					_, item.markerHash, _, e = verifyBackup(child, owner.Source)
					item.verified = e == nil
				}
				child.Close()
			}
		}
		result.Bytes += item.bytes
		candidates = append(candidates, item)
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].name > candidates[j].name })
	verified := 0
	for _, item := range candidates {
		if item.protected {
			result.Protected++
		}
		if !item.verified {
			result.Preserved++
			continue
		}
		verified++
		if verified > retainedBackups && !item.protected {
			result.Removable++
			result.RemovableBytes += item.bytes
		}
	}
	return result, parent, candidates, nil
}

// removeBackup deletes only reverified inventory files, never an arbitrary tree.
// A private quarantine makes concurrent changes at the old path harmless.
func removeBackup(parent *os.Root, item backupCandidate, owner string) error {
	current, err := parent.Lstat(item.name)
	if err != nil {
		return err
	}
	if !os.SameFile(current, item.info) {
		return errors.New("backup changed during cleanup")
	}
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		return err
	}
	quarantine := ".yakker-cleanup-" + hex.EncodeToString(random[:])
	if err = parent.Mkdir(quarantine, 0700); err != nil {
		return err
	}
	defer parent.Remove(quarantine)
	moved := filepath.Join(quarantine, "backup")
	if err = parent.Rename(item.name, moved); err != nil {
		return err
	}
	restore := func(cause error) error {
		if _, e := parent.Lstat(item.name); errors.Is(e, os.ErrNotExist) {
			cause = errors.Join(cause, parent.Rename(moved, item.name))
		}
		return cause
	}
	child, err := parent.OpenRoot(moved)
	if err != nil {
		return restore(err)
	}
	defer child.Close()
	dir, err := child.Stat(".")
	if err != nil || !os.SameFile(dir, item.info) {
		return restore(errors.New("backup identity changed during cleanup"))
	}
	marker, hash, _, err := verifyBackup(child, owner)
	if err != nil {
		return restore(err)
	}
	if hash != item.markerHash {
		return restore(errors.New("backup marker changed during cleanup"))
	}
	var files []string
	dirs := map[string]bool{}
	for name := range marker.Files {
		files = append(files, name)
		for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
			dirs[dir] = true
		}
	}
	sort.Strings(files)
	for _, name := range files {
		raw, e := backupRead(child, name, 32<<20)
		if e != nil {
			return restore(e)
		}
		if backupHash(raw) != marker.Files[name] {
			return restore(errors.New("backup changed during cleanup"))
		}
		if e = child.Remove(name); e != nil {
			return restore(e)
		}
	}
	if err = child.Remove(".local-source.json"); err != nil {
		return restore(err)
	}
	files = files[:0]
	for dir := range dirs {
		files = append(files, dir)
	}
	sort.Slice(files, func(i, j int) bool { return len(files[i]) > len(files[j]) })
	for _, dir := range files {
		if err = child.Remove(dir); err != nil {
			return restore(err)
		}
	}
	if err = parent.Remove(moved); err != nil {
		return restore(err)
	}
	return nil
}

// backupMaintenanceLocked shares the updater's transaction lock. It is safe to
// call automatically only after a verified successful install or update.
func (u *updater) backupMaintenanceLocked(clean bool) BackupSummary {
	result, parent, items, err := u.scanBackups()
	if err != nil {
		result.Available = false
		result.Message = updateError(err)
		return result
	}
	if parent == nil {
		return result
	}
	defer parent.Close()
	owner, err := markerSource(u.target)
	if err != nil {
		result.Available = false
		result.Message = "Cleanup postponed: installation ownership changed."
		return result
	}
	if owner.ManualInstall != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if wait := u.manualInstallWait(ctx, owner.ManualInstall); wait != "" {
			result.Removable, result.RemovableBytes, result.Protected = 0, 0, result.Count
			result.Retry, result.Message = true, wait
			return result
		}
	}
	if !clean {
		return result
	}
	removed := 0
	var freed int64
	verified := 0
	for _, item := range items {
		if !item.verified {
			continue
		}
		verified++
		if verified <= retainedBackups || item.protected {
			continue
		}
		protected, e := u.protectedBackup()
		if e != nil {
			result.Message = e.Error()
			break
		}
		if protected == item.name {
			continue
		}
		if e = removeBackup(parent, item, owner.Source); e != nil {
			result.Message = "Some backups were kept because they changed or could not be removed safely."
			continue
		}
		removed++
		freed += item.bytes
	}
	after, scan, _, e := u.scanBackups()
	if scan != nil {
		scan.Close()
	}
	if e == nil {
		if result.Message != "" {
			after.Message = result.Message
		}
		result = after
	}
	result.Removed = removed
	result.FreedBytes = freed
	return result
}
func (u *updater) backups(clean bool) BackupSummary {
	if filepath.Clean(u.root) != filepath.Clean(u.target) {
		return BackupSummary{Keep: retainedBackups, Message: "Backup maintenance is available from the installed widget."}
	}
	lock, err := u.lock()
	if err != nil {
		return BackupSummary{Keep: retainedBackups, Message: "Backup maintenance waits until the update finishes."}
	}
	defer lock.Close()
	return u.backupMaintenanceLocked(clean)
}
func backupReport(out io.Writer, u *updater, clean bool) error {
	return json.NewEncoder(out).Encode(u.backups(clean))
}

// startupBackups runs in the newly installed helper, including when an older
// updater performed the replacement. Never race that worker or its rollback.
func (u *updater) startupBackups(ctx context.Context) BackupSummary {
	result := BackupSummary{Keep: retainedBackups}
	base := u.base()
	if base.State == "development" || base.State == "unsupported" {
		result.Message = "Startup backup cleanup is available from the installed widget."
		return result
	}
	lock, err := u.lock()
	if err != nil {
		result.Retry = errors.Is(err, syscall.EWOULDBLOCK)
		result.Message = "Startup backup cleanup waits until the update finishes."
		return result
	}
	defer lock.Close()
	marker, err := markerSource(u.target)
	if err != nil || validateCompleteOwned(u.target, marker.Source) != nil {
		result.Message = "Startup backup cleanup postponed: installed files could not be verified."
		return result
	}
	// Manual installs verify readiness and shell activation together in
	// backupMaintenanceLocked. Release installs also support older workers.
	if marker.ManualInstall == "" {
		readyCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = u.desktop.Ready(readyCtx, base.Installed, false)
		cancel()
		if err != nil {
			result.Retry = true
			result.Message = "Startup backup cleanup waits for the installed player to start."
			return result
		}
	}
	var transaction updateTransaction
	err = u.readState("transaction.json", &transaction)
	if err == nil {
		if u.validateTransaction(transaction) != nil || transaction.Phase != "complete" || transaction.Owner != marker.Source {
			result.Message = "Startup backup cleanup postponed until update recovery is resolved."
			return result
		}
		// A matching completed transaction must describe this exact install.
		// Older completed journals may remain after a newer manual installation.
		if transaction.NewVersion == base.Installed && marker.ManualInstall == "" {
			hash, e := digest(filepath.Join(u.target, ".local-source.json"))
			if e != nil || hash != transaction.NewMarker {
				result.Message = "Startup backup cleanup postponed: completed update does not match this installation."
				return result
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		result.Message = "Startup backup cleanup postponed: recovery state could not be verified."
		return result
	}
	return u.backupMaintenanceLocked(true)
}
