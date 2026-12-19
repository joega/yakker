package tool

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/joega/yakker/internal/updatestate"
)

const stableDesktopURL = "https://raw.githubusercontent.com/joega/yakker/main/packaging/desktop-stable.json"
const betaURL = "https://raw.githubusercontent.com/joega/yakker/main/packaging/desktop-preview.json"
const betaID = "io.github.joega.yakker-gio"
const betaFile = "desktop-beta.json"
const welcomeFile = "desktop-2-welcome.json"

// Never infer Desktop from GitHub's latest release, or accept a download URL
// from an update response. Keep the 1.x update pin and protocol independent.
var desktopPattern = regexp.MustCompile(`^2\.([01])\.(?:0-(beta|rc)\.([1-9][0-9]{0,6})|(0|[1-9][0-9]{0,6}))$`)

type betaPin struct {
	Schema  int           `json:"schemaVersion"`
	Version string        `json:"version"`
	Image   UpdateArchive `json:"linuxAMD64"`
}

// Reserve three seven-digit ranges per minor release for betas, RCs
// and stable patches. Existing 2.0 ranks stay unchanged. Zero indicates
// an unsupported version. Rank one is reserved for the unsupported 2.0.0-beta.1.
func desktopRank(v string) int {
	m := desktopPattern.FindStringSubmatch(v)
	if m == nil {
		return 0
	}
	const stage = 10_000_000
	minor, _ := strconv.Atoi(m[1])
	base := minor * 3 * stage
	if m[2] == "" {
		patch, _ := strconv.Atoi(m[4])
		return base + 2*stage + patch
	}
	n, _ := strconv.Atoi(m[3])
	if m[2] == "rc" {
		return base + stage + n
	}
	return base + n
}
func (s updateSource) beta(ctx context.Context, preview bool) (betaPin, error) {
	var pin betaPin
	url := stableDesktopURL
	if preview {
		url = betaURL
	}
	raw, err := s.get(ctx, url, 4096)
	if err != nil {
		return pin, errors.New("Cannot reach the Desktop channel. Check your connection and try again.")
	}
	if json.Unmarshal(raw, &pin) != nil || pin.Schema != 1 || desktopRank(pin.Version) < 2 || (!preview && strings.Contains(pin.Version, "-")) || !digestPattern.MatchString(pin.Image.SHA256) || pin.Image.Size <= 0 || pin.Image.Size > 32<<20 {
		return betaPin{}, errors.New("The Desktop listing is invalid. Nothing was installed.")
	}
	return pin, nil
}
func (s updateSource) betaImage(ctx context.Context, pin betaPin) ([]byte, error) {
	url := updateRepository + "/releases/download/v" + pin.Version + "/Yakker-" + pin.Version + "-linux-x86_64.AppImage"
	data, err := s.get(ctx, url, pin.Image.Size)
	if err != nil || int64(len(data)) != pin.Image.Size || fmt.Sprintf("%x", sha256.Sum256(data)) != pin.Image.SHA256 {
		return nil, errors.New("Could not download and verify Desktop. Nothing was installed.")
	}
	return data, nil
}

type betaState struct {
	NextCheck       int64
	Announced       string
	Enabled         bool
	Preview         bool
	Checked         betaPin
	Active, Pending *betaReceipt
}
type betaStatus struct {
	NextCheck      int64  `json:"nextCheck"`
	WelcomePending bool   `json:"welcomePending,omitempty"`
	Busy           bool   `json:"busy,omitempty"`
	InBar          bool   `json:"inBar"`
	OK             bool   `json:"ok"`
	Enabled        bool   `json:"enabled"`
	Preview        bool   `json:"preview"`
	Supported      bool   `json:"supported"`
	Version        string `json:"version"`
	Installed      string `json:"installed"`
	Message        string `json:"message"`
	CanRollback    bool   `json:"canRollback"`
}

func Beta(ctx context.Context, root string, args []string, input io.Reader, output io.Writer) error {
	u, err := newUpdater(root)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	st := betaStatus{Supported: runtime.GOOS == "linux" && runtime.GOARCH == "amd64" && u.base().State == "idle"}
	if st.Supported {
		err = u.betaCommand(ctx, args, input, &st)
	} else {
		st.Message = "Desktop requires a managed Linux x86-64 widget."
	}
	st.OK = err == nil
	if err != nil {
		st.Message = err.Error()
	}
	if e := json.NewEncoder(output).Encode(st); e != nil {
		return e
	}
	return err
}
func (u *updater) betaCommand(ctx context.Context, args []string, input io.Reader, st *betaStatus) error {
	if len(args) == 0 || len(args) != 1 && (args[0] != "install" || len(args) != 2) {
		return errors.New("Use beta status, enable, disable, stable, preview, check, automatic, install VERSION, import or rollback.")
	}
	if args[0] == "welcome" {
		// Serialize monitors and shell restarts with installation, independently
		// of the stable updater's automatic check at login.
		lock, err := betaLock(filepath.Dir(filepath.Dir(u.target)))
		if err != nil {
			return err
		}
		defer lock.Close()
	} else if args[0] != "status" {
		lock, err := updatestate.LockIdle()
		if err != nil {
			st.Busy = true
			return errors.New("Finish the current widget update before changing Desktop.")
		}
		defer lock.Close()
	}
	var state betaState
	if err := u.readState(betaFile, &state); err != nil && !os.IsNotExist(err) {
		return errors.New("Cannot read Desktop preferences.")
	}
	// 1.11.4 stored opt-in to Desktop checks but had no explicit Preview
	// choice. Never carry a cached prerelease offer onto Stable.
	if !state.Preview && strings.Contains(state.Checked.Version, "-") {
		state.Checked = betaPin{}
		state.NextCheck = 0
	}
	dest := u.target + "-gio"
	version, err := betaVersion(dest)
	if err != nil {
		return err
	}
	if state.Pending != nil {
		// Resolve interruption on either side of the atomic directory change.
		if state.Pending.Version == version {
			state.Active = state.Pending
		}
		state.Pending = nil
	}
	defer func() {
		st.Enabled = state.Enabled
		st.Preview = state.Preview
		if state.Enabled {
			st.Version = state.Checked.Version
			st.NextCheck = state.NextCheck
		}
		st.Installed = version
		st.CanRollback = state.Active != nil && version != "" && version == state.Active.Version
		// Never load a standalone installation or changed QML into the stable slot.
		st.InBar = st.CanRollback && state.Active.InBar && betaMatches(dest, version, state.Active.Tree)
		if st.InBar {
			var sent bool
			st.WelcomePending = os.IsNotExist(u.readState(welcomeFile, &sent))
		}
	}()
	switch args[0] {
	case "status":
		return nil
	case "welcome":
		if state.Active == nil || !state.Active.InBar || state.Active.Version != version || !betaMatches(dest, version, state.Active.Tree) {
			return errors.New("No verified Desktop widget in the bar.")
		}
		var sent bool
		if err := u.readState(welcomeFile, &sent); !os.IsNotExist(err) {
			return err
		}
		_, err := updateCommand(ctx, "notify-send", "--app-name=Yakker", "--icon=audio-radio", "--expire-time=15000", "--",
			"Welcome to Yakker Desktop",
			"Click Yakker in the bar, then the monitor icon to open the full app.\nTo restore the original widget, middle-click Yakker and choose Roll back Desktop.")
		if err != nil {
			return errors.New("Desktop welcome notification unavailable.")
		}
		return u.writeState(welcomeFile, true)
	case "enable", "disable":
		state.Enabled = args[0] == "enable"
		if !state.Enabled {
			state.Preview = false
			state.Checked = betaPin{}
			state.NextCheck = 0
		}
		return u.writeState(betaFile, state)
	case "stable", "preview":
		if !state.Enabled {
			return errors.New("Enable Desktop updates first.")
		}
		if preview := args[0] == "preview"; state.Preview != preview {
			state.Preview = preview
			state.Checked = betaPin{}
			state.NextCheck = 0
			state.Announced = ""
			if err := u.writeState(betaFile, state); err != nil {
				return err
			}
		}
		if state.Preview {
			st.Message = "Preview selected. Check Desktop for betas and release candidates."
		} else {
			st.Message = "Stable selected. A newer installed preview stays until Stable catches up."
		}
		return nil
	case "rollback":
		if state.Active == nil || state.Active.Version != version {
			return errors.New("No managed Desktop to roll back.")
		}
		if err := u.rollbackBeta(ctx, dest, state.Active); err != nil {
			return err
		}
		receipt := state.Active
		version = receipt.PreviousVersion
		state.Active = nil
		state.Enabled = false
		state.Preview = false
		state.Checked = betaPin{}
		state.NextCheck = 0
		st.Message = "Desktop rolled back. Your 1.x widget and both libraries are unchanged."
		if err := u.writeState(betaFile, state); err != nil {
			return err
		}
		u.retireBeta(dest, receipt)
		return nil
	}
	if args[0] == "automatic" {
		now := u.now()
		if !state.Enabled || (state.NextCheck > now.Unix() && state.NextCheck <= now.Add(24*time.Hour).Unix()) {
			return nil
		}
		// Persist a retry deadline before the request so a restart or outage
		// cannot cause a new network request on every shell timer tick.
		state.NextCheck = now.Add(time.Hour).Unix()
		if err := u.writeState(betaFile, state); err != nil {
			return err
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	if !state.Enabled {
		return errors.New("Enable Desktop updates first.")
	}
	switch args[0] {
	case "import":
		if version == "" || state.Active == nil || version != state.Active.Version {
			return errors.New("Install Desktop first.")
		}
		err := betaImport(u.root, input)
		if errors.Is(err, os.ErrExist) {
			return errors.New("Existing Desktop settings kept.")
		}
		if err != nil {
			return errors.New("Could not copy listening settings. Existing settings were kept.")
		}
		st.Message = "Listening settings copied. Use Desktop Support to review stations and library imports."
		return nil
	case "check", "automatic", "install":
		if args[0] == "install" && (len(args) != 2 || args[1] != state.Checked.Version || args[1] == "") {
			return errors.New("Check the Desktop version before installing.")
		}
		pin, err := u.source.beta(ctx, state.Preview)
		if err != nil {
			return err
		}
		if version != "" && desktopRank(version) == 0 && !strings.HasPrefix(version, "0.") {
			return errors.New("Keep the newer or unrecognized Desktop installation.")
		}
		if !state.Preview && strings.Contains(version, "-") && desktopRank(version) > desktopRank(pin.Version) && args[0] != "install" {
			state.Checked = betaPin{}
			state.NextCheck = u.now().Add(24 * time.Hour).Unix()
			st.Message = "Your preview is newer than Stable. No downgrade. Checks continue for a newer stable release."
			return u.writeState(betaFile, state)
		}
		if desktopRank(version) > desktopRank(pin.Version) || desktopRank(state.Checked.Version) > desktopRank(pin.Version) {
			return errors.New("The channel lists an older Desktop release. No changes made.")
		}
		if args[0] != "install" {
			state.Checked = pin
			state.NextCheck = u.now().Add(24 * time.Hour).Unix()
			// Manual checks already display the offer in the panel.
			notify := args[0] == "automatic" && version != pin.Version && state.Announced != pin.Version
			if !notify {
				state.Announced = pin.Version
			}
			if err := u.writeState(betaFile, state); err != nil {
				return err
			}
			if notify {
				detail := "Open Yakker → Settings → Listening → App updates to review and confirm installation."
				if state.Active != nil && state.Active.InBar && state.Active.Version == version {
					detail = "Middle-click Yakker in the bar to review and confirm the update."
				}
				if _, err := updateCommand(ctx, "notify-send", "--app-name=Yakker", "--icon=audio-radio", "--",
					"Yakker Desktop "+pin.Version+" is available", detail); err == nil {
					state.Announced = pin.Version
					if err := u.writeState(betaFile, state); err != nil {
						return err
					}
				}
			}
			if version == pin.Version {
				st.Message = "Desktop is up to date."
			} else {
				st.Message = "Desktop " + pin.Version + " is available."
			}
			return nil
		}
		if pin != state.Checked {
			return errors.New("The Desktop listing changed. Check again before installing.")
		}
		if version == pin.Version {
			return errors.New("This Desktop is already installed.")
		}
		if err := u.installBeta(ctx, dest, version, pin, &state); err != nil {
			return err
		}
		version = pin.Version
		st.Message = "Installed Desktop " + version + ". Schedule each show only once."
		return nil
	}
	return errors.New("Unknown beta action.")
}

func betaVersion(dir string) (string, error) {
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err == nil && info.IsDir() {
		data, err := readRegular(filepath.Join(dir, "manifest.json"), 16384)
		var m struct{ ID, Version string }
		if err == nil && json.Unmarshal(data, &m) == nil && m.ID == betaID && m.Version != "" && len(m.Version) < 48 {
			return m.Version, nil
		}
	}
	return "", errors.New("Cannot verify the existing Desktop plugin. No files changed.")
}
