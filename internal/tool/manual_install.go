package tool

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const manualInstallRestart = "Restart required. Stop listening and let shell-owned recordings finish, then run `omarchy restart shell`. Backup cleanup waits until the new build is active."
const backupWaitForPlayer = "Backup cleanup waits for the installed player to start."

type manualInstallActivation struct {
	ID     string        `json:"id"`
	BootID string        `json:"bootId"`
	After  time.Duration `json:"after"`
}

func bootID() (string, error) {
	raw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	id := strings.TrimSpace(string(raw))
	if err == nil && id == "" {
		err = errors.New("boot ID is unavailable")
	}
	return id, err
}

func (u *updater) recordManualInstall(id string) error {
	if id == "" {
		return errors.New("missing manual installation identity")
	}
	boot, err := bootID()
	if err != nil {
		return err
	}
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &now); err != nil {
		return err
	}
	return u.writeState("manual-install.json", manualInstallActivation{id, boot, time.Duration(now.Nano())})
}

// A controller restart alone does not invalidate the shell's cached QML.
func omarchyShellStart(ctx context.Context, pid int) (time.Duration, error) {
	if pid <= 0 {
		return 0, errors.New("running Omarchy shell could not be identified")
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, err
	}
	clock, err := updateCommand(ctx, "getconf", "CLK_TCK")
	if err != nil {
		return 0, err
	}
	ticks, err := strconv.ParseInt(clock, 10, 64)
	if err != nil || ticks <= 0 {
		return 0, errors.New("process clock frequency is unavailable")
	}
	return processStartTime(string(stat), ticks)
}

func processStartTime(stat string, ticksPerSecond int64) (time.Duration, error) {
	// The process name can contain spaces and parentheses. After it, the
	// fields start at process state (field 3); starttime is field 22.
	end := strings.LastIndex(stat, ") ")
	if end < 0 || ticksPerSecond <= 0 {
		return 0, errors.New("invalid process stat")
	}
	parts := strings.Fields(stat[end+2:])
	if len(parts) <= 19 {
		return 0, errors.New("invalid process stat")
	}
	ticks, err := strconv.ParseInt(parts[19], 10, 64)
	if err != nil || ticks <= 0 {
		return 0, errors.New("process start time is unavailable")
	}
	return time.Duration(ticks/ticksPerSecond)*time.Second + time.Duration(ticks%ticksPerSecond)*time.Second/time.Duration(ticksPerSecond), nil
}

func (u *updater) manualInstallWait(ctx context.Context, id string) string {
	var activation manualInstallActivation
	if u.readState("manual-install.json", &activation) != nil || activation.ID != id || activation.After <= 0 || activation.BootID == "" {
		return "Backup cleanup postponed. Rerun `yakker install` to verify the installation."
	}
	status, err := desktopStatus(ctx)
	if err != nil {
		return backupWaitForPlayer
	}
	boot, err := bootID()
	if err != nil {
		return "Backup cleanup waits until the Omarchy shell can be verified."
	}
	// A reboot also replaces the shell, so compare ticks only within a boot.
	if boot == activation.BootID {
		launched, err := omarchyShellStart(ctx, status.ShellPID)
		if err != nil || launched < activation.After {
			return manualInstallRestart
		}
	}
	installed := u.base().Installed
	if installed == "" || !status.readyFor(installed, false) {
		return backupWaitForPlayer
	}
	return ""
}
