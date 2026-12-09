package tool

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/joega/yakker/internal/recording"
	"golang.org/x/sys/unix"
)

const supportInputLimit = 16 << 10

// The UI supplies a small snapshot of running state. The folder is used only
// for a read-only storage probe and never enters the report snapshot.
type supportInput struct {
	ControllerReady bool   `json:"controllerReady"`
	Playback        string `json:"playback"`
	Recorder        string `json:"recorder"`
	Folder          string `json:"folder"`
	UsedBytes       int64  `json:"usedBytes"`
	CapBytes        int64  `json:"capBytes"`
	ReserveBytes    int64  `json:"reserveBytes"`
	Update          string `json:"update"`
	UpdateHeld      bool   `json:"updateHeld"`
	RecoveryNeeded  bool   `json:"recoveryNeeded"`
	RecentFailure   string `json:"recentFailure"`
}

type supportSnapshot struct {
	Version    string `json:"version"`
	Controller string `json:"controller"`
	Playback   string `json:"playback"`
	Player     string `json:"player"`
	Encoder    string `json:"encoder"`
	Recorder   string `json:"recorder"`
	Background string `json:"background"`
	Storage    string `json:"storage"`
	Update     string `json:"update"`
	Recovery   string `json:"recovery"`
	Recent     string `json:"recent"`
}

type supportCheck struct {
	Label  string `json:"label"`
	Status string `json:"status"`
	Action string `json:"action,omitempty"`
}

type supportAdvice struct {
	status string
	action string
}

var supportVersion = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

// Both preview and export render the same frozen snapshot. Treat even a saved
// snapshot as untrusted: only known codes and a numeric version can be rendered.
func renderSupport(s *supportSnapshot) ([]supportCheck, string) {
	checks := make([]supportCheck, 0, 11)
	add := func(label string, code *string, choices map[string]supportAdvice) {
		advice, ok := choices[*code]
		if !ok {
			*code = ""
			advice = supportAdvice{status: "Unknown"}
		}
		checks = append(checks, supportCheck{label, advice.status, advice.action})
	}
	version := "Unknown"
	if supportVersion.MatchString(s.Version) {
		version = s.Version
	} else {
		s.Version = ""
	}
	checks = append(checks, supportCheck{Label: "Yakker version", Status: version})
	add("Controller", &s.Controller, map[string]supportAdvice{
		"ready": {"Ready", ""}, "disconnected": {"Not responding", "Reopen Yakker. If it stays unavailable, reinstall the current release."},
	})
	add("Playback", &s.Playback, map[string]supportAdvice{
		"stopped": {"Stopped", ""}, "playing": {"Playing", ""}, "paused": {"Paused", ""},
		"connecting":  {"Connecting", ""},
		"retrying":    {"Reconnecting", "Check your connection if retries continue."},
		"error":       {"Playback failed", "Check your connection and try another station. If only one station fails, its stream may be unavailable."},
		"saved-error": {"Saved audio could not play", "Check that the recording folder is mounted and the file is available in Library."},
	})
	add("mpv", &s.Player, map[string]supportAdvice{
		"found": {"Found", ""}, "missing": {"Missing", "Install mpv and reopen Yakker."},
	})
	add("Recording tools", &s.Encoder, map[string]supportAdvice{
		"ready":   {"FFmpeg with libopus and FFprobe found", ""},
		"encoder": {"FFmpeg or libopus unavailable", "Install or repair FFmpeg with libopus, then reopen Yakker."},
		"probe":   {"FFprobe missing", "Install FFprobe, then reopen Yakker."},
	})
	add("Recording metadata", &s.Recorder, map[string]supportAdvice{
		"ready":       {"Ready", ""},
		"unavailable": {"Unavailable", "Check Recording metadata in Settings → Storage and reopen Yakker if the problem persists."},
		"index":       {"Index needs attention", "Review Recording metadata in Settings → Storage. Preview a known-good backup before restoring."},
		"backup":      {"Backup needs attention", "Check write access and free space for Yakker’s data directory. Try Back up now again."},
		"issue":       {"Recorder reported an issue", "Review the affected entry in Library and check recording tools and storage below."},
	})
	add("Background recording", &s.Background, map[string]supportAdvice{
		"off":          {"Off", ""},
		"running":      {"Service running", ""},
		"starting":     {"Service starting", "Wait for the recorder to reconnect, then refresh."},
		"stopped":      {"Service stopped", "Choose Retry background service in Settings → Storage."},
		"failed":       {"Service failed", "Choose Retry background service. If it fails again, save a support report."},
		"missing":      {"Service missing", "Choose Retry background service to register and start it again."},
		"unreachable":  {"Service unreachable", "Check that your systemd user session is available, then choose Retry background service."},
		"masked":       {"Service masked", "Unmask the Yakker user service before retrying, or disable background recording in Storage."},
		"incompatible": {"Incompatible recorder version", "Use a widget compatible with the installed recorder. To replace the recorder, disable and re-enable it while idle."},
		"settings":     {"Service settings unreadable", "Check access to Yakker’s data directory before retrying."},
	})
	add("Recording storage", &s.Storage, map[string]supportAdvice{
		"ready":        {"Folder accessible and above the free-space reserve", ""},
		"missing":      {"Folder not found", "Mount or create the recording folder, or select an available folder in Storage."},
		"inaccessible": {"Folder unavailable or not writable", "Check the drive and folder permissions, or choose another recording folder."},
		"reserve":      {"Free-space reserve reached", "Free space on the recording drive or choose a folder on a different drive."},
		"cap":          {"Library limit reached", "Free space in the Library or increase its limit in Storage."},
		"unknown":      {"Folder not checked", "Open Storage when the controller is ready, then refresh diagnostics."},
	})
	add("App updates", &s.Update, map[string]supportAdvice{
		"idle":    {"Awaiting a check", "Use Check now in Settings → Listening."},
		"current": {"Up to date", ""}, "available": {"Update available", "Open Settings → Listening to review the update."},
		"publishing":  {"Release files still publishing", "Try Check now again later."},
		"busy":        {"In progress", "Wait for the update to finish."},
		"updated":     {"Updated successfully", ""},
		"held":        {"Waiting for listening or recording activity", "Review the hold in App updates. Try again when Yakker is idle."},
		"failed":      {"Update failed", "Review update recovery below. If no recovery is pending, check your connection and use Check now."},
		"rolled_back": {"Previous version restored", "Use Check now before retrying the update."},
		"development": {"Running from a checkout", "Use an installed release for app updates."},
		"unsupported": {"Update unavailable", "Install the current release to enable app updates."},
	})
	add("Update recovery", &s.Recovery, map[string]supportAdvice{
		"none":    {"No pending recovery", ""},
		"pending": {"Recovery pending", "Finish listening and recording, then reopen Yakker or use Check now to resume recovery."},
		"invalid": {"Recovery journal unreadable or invalid", "Preserve the plugin backups and update state. Save this report before seeking support."},
	})
	add("Latest issue", &s.Recent, map[string]supportAdvice{
		"none":       {"None observed", ""},
		"controller": {"Controller disconnected", "Reopen Yakker and refresh this report."},
		"playback":   {"Playback failed", "Check the connection or try a different station."},
		"recording":  {"Recording or metadata operation failed", "Review Library or Recording metadata for the affected item."},
		"update":     {"Update failed or rolled back", "Review App updates and Update recovery."},
	})
	var report strings.Builder
	report.WriteString("Yakker support report (format 1)\n")
	for _, check := range checks {
		fmt.Fprintf(&report, "%s: %s\n", check.Label, check.Status)
		if check.Action != "" {
			fmt.Fprintf(&report, "  Next: %s\n", check.Action)
		}
	}
	return checks, report.String()
}

func supportStorage(in supportInput) string {
	if !in.ControllerReady || !filepath.IsAbs(in.Folder) || len(in.Folder) > 4096 {
		return "unknown"
	}
	var fs unix.Statfs_t
	if err := unix.Statfs(in.Folder, &fs); errors.Is(err, os.ErrNotExist) {
		return "missing"
	} else if err != nil {
		return "inaccessible"
	}
	info, err := os.Stat(in.Folder)
	if err != nil || !info.IsDir() || unix.Faccessat(unix.AT_FDCWD, in.Folder, unix.W_OK|unix.X_OK, unix.AT_EACCESS) != nil || fs.Flags&unix.ST_RDONLY != 0 {
		return "inaccessible"
	}
	if in.ReserveBytes > 0 && fs.Bsize > 0 && fs.Bavail <= uint64(in.ReserveBytes)/uint64(fs.Bsize) {
		return "reserve"
	}
	if in.CapBytes > 0 && in.UsedBytes >= in.CapBytes {
		return "cap"
	}
	return "ready"
}

func supportRecovery(u *updater, pending bool) string {
	raw, err := readRegular(filepath.Join(u.stateDir, "transaction.json"), 32768)
	if errors.Is(err, os.ErrNotExist) {
		if pending {
			return "pending"
		}
		return "none"
	}
	var tx updateTransaction
	if err != nil || json.Unmarshal(raw, &tx) != nil || u.validateTransaction(tx) != nil {
		return "invalid"
	}
	switch tx.Phase {
	case "prepared", "activated":
		return "pending"
	case "complete", "rolled_back":
		return "none"
	default:
		return "invalid"
	}
}

func collectSupport(ctx context.Context, root string, in supportInput) (supportSnapshot, error) {
	u, err := newUpdater(root)
	if err != nil {
		return supportSnapshot{}, errors.New("could not locate Yakker’s update state")
	}
	result := supportSnapshot{
		Version: u.base().Installed, Controller: "disconnected", Playback: in.Playback,
		Player: "found", Encoder: "ready", Recorder: in.Recorder, Storage: supportStorage(in),
		Background: u.background.Diagnostic(ctx),
		Update:     in.Update, Recovery: supportRecovery(u, in.RecoveryNeeded), Recent: in.RecentFailure,
	}
	if in.ControllerReady {
		result.Controller = "ready"
	} else {
		result.Recorder = "unavailable"
	}
	if _, err := exec.LookPath("mpv"); err != nil {
		result.Player = "missing"
	}
	if issue := recording.DependencyIssue(ctx); strings.HasPrefix(issue, "recording probe") {
		result.Encoder = "probe"
	} else if issue != "" {
		result.Encoder = "encoder"
	}
	switch in.Update {
	case "downloading", "verifying", "restarting":
		result.Update = "busy"
	case "available":
		if in.UpdateHeld {
			result.Update = "held"
		}
	}
	return result, nil
}

func writeSupport(path, report string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || len(path) > 4096 || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return errors.New("choose a new local report filename")
	}
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return errors.New("could not open the report folder")
	}
	defer dir.Close()
	name := filepath.Base(path)
	f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return errors.New("could not save the report. Choose a writable folder and a new filename")
	}
	_, writeErr := io.WriteString(f, report)
	if err := errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		_ = dir.Remove(name)
		return errors.New("could not write the report")
	}
	directory, err := dir.Open(".")
	if err != nil {
		return errors.New("report written but folder sync could not be confirmed")
	}
	err = errors.Join(directory.Sync(), directory.Close())
	if err != nil {
		return errors.New("report written but folder sync could not be confirmed")
	}
	return nil
}

func Support(ctx context.Context, root string, args []string, in io.Reader, out io.Writer) error {
	preview := len(args) == 1 && args[0] == "--preview"
	save := len(args) == 1 && args[0] == "--save"
	if !preview && !save {
		return errors.New("usage: yakker support --preview | --save (reads one JSON line from stdin)")
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 1024), supportInputLimit)
	if !scanner.Scan() {
		return errors.New("support data is missing or too large")
	}
	var snapshot supportSnapshot
	var path string
	if preview {
		var input supportInput
		if json.Unmarshal(scanner.Bytes(), &input) != nil {
			return errors.New("could not read app health")
		}
		var err error
		snapshot, err = collectSupport(ctx, root, input)
		if err != nil {
			return err
		}
	} else {
		var request struct {
			Path     string           `json:"path"`
			Snapshot *supportSnapshot `json:"snapshot"`
		}
		if json.Unmarshal(scanner.Bytes(), &request) != nil || request.Snapshot == nil {
			return errors.New("could not read the report preview")
		}
		path, snapshot = request.Path, *request.Snapshot
	}
	checks, report := renderSupport(&snapshot)
	if save {
		return writeSupport(path, report)
	}
	return json.NewEncoder(out).Encode(struct {
		Snapshot supportSnapshot `json:"snapshot"`
		Checks   []supportCheck  `json:"checks"`
		Report   string          `json:"report"`
	}{snapshot, checks, report})
}
