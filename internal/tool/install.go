package tool

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/joega/yakker/internal/radio"
	"golang.org/x/sys/unix"
)

var installFiles = []string{
	"recording-protocol.json",
	"DiagnosticsCard.qml",
	"MetadataCard.qml",
	"tools/native-ui-ci.md",
	"docs/yakker-bar-states.png", "docs/yakker-bar-tooltips.png",
	"manifest.json", "qmldir", "BarWidget.qml",
	"Panel.qml", "RadioService.qml", "RecordingNotices.js", "StationLogo.qml", "RecordingsView.qml", "FocusButton.qml", "FocusIcon.qml", "StationPicker.qml", "MarqueeText.qml", "StateCard.qml", "FocusTextField.qml", "FocusDropdown.qml", "FocusSlider.qml", "ClipEditor.qml",
	"assets/wbz-am.png", "assets/wbur.png", "assets/wins.png",
	"assets/wnyc-fm.png", "assets/knx-am.png", "assets/kpcc.png",
	"assets/wbbm-am.png", "assets/kyw-am.png", "assets/wwj-am.png",
	"assets/kcfr.png", "assets/know.png", "assets/kuow.png",
	"assets/kpbs.png",
	"assets/sports-hub.png", "assets/weei-fm.png", "assets/wscr.webp",
	"assets/wxyt-fm.webp", "assets/espn-new-york.png", "assets/wfan.webp",
	"assets/wip-fm.webp", "assets/kdka-fm.png", "assets/tsn-1050.png",
	"assets/wbns-fm.png", "assets/wkrk-fm.webp", "assets/kwfn-fm.webp",
	"assets/wzgc-fm.webp", "assets/kkfn-fm.webp", "assets/klac.png",
	"assets/krld-fm.webp", "assets/kfan.png",
	"assets/kiro-am.webp", "assets/sportsnet-590.png", "assets/tsn-690.png",
	"assets/talksport.png", "assets/talksport-2.png", "assets/bbc-radio-5-live.png",
	"assets/off-the-ball.png", "assets/README.md", "yakker-controller", "yakker", "UpdateService.qml", "UpdateCard.qml", "BackupCard.qml",
	"stations.json", "README.md", "LICENSE", "docs/releases/1.6.0.md", "docs/releases/1.7.0.md", "docs/releases/1.8.0.md", "docs/releases/1.8.1.md", "docs/releases/1.9.0.md", "docs/releases/1.9.1.md", "docs/releases/1.9.2.md", "docs/releases/1.9.3.md",
	"tools/upgrade-acceptance.md",
	"docs/releases/1.9.4.md",
	"docs/releases/1.10.0.md",
	"docs/releases/1.11.0.md",
	"docs/yakker-popup.png", "docs/yakker-stations.png", "docs/yakker-dvr.png",
	"docs/yakker-recordings.png", "docs/yakker-schedule.png", "docs/yakker-settings.png",
	"docs/yakker-recording-player.png", "docs/yakker-storage.png", "docs/screenshots.md",
	"docs/yakker-schedules.png", "docs/yakker-record-now.png", "docs/yakker-notifications.png",
	"docs/yakker-custom-station.png", "docs/yakker-sleep-timer.png", "docs/yakker-recording-details.png",
	"docs/yakker-empty-library.png", "docs/yakker-empty-search.png",
	"docs/yakker-connection-error.png", "docs/yakker-empty-stations.png",
	"docs/yakker-recording-parts.png",
}

type installMarker struct {
	Source        string            `json:"source"`
	Files         map[string]string `json:"files"`
	ManualInstall string            `json:"manualInstall,omitempty"`
}

func digest(path string) (string, error) {
	data, err := readRegular(path, 32<<20)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
func command(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}
func validateOwned(target, source string) error {
	info, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to overwrite an unmanaged plugin: %s", target)
	}
	data, err := os.ReadFile(filepath.Join(target, ".local-source.json"))
	if err != nil {
		return fmt.Errorf("refusing to overwrite an unmanaged plugin: %s", target)
	}
	var marker installMarker
	if err = json.Unmarshal(data, &marker); err != nil {
		return err
	}
	if marker.Source != source || len(marker.Files) == 0 {
		return fmt.Errorf("installed plugin belongs to another source checkout or has no file manifest")
	}
	for name, want := range marker.Files {
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unsafe installed marker path %q", name)
		}
		got, err := digest(filepath.Join(target, name))
		if err != nil || got != want {
			return fmt.Errorf("installed %s was edited; preserve your changes before reinstalling", name)
		}
	}
	return nil
}

// owner remains the original installation source, even when a verified release
// supplies the new files. Self-updates never rewrite the user's checkout.
func stageUpdateInstall(source, target, owner string, files []string, validate func(string) error, beforeReplace func(string) error) (string, error) {
	return stageInstallFiles(source, target, owner, files, "", validate, beforeReplace)
}

// Stage and validate the complete replacement before touching the installed copy.
func stageInstallFiles(source, target, owner string, files []string, manualInstall string, validate func(string) error, beforeReplace func(string) error) (string, error) {
	if err := validateOwned(target, owner); err != nil {
		return "", err
	}
	for _, name := range files {
		if !filepath.IsLocal(name) {
			return "", fmt.Errorf("unsafe install path")
		}
		info, err := os.Lstat(filepath.Join(source, name))
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("install source must be a regular file: %s", name)
		}
		if (name == "yakker-controller" || name == "yakker") && info.Mode().Perm()&0111 == 0 {
			return "", fmt.Errorf("%s is not executable; run make build first", name)
		}
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return "", err
	}
	temp, err := os.MkdirTemp(parent, ".yakker-stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	stage := filepath.Join(temp, radio.PluginID)
	if err = os.Mkdir(stage, 0755); err != nil {
		return "", err
	}
	marker := installMarker{Source: owner, Files: map[string]string{}, ManualInstall: manualInstall}
	for _, name := range files {
		src := filepath.Join(source, name)
		dst := filepath.Join(stage, name)
		data, err := os.ReadFile(src)
		if err != nil {
			return "", err
		}
		info, err := os.Stat(src)
		if err != nil {
			return "", err
		}
		if err = os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return "", err
		}
		if err = os.WriteFile(dst, data, info.Mode().Perm()); err != nil {
			return "", err
		}
		checksum, err := digest(dst)
		if err != nil {
			return "", err
		}
		marker.Files[name] = checksum
	}
	data, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(stage, ".local-source.json"), append(data, '\n'), 0644); err != nil {
		return "", err
	}
	if err = validate(stage); err != nil {
		return "", err
	}
	// Recheck after staging so edits made during preparation are not overwritten.
	if err = validateOwned(target, owner); err != nil {
		return "", err
	}
	backup := ""
	if _, err = os.Lstat(target); err == nil {
		backupRoot := filepath.Join(filepath.Dir(parent), "plugin-backups")
		if err = os.MkdirAll(backupRoot, 0700); err != nil {
			return "", err
		}
		backup = filepath.Join(backupRoot, filepath.Base(target)+"-"+time.Now().Format("20060102-150405.000000000"))
		if beforeReplace != nil {
			if err = beforeReplace(backup); err != nil {
				return "", err
			}
		}
		// Place the complete replacement beside the retained installation,
		// then exchange directories atomically. Even a killed updater leaves
		// a complete, launchable plugin at target and a recoverable backup.
		if err = os.Rename(stage, backup); err != nil {
			return "", err
		}
		if err = unix.Renameat2(unix.AT_FDCWD, target, unix.AT_FDCWD, backup, unix.RENAME_EXCHANGE); err != nil {
			_ = os.Rename(backup, stage)
			return "", fmt.Errorf("atomic plugin replacement failed: %w", err)
		}
		return backup, nil
	} else if !os.IsNotExist(err) {
		return "", err
	} else if beforeReplace != nil {
		return "", fmt.Errorf("the plugin was removed during update; installation left unchanged")
	}
	if err = os.Rename(stage, target); err != nil {
		if backup != "" {
			if restoreErr := os.Rename(backup, target); restoreErr != nil {
				return "", fmt.Errorf("install failed: %v; restoring %s failed: %w", err, backup, restoreErr)
			}
		}
		return "", err
	}
	return backup, nil
}

func Install(ctx context.Context, root string, out io.Writer) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if _, err = command("omarchy", "plugin", "validate", root); err != nil {
		return err
	}
	u, err := newUpdater(root)
	if err != nil {
		return err
	}
	lock, err := u.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	if u.pendingRecovery() {
		return fmt.Errorf("finish Yakker update recovery before reinstalling")
	}
	recorderLock, protocol, err := lockRecorderConfiguration(u.background)
	if err != nil {
		return err
	}
	defer recorderLock.Close()
	if err := compatibleRecorder(root, protocol); err != nil {
		return err
	}
	manualInstall := ""
	if _, err := os.Lstat(u.target); err == nil {
		manualInstall = rand.Text()
	} else if !os.IsNotExist(err) {
		return err
	}
	backup, err := stageInstallFiles(root, u.target, root, installFiles, manualInstall, func(stage string) error {
		_, err := command("omarchy", "plugin", "validate", stage)
		return err
	}, nil)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Installed", radio.PluginID, "into", u.target)
	if backup != "" {
		fmt.Fprintln(out, "Previous installation saved at", backup)
		// Record the cutoff after the atomic exchange. An interrupted install
		// with no matching cutoff keeps its backups until a reinstall succeeds.
		if err := u.recordManualInstall(manualInstall); err != nil {
			return fmt.Errorf("files installed and backups kept. Rerun yakker install to record activation: %w", err)
		}
		fmt.Fprintln(out, manualInstallRestart)
	}
	if _, err = command("omarchy-shell", "shell", "rescanPlugins"); err != nil {
		return err
	}
	discovered := false
	for i := 0; i < 40; i++ {
		output, err := command("omarchy", "plugin", "list", "--json")
		if err != nil {
			return err
		}
		var plugins []struct {
			ID string `json:"id"`
		}
		if err = json.Unmarshal([]byte(output), &plugins); err != nil {
			return err
		}
		for _, p := range plugins {
			if p.ID == radio.PluginID {
				discovered = true
			}
		}
		if discovered {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !discovered {
		return fmt.Errorf("shell did not discover Yakker after rescan")
	}
	if _, err = command("omarchy", "plugin", "enable", radio.PluginID); err != nil {
		return err
	}
	if backup != "" {
		return nil
	}
	for i := 0; i < 40; i++ {
		status, err := desktopStatus(ctx)
		if err == nil && status.Ready {
			fmt.Fprintln(out, "Yakker is ready. Click its bar icon and choose a station, then Play live.")
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("widget installed, but helper not ready; after a controller update, stop playback and restart the shell to load the new code")
}
