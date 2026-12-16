package recording

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/joega/yakker/internal/updatestate"
)

const BackgroundUnit = "yakker-recording.service"

type Background struct {
	DataDir, RuntimeBase string
	standalone           bool
}

// StandaloneBackground gives each standalone library its own login unit.
// The Omarchy widget continues to own yakker-recording.service.
func StandaloneBackground(dir string) Background {
	return Background{DataDir: filepath.Clean(dir), standalone: true}
}

func (b Background) unitName() string {
	if !b.standalone {
		return BackgroundUnit
	}
	return fmt.Sprintf("yakker-gio-%x.service", sha256.Sum256([]byte(b.DataDir)))
}

type backgroundPreferences struct {
	Enabled         bool `json:"enabled"`
	SleepProtection bool `json:"sleepProtection"`
	Protocol        int  `json:"protocol,omitempty"`
}

func (b Background) dir() string { return filepath.Join(b.DataDir, "background") }

func (b Background) preferences() (backgroundPreferences, error) {
	var prefs backgroundPreferences
	dir := b.dir()
	if err := ownedDirectory(dir, 0077); err != nil {
		if os.IsNotExist(err) {
			return prefs, nil
		}
		return prefs, err
	}
	raw, err := readMetadataFile(filepath.Join(dir, "preferences.json"), 4096)
	if os.IsNotExist(err) {
		return prefs, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &prefs)
	}
	return prefs, err
}

func (b Background) writePreferences(prefs backgroundPreferences) error {
	raw, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	return writeServiceFile(b.dir(), "preferences.json", strings.NewReader(string(raw)+"\n"), 0600)
}

// Enabled fails closed when the opt-in preference cannot be read.
func (b Background) Enabled() (bool, error) {
	prefs, err := b.preferences()
	return prefs.Enabled || err != nil, err
}

// Protocol reports the protocol required by the installed service, including
// when it is stopped or unreachable. Zero denotes shell-owned recording.
func (b Background) Protocol() (int, error) {
	prefs, err := b.preferences()
	if err != nil || !prefs.Enabled {
		return 0, err
	}
	if prefs.Protocol == 0 {
		return 1, nil
	}
	return prefs.Protocol, nil
}

func (b Background) SleepProtection() bool {
	prefs, _ := b.preferences()
	return prefs.SleepProtection
}

func (b Background) Client() ServiceClient {
	return ServiceClient{RuntimeBase: b.RuntimeBase, DataDir: b.DataDir}
}

// LockConfiguration serializes changes in recorder ownership with replacement
// of the widget. The stable service never needs this lock to capture audio.
func (b Background) LockConfiguration() (*os.File, error) {
	return lockFile(b.DataDir, "background.lock")
}

func ManageBackground(ctx context.Context, args []string, output io.Writer) error {
	if len(args) != 1 || args[0] != "status" && args[0] != "disable" {
		return errors.New("Usage: yakker background status|disable")
	}
	dir, err := DataDirectory("")
	if err != nil {
		return err
	}
	background := Background{DataDir: dir}
	if args[0] == "disable" {
		if err := background.Disable(ctx); err != nil {
			return err
		}
	} else {
		enabled, err := background.Enabled()
		if err != nil {
			return err
		}
		if enabled {
			reply, err := background.Client().Request(Request{Action: "snapshot"})
			if err != nil {
				return err
			}
			if reply.Snapshot == nil {
				return ErrServiceProtocol
			}
			_, err = fmt.Fprintf(output, "Background recording is running (%d active captures).\n", reply.Snapshot.ActiveCount)
			return err
		}
	}
	_, err = fmt.Fprintln(output, "Background recording is off.")
	return err
}

func (b Background) Enable(ctx context.Context, manager *Manager, controllerPath string) error {
	update, err := updatestate.LockIdle()
	if err != nil {
		return errors.New("Finish the app update or recovery before enabling background recording")
	}
	defer update.Close()
	change, err := b.LockConfiguration()
	if err != nil {
		return err
	}
	defer change.Close()
	if enabled, err := b.Enabled(); err != nil || enabled {
		return errors.New("Background recording is already enabled or its preferences are unavailable")
	}
	if err := manager.reserveHandoff(); err != nil {
		return err
	}
	defer manager.releaseHandoff()
	if err := b.install(controllerPath); err != nil {
		return fmt.Errorf("Could not install the background recorder: %w", err)
	}
	// Register the unit before transferring ownership. If the user manager
	// cannot register it, the widget continues to own the index.
	if err := b.systemctl(ctx, "enable", filepath.Join(b.dir(), b.unitName())); err != nil {
		return err
	}
	prefs := backgroundPreferences{Enabled: true, SleepProtection: manager.Snapshot().SleepProtectionEnabled, Protocol: ServiceProtocol}
	if err := b.writePreferences(prefs); err != nil {
		return err
	}
	// The opted-in preference must reach disk before the old owner releases
	// the index, so another widget cannot start a scheduler in between.
	if err := manager.Close(); err != nil {
		return fmt.Errorf("Could not finish handing off recording storage: %w", err)
	}
	if err := b.systemctl(ctx, "start", b.unitName()); err != nil {
		return err
	}
	return b.waitForService(ctx)
}

// Start retries an opted-in service using its installed executable.
func (b Background) Start(ctx context.Context) error {
	change, err := b.LockConfiguration()
	if err != nil {
		return err
	}
	defer change.Close()
	protocol, err := b.Protocol()
	if err != nil || protocol == 0 {
		return errors.New("Background recording preferences are unavailable or disabled")
	}
	if protocol != ServiceProtocol {
		return ErrServiceProtocol
	}
	if b.inspectBackgroundUnit(ctx).result == "start-limit-hit" {
		if err := b.systemctl(ctx, "reset-failed", b.unitName()); err != nil {
			return err
		}
	}
	if err := b.systemctl(ctx, "enable", "--now", filepath.Join(b.dir(), b.unitName())); err != nil {
		return err
	}
	return b.waitForService(ctx)
}

func (b Background) waitForService(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	client := b.Client()
	for {
		if _, err := client.Request(Request{Action: "snapshot"}); !errors.Is(err, ErrServiceUnavailable) {
			return err
		}
		select {
		case <-ctx.Done():
			return ErrServiceUnavailable
		case <-ticker.C:
		}
	}
}

func (b Background) Disable(ctx context.Context) error {
	change, err := b.LockConfiguration()
	if err != nil {
		return err
	}
	defer change.Close()
	prefs, err := b.preferences()
	if err != nil || !prefs.Enabled {
		return err
	}
	client := b.Client()
	var index *os.File
	if _, err = client.Request(Request{Action: "reserveHandoff"}); err != nil {
		if !errors.Is(err, ErrServiceUnavailable) && !errors.Is(err, ErrServiceProtocol) {
			return err
		}
		// A failed or unreachable unit is safe to disable only if nobody
		// holds the index. Keep that lock until systemd has stopped the unit.
		var lockErr error
		index, lockErr = lockFile(b.DataDir, "recordings.lock")
		if lockErr != nil {
			return errors.New("Cannot confirm the background recorder is idle. Restore its connection and try again")
		}
		defer index.Close()
	} else {
		defer client.Request(Request{Action: "releaseHandoff"})
	}
	stopErr := b.systemctl(ctx, "disable", "--now", b.unitName())
	if stopErr != nil && index == nil {
		return stopErr
	}
	// Preserve the most recently saved sleep setting if it changed while the
	// service was handling the idle reservation.
	prefs, err = b.preferences()
	if err != nil {
		return err
	}
	prefs.Enabled = false
	return errors.Join(stopErr, b.writePreferences(prefs))
}

func (b Background) install(controllerPath string) error {
	if err := os.MkdirAll(b.dir(), 0700); err != nil {
		return err
	}
	if err := ownedDirectory(b.dir(), 0077); err != nil {
		return err
	}
	src, err := os.Open(controllerPath)
	if err != nil {
		return err
	}
	defer src.Close()
	binary := filepath.Join(b.dir(), "yakker-controller")
	quotedBinary, err := quoteUnitArgument(binary)
	if err != nil {
		return err
	}
	quotedDataDir, err := quoteUnitArgument(b.DataDir)
	if err != nil {
		return err
	}
	if err := writeServiceFile(b.dir(), "yakker-controller", src, 0700); err != nil {
		return err
	}
	unit := `[Unit]
Description=Yakker background recording
StartLimitIntervalSec=60
StartLimitBurst=4

[Service]
Type=exec
ExecStart=:` + quotedBinary + ` --recording-service ` + quotedDataDir + `
Restart=on-failure
RestartSec=3s
TimeoutStopSec=25s
KillMode=mixed
UMask=0077

[Install]
WantedBy=default.target
`
	return writeServiceFile(b.dir(), b.unitName(), strings.NewReader(unit), 0600)
}

func quoteUnitArgument(value string) (string, error) {
	if strings.ContainsAny(value, "\x00\n\r") {
		return "", errors.New("unsupported background installation path")
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(value) + `"`, nil
}

func writeServiceFile(dir, name string, body io.Reader, mode os.FileMode) error {
	file, err := os.CreateTemp(dir, ".background-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := file.Chmod(mode); err != nil {
		return err
	}
	if _, err := io.Copy(file, body); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(dir, name)); err != nil {
		return err
	}
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func (b Background) systemctl(ctx context.Context, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemctl", append([]string{"--user", "--no-ask-password"}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.Join(strings.Fields(string(output)), " ")
		if message == "" {
			message = err.Error()
		}
		if len(message) > 300 {
			message = message[:300]
		}
		return fmt.Errorf("Could not manage %s: %s", b.unitName(), message)
	}
	return nil
}
