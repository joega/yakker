package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type updateDesktop interface {
	Hold(context.Context) error
	Reserve(context.Context) error
	Release(context.Context)
	Restart(context.Context) error
	Ready(context.Context, string, bool) error
}
type shellUpdateDesktop struct{}
type desktopUpdateStatus struct {
	Ready, Wanted       bool
	ActiveRecordings    int
	BackgroundRecording string
	RecordingReady      *bool
	RecordingError      string
	Version             string
	ShellPID            int
	ControllerSerial    int64
	UpdateHold          *string
	UpdateReady         bool
	UpdateError         string
}

func (s desktopUpdateStatus) readyFor(version string, background bool) bool {
	recordingsReady := s.RecordingError == ""
	if s.RecordingReady != nil {
		recordingsReady = *s.RecordingReady
	}
	return s.Ready && recordingsReady && s.Version == version && (!background || s.BackgroundRecording == "running")
}

func updateCommand(ctx context.Context, name string, args ...string) (string, error) {
	budget := 5 * time.Second
	if name == "omarchy" && len(args) == 2 && args[0] == "restart" && args[1] == "shell" {
		budget = 75 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	out := &cappedOutput{limit: 32768}
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	if err != nil {
		return "", fmt.Errorf("%s failed: %w", name, err)
	}
	return strings.TrimSpace(out.String()), nil
}

type cappedOutput struct {
	bytes.Buffer
	limit int
}

func (b *cappedOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errors.New("command output exceeds bound")
	}
	return b.Buffer.Write(p)
}
func desktopStatus(ctx context.Context) (desktopUpdateStatus, error) {
	var s desktopUpdateStatus
	raw, err := updateCommand(ctx, "omarchy-shell", "io.github.joega.yakker", "status")
	if err != nil {
		return s, err
	}
	err = json.Unmarshal([]byte(raw), &s)
	return s, err
}
func (shellUpdateDesktop) Hold(ctx context.Context) error {
	raw, err := updateCommand(ctx, "omarchy-shell", "io.github.joega.yakker", "checkUpdate")
	if err != nil {
		return errors.New("restart Yakker to load the update hold check before updating")
	}
	serial, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || serial <= 0 {
		return errors.New("the installed player is not ready to check update eligibility")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s, e := desktopStatus(ctx)
		if e == nil && s.Ready && s.ControllerSerial >= serial {
			if s.UpdateHold == nil {
				return errors.New("restart Yakker to load the update hold check before updating")
			}
			if s.Wanted || s.BackgroundRecording != "running" && s.ActiveRecordings > 0 {
				return errors.New("stop listening and finish active recordings before updating")
			}
			if *s.UpdateHold != "" {
				return errors.New(*s.UpdateHold)
			}
			return nil
		}
		if e = updateWait(ctx, 25*time.Millisecond); e != nil {
			return e
		}
	}
	return errors.New("the player did not answer the update hold check")
}

func (shellUpdateDesktop) Reserve(ctx context.Context) error {
	s, err := desktopStatus(ctx)
	if err != nil || !s.Ready {
		return errors.New("open the installed widget before updating")
	}
	if s.Wanted || s.BackgroundRecording != "running" && s.ActiveRecordings > 0 {
		return errors.New("stop listening and finish active recordings before updating")
	}
	if _, err = updateCommand(ctx, "omarchy-shell", "io.github.joega.yakker", "prepareUpdate"); err != nil {
		return errors.New("this widget needs a manual reinstall before it can self-update")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s, err = desktopStatus(ctx)
		if err == nil && s.UpdateReady {
			return nil
		}
		if err == nil && s.UpdateError != "" {
			return errors.New(s.UpdateError)
		}
		if err = updateWait(ctx, 50*time.Millisecond); err != nil {
			return err
		}
	}
	return errors.New("the player did not reserve an idle update window")
}
func (shellUpdateDesktop) Release(ctx context.Context) {
	_, _ = updateCommand(ctx, "omarchy-shell", "io.github.joega.yakker", "cancelUpdate")
}
func (shellUpdateDesktop) Restart(ctx context.Context) error {
	// This detached worker survives the shell it restarts.
	_, err := updateCommand(ctx, "omarchy", "restart", "shell")
	return err
}
func (shellUpdateDesktop) Ready(ctx context.Context, version string, background bool) error {
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		s, err := desktopStatus(ctx)
		if err == nil && s.readyFor(version, background) {
			return nil
		}
		if err = updateWait(ctx, 100*time.Millisecond); err != nil {
			return err
		}
	}
	return errors.New("the player and recording library did not become ready")
}
func updateWait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

type updateTransaction struct {
	Phase      string `json:"phase"`
	Backup     string `json:"backup"`
	Owner      string `json:"owner"`
	OldVersion string `json:"oldVersion"`
	NewVersion string `json:"newVersion"`
	OldMarker  string `json:"oldMarker"`
	NewMarker  string `json:"newMarker"`
}

func markerSource(target string) (installMarker, error) {
	var m installMarker
	raw, err := readRegular(filepath.Join(target, ".local-source.json"), 64<<10)
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(raw, &m)
	if err == nil && (!filepath.IsAbs(m.Source) || len(m.Files) == 0) {
		err = errors.New("unmanaged installation")
	}
	return m, err
}
func validateCompleteOwned(target, owner string) error {
	marker, err := markerSource(target)
	if err != nil {
		return err
	}
	err = filepath.WalkDir(target, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		name, e := filepath.Rel(target, p)
		if e != nil {
			return e
		}
		if !d.Type().IsRegular() {
			return errors.New("installed files contain a symlink or special file")
		}
		if name != ".local-source.json" && marker.Files[filepath.ToSlash(name)] == "" {
			return fmt.Errorf("unmanaged installed file %s; preserve your changes before updating", name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return validateOwned(target, owner)
}
func (u *updater) progress(s *UpdateStatus, state string) error {
	s.State = state
	switch state {
	case "downloading":
		s.Message = "Downloading the verified release…"
	case "verifying":
		s.Message = "Verifying the release…"
	case "restarting":
		s.Message = "Restarting the Omarchy shell…"
	}
	return u.save(*s)
}
func (u *updater) apply(ctx context.Context) (err error) {
	if u.base().State == "development" || u.base().State == "unsupported" {
		return errors.New("self-updates require the installed managed widget")
	}
	lock, err := u.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = u.recover(ctx); err != nil {
		return err
	}
	s := u.status()
	defer func() {
		if err != nil && u.status().State != "rolled_back" {
			s.State = "failed"
			s.Message = "Update could not finish: " + updateError(err) + ". Try again."
			err = errors.Join(err, u.save(s))
		}
	}()
	if s.Pin == nil {
		return errors.New("check for updates before installing")
	}
	pin := *s.Pin
	if err = pin.validate(); err != nil {
		return err
	}
	cmp, e := compareVersions(s.Installed, pin.Tag)
	if e != nil || cmp >= 0 {
		return errors.New("no newer supported release is available")
	}
	owner, err := markerSource(u.target)
	if err != nil {
		return err
	}
	if err = validateCompleteOwned(u.target, owner.Source); err != nil {
		return err
	}
	originalMarker, err := digest(filepath.Join(u.target, ".local-source.json"))
	if err != nil {
		return err
	}
	// Check before any release requests or archive downloads. This does not
	// freeze the scheduler during a slow download; Reserve checks it again.
	if err = u.desktop.Hold(ctx); err != nil {
		return err
	}
	if err = u.progress(&s, "verifying"); err != nil {
		return err
	}
	// Refetch the pin immediately before preparation; a stale notice is not
	// permission to install a release that is no longer offered.
	metadataCtx, metadataCancel := context.WithTimeout(ctx, 25*time.Second)
	fresh, _, err := u.source.published(metadataCtx, "")
	metadataCancel()
	if err != nil {
		return err
	}
	a, _ := json.Marshal(fresh)
	b, _ := json.Marshal(pin)
	if !bytes.Equal(a, b) {
		return errors.New("release pin changed; check for updates again")
	}
	var progressErr error
	bundle, err := prepareUpdate(ctx, u.source, pin, u.stateDir, updateArchitecture(), func(phase string) {
		if progressErr == nil {
			progressErr = u.progress(&s, phase)
		}
	})
	if err != nil {
		return err
	}
	defer os.RemoveAll(filepath.Dir(bundle))
	if progressErr != nil {
		return progressErr
	}
	files := []string{}
	if err = filepath.WalkDir(bundle, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			n, e := filepath.Rel(bundle, p)
			if e != nil {
				return e
			}
			files = append(files, filepath.ToSlash(n))
		}
		return nil
	}); err != nil {
		return err
	}
	sort.Strings(files)
	t := updateTransaction{Phase: "prepared", Owner: owner.Source, OldVersion: s.Installed, NewVersion: strings.TrimPrefix(pin.Tag, "v")}
	t.OldMarker = originalMarker
	reserved := false
	var recorderLock *os.File
	var recorderProtocol int
	defer func() {
		if reserved {
			recovery, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			u.desktop.Release(recovery)
		}
		if recorderLock != nil {
			_ = recorderLock.Close()
		}
	}()
	_, err = stageUpdateInstall(bundle, u.target, owner.Source, files, func(stage string) error {
		if err := verifyUpdateBundle(stage, pin, updateArchitecture()); err != nil {
			return err
		}
		var err error
		if u.validate != nil {
			err = u.validate(stage)
		} else {
			_, err = updateCommand(ctx, "omarchy", "plugin", "validate", stage)
		}
		if err == nil {
			t.NewMarker, err = digest(filepath.Join(stage, ".local-source.json"))
		}
		return err
	}, func(backup string) error {
		recorderLock, recorderProtocol, err = lockRecorderConfiguration(u.background)
		if err != nil {
			return err
		}
		marker, err := digest(filepath.Join(u.target, ".local-source.json"))
		if err != nil || marker != t.OldMarker {
			return errors.New("installed plugin changed during preparation; check for updates again")
		}
		if err := validateCompleteOwned(u.target, owner.Source); err != nil {
			return err
		}
		if err := compatibleRecorder(bundle, recorderProtocol); err != nil {
			return fmt.Errorf("the update is incompatible: %w", err)
		}
		if err := compatibleRecorder(u.target, recorderProtocol); err != nil {
			return fmt.Errorf("the previous version must support safe rollback: %w", err)
		}
		if err := u.desktop.Reserve(ctx); err != nil {
			return err
		}
		reserved = true
		t.Backup = backup
		return u.writeState("transaction.json", t)
	})
	if err != nil {
		return err
	}
	t.Phase = "activated"
	if err = u.writeState("transaction.json", t); err != nil {
		return u.rollback(t, err, recorderProtocol)
	}
	if err = u.progress(&s, "restarting"); err != nil {
		return u.rollback(t, err, recorderProtocol)
	}
	if err = u.desktop.Restart(ctx); err == nil {
		err = u.desktop.Ready(ctx, t.NewVersion, recorderProtocol != 0)
	}
	if err != nil {
		return u.rollback(t, err, recorderProtocol)
	}
	t.Phase = "complete"
	if err = u.writeState("transaction.json", t); err != nil {
		return u.rollback(t, err, recorderProtocol)
	}
	reserved = false
	s.Installed = t.NewVersion
	s.Available = ""
	s.Pin = nil
	s.State = "updated"
	s.Message = "Updated successfully to Yakker " + t.NewVersion + "."
	if err = u.save(s); err != nil {
		return err
	}
	// Retention is nonfatal and runs only after readiness and the completed
	// journal have been persisted; an unfinished rollback target is never pruned.
	u.backupMaintenanceLocked(true)
	return nil
}
func updateError(err error) string {
	s := strings.Map(func(r rune) rune {
		if r < ' ' || r == '<' || r == '>' || r == '&' {
			return ' '
		}
		return r
	}, err.Error())
	if len(s) > 240 {
		s = s[:240]
	}
	return s
}
func (u *updater) validateTransaction(t updateTransaction) error {
	base := filepath.Join(filepath.Dir(filepath.Dir(u.target)), "plugin-backups")
	if filepath.Dir(t.Backup) != base || !strings.HasPrefix(filepath.Base(t.Backup), "io.github.joega.yakker-") || !filepath.IsAbs(t.Owner) || !digestPattern.MatchString(t.OldMarker) || !digestPattern.MatchString(t.NewMarker) {
		return errors.New("invalid update transaction")
	}
	if _, err := compareVersions(t.OldVersion, t.NewVersion); err != nil {
		return err
	}
	return nil
}
func (u *updater) rollback(t updateTransaction, cause error, recorderProtocol int) error {
	if err := u.validateTransaction(t); err != nil {
		return errors.Join(cause, err)
	}
	old, err := digest(filepath.Join(u.target, ".local-source.json"))
	if err == nil && old == t.OldMarker {
		if err = validateCompleteOwned(u.target, t.Owner); err != nil {
			return errors.Join(cause, err)
		}
		if err = compatibleRecorder(u.target, recorderProtocol); err != nil {
			return errors.Join(cause, err)
		}
	} else {
		backupHash, e := digest(filepath.Join(t.Backup, ".local-source.json"))
		if e != nil || backupHash != t.OldMarker {
			return errors.Join(cause, errors.New("previous installation is unavailable; preserve the update backup"))
		}
		if e = validateCompleteOwned(t.Backup, t.Owner); e != nil {
			return errors.Join(cause, e)
		}
		if e = compatibleRecorder(t.Backup, recorderProtocol); e != nil {
			return errors.Join(cause, e)
		}
		if _, e = os.Lstat(u.target); e == nil {
			if err != nil || old != t.NewMarker {
				return errors.Join(cause, errors.New("installed files changed during update; manual recovery is required"))
			}
			if e = validateCompleteOwned(u.target, t.Owner); e != nil {
				return errors.Join(cause, e)
			}
			if e = unix.Renameat2(unix.AT_FDCWD, u.target, unix.AT_FDCWD, t.Backup, unix.RENAME_EXCHANGE); e != nil {
				return errors.Join(cause, e)
			}

		} else {
			return errors.Join(cause, errors.New("installed plugin was removed; its previous files remain in the update backup"), e)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	progress := u.status()
	_ = u.progress(&progress, "restarting")
	if err = u.desktop.Restart(ctx); err == nil {
		err = u.desktop.Ready(ctx, t.OldVersion, recorderProtocol != 0)
	}
	if err != nil {
		return errors.Join(cause, err)
	}
	t.Phase = "rolled_back"
	if err = u.writeState("transaction.json", t); err != nil {
		return errors.Join(cause, err)
	}
	s := u.status()
	s.State = "rolled_back"
	s.Installed = t.OldVersion
	s.Message = "The update did not start correctly. The previous version was restored."
	_ = u.save(s)
	return cause
}
func (u *updater) recover(ctx context.Context) error {
	var t updateTransaction
	err := u.readState("transaction.json", &t)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if t.Phase == "complete" || t.Phase == "rolled_back" {
		return nil
	}
	if t.Phase != "prepared" && t.Phase != "activated" {
		return errors.New("invalid update transaction phase")
	}
	lock, protocol, err := lockRecorderConfiguration(u.background)
	if err != nil {
		return err
	}
	defer lock.Close()
	return u.rollback(t, errors.New("the previous update was interrupted"), protocol)
}

func (u *updater) pendingRecovery() bool {
	var t updateTransaction
	return u.readState("transaction.json", &t) == nil && (t.Phase == "prepared" || t.Phase == "activated")
}

// Update runs both the user CLI and the installed widget's separate worker.
// --apply must run detached from the QML engine, which is restarted by the worker.
func Update(ctx context.Context, root string, args []string, out io.Writer) error {
	u, err := newUpdater(root)
	if err != nil {
		return err
	}
	action := "--check"
	if len(args) > 1 {
		return errors.New("usage: yakker update [--check|--automatic|--status|--apply|--recover|--enable-automatic|--disable-automatic|--backups|--prune-backups|--startup-backups]")
	}
	if len(args) == 1 {
		action = args[0]
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	var s UpdateStatus
	switch action {
	case "--startup-backups":
		return json.NewEncoder(out).Encode(u.startupBackups(ctx))
	case "--backups", "--prune-backups":
		return backupReport(out, u, action == "--prune-backups")
	case "--help", "-h":
		_, err = fmt.Fprintln(out, "Usage: yakker update [--check|--automatic|--status|--apply|--recover|--enable-automatic|--disable-automatic|--backups|--prune-backups|--startup-backups]")
		return err
	case "--status":
		s = u.status()
	case "--check", "--automatic":
		checkCtx, stop := context.WithTimeout(ctx, 25*time.Second)
		defer stop()
		s, err = u.check(checkCtx, action == "--check")
	case "--apply":
		err = u.apply(ctx)
		s = u.status()
	case "--recover":
		u.root = u.target
		var lock *os.File
		lock, err = u.lock()
		if err == nil {
			defer lock.Close()
			err = u.recover(ctx)
		}
		s = u.status()
		if err != nil && u.pendingRecovery() {
			s.State = "failed"
			s.Message = "Recovery needs attention: " + updateError(err)
			err = errors.Join(err, u.save(s))
		}
	case "--enable-automatic", "--disable-automatic":
		var lock *os.File
		lock, err = u.lock()
		if err == nil {
			defer lock.Close()
			s = u.status()
			s.Automatic = action == "--enable-automatic"
			err = u.save(s)
		}
	default:
		return errors.New("unknown update option; try yakker update --help")
	}
	s.Pin = nil
	if err != nil {
		s.Message = "Update needs attention: " + updateError(err)
		s.State = "failed"
	}
	encodeErr := json.NewEncoder(out).Encode(s)
	return errors.Join(err, encodeErr)
}
