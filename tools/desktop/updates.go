//go:build gio

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/joega/yakker/internal/recording"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type updatePrefs struct {
	Daily     bool
	Preview   bool
	Attempt   time.Time
	Available string
	Dismissed string
}
type releaseChecks struct {
	updatePrefs
	path, message         string
	loaded, managed, busy bool
	downloading           bool
	result                updateResult
}

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})(?:-(beta|rc)\.([1-9][0-9]{0,8}))?$`)

func versionKey(s string) (key [5]int, valid bool) {
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return key, false
	}
	for _, i := range []int{0, 1, 2, 4} {
		key[i], _ = strconv.Atoi(m[i+1])
	}
	key[3] = map[string]int{"beta": 0, "rc": 1, "": 2}[m[4]]
	return key, true
}
func newerRelease(candidate, current string, preview bool) bool {
	a, ok := versionKey(candidate)
	b, valid := versionKey(current)
	if !ok || !valid || (!preview && a[3] != 2) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

const updateRoot = "https://raw.githubusercontent.com/joega/yakker/main/packaging/"

var invalidRelease = errors.New("invalid release metadata")

func releaseFeed(preview bool) string {
	name := "desktop-stable.json"
	if preview {
		// The original feed stays on 2.0.x for managed 1.11.4 installs.
		name = "desktop-preview.json"
	}
	return name
}

func fetchRelease(ctx context.Context, root string, preview bool) (string, error) {
	name := releaseFeed(preview)
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", root+name, nil)
	if err != nil {
		return "", err
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", invalidRelease
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 4097))
	var pin struct {
		SchemaVersion int
		Version       *string
	}
	if err != nil || len(data) > 4096 || json.Unmarshal(data, &pin) != nil || pin.SchemaVersion != 1 || pin.Version == nil {
		return "", invalidRelease
	}
	v := *pin.Version
	if v == "" && !preview {
		return "", nil
	}
	k, ok := versionKey(v)
	if !ok || k[0] < 2 || (!preview && k[3] != 2) {
		return "", invalidRelease
	}
	return v, nil
}

func (r *releaseChecks) load(dir, exe string) {
	r.loaded = true
	r.Preview = strings.Contains(desktopVersion, "-")
	if runtime.GOOS == "linux" && filepath.Base(exe) == "yakker-controller" {
		r.managed = true
		return
	}
	if dir == "" {
		return
	}
	path := filepath.Join(dir, "desktop-updates.json")
	b, err := recording.ReadPrivateFile(path, 4096)
	if !errors.Is(err, os.ErrNotExist) {
		var prefs *updatePrefs
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err != nil || dec.Decode(&prefs) != nil || prefs == nil || dec.Decode(new(any)) != io.EOF {
			r.message = "Cannot read desktop-updates.json. Checks are disabled."
			return
		}
		r.updatePrefs = *prefs
	}
	r.path = path
}

func (r *releaseChecks) save(next updatePrefs) bool {
	b, err := json.Marshal(next)
	if r.path == "" || err != nil || recording.ReplacePrivateFile(r.path, b) != nil {
		r.message = "Could not save update settings. Checks are disabled."
		r.path = ""
		return false
	}
	r.updatePrefs = next
	return true
}

func (r *releaseChecks) due(now time.Time) bool {
	return !r.result.installed && r.Daily && !r.busy && r.path != "" && (r.Attempt.IsZero() || now.Sub(r.Attempt) >= 24*time.Hour || r.Attempt.After(now.Add(time.Hour)))
}
func (r *releaseChecks) alert() bool {
	return r.result.path == "" && r.path != "" && !r.managed && r.Available != r.Dismissed && newerRelease(r.Available, desktopVersion, r.Preview)
}
func (p *panel) updateTick(now time.Time) {
	r := &p.releases
	if !r.loaded {
		if *bench || p.session == nil {
			return
		}
		exe, _ := os.Executable()
		r.load(p.dataDir, exe)
	}
	if r.due(now) {
		p.checkRelease(now)
	}
}
func (p *panel) checkRelease(now time.Time) {
	p.requestRelease(now, updateRoot)
}

func (p *panel) requestRelease(now time.Time, root string) {
	r := &p.releases
	if r.busy || r.result.installed || r.path == "" {
		return
	}
	next := r.updatePrefs
	next.Attempt = now.UTC()
	if !r.save(next) {
		return
	}
	r.busy = true
	r.message = ""
	ctx := p.ctx
	go func() {
		v, err := fetchRelease(ctx, root, next.Preview)
		p.post(func() {
			r.busy = false
			if err != nil {
				r.message = "Could not check GitHub. Try again later."
				return
			}
			next := r.updatePrefs
			if v != next.Available {
				r.result = updateResult{}
				if p.confirm == "installRelease" {
					p.confirm = ""
				}
			}
			next.Available = v
			if v == "" {
				r.message = "No stable desktop release yet."
			}
			r.save(next)
		})
	}()
}

func (p *panel) downloadRelease(install bool) {
	r := &p.releases
	if r.busy || r.managed || r.path == "" || r.result.path != "" || !newerRelease(r.Available, desktopVersion, r.Preview) {
		return
	}
	if install && (p.snapshot == nil || p.snapshot.ActiveCount != 0 || p.serviceDown) {
		r.message = "Check the recorder and finish recording first."
		return
	}
	version, preview, ctx := r.Available, r.Preview, p.ctx
	r.busy, r.downloading, r.message = true, true, ""
	go func() {
		result, err := obtainUpdate(ctx, version, preview, install)
		p.post(func() {
			r.busy, r.downloading = false, false
			if err == nil && install {
				var backend recording.Backend
				if p.r != nil && !p.changing && !p.serviceDown {
					backend = p.r.backend
				}
				result, err = result.install(backend)
			}
			if err != nil {
				r.message = "Could not save the update. Use Releases."
				if len(err.Error()) < 58 {
					r.message = err.Error()
				}
				return
			}
			r.result = result
			if !result.installed {
				p.reveal(result.path)
			}
		})
	}()
}

func (p *panel) showUpdates() {
	if p.settings == nil {
		p.openSettings()
	}
	p.settings.support = supportForm{}
	p.settings.preview = nil
	p.settings.page = "Updates"
	p.confirm = ""
	p.status = ""
}

func (p *panel) updateView(g C, section func(int, []byte, string, string)) {
	r, w := &p.releases, width(g)
	p.label(g, 24, 120, w-196, 34, 17, p.fg, true, "Yakker "+desktopVersion)
	open := func() { p.check(openReleases()) }
	if r.alert() {
		p.captureAction(g, "releaseList", "Releases", w-160, 118, 136, icons.ActionOpenInNew, open)
	} else {
		p.chip(g, "releaseList", "Releases ↗", w-160, 120, 136, false, open)
	}
	if r.managed {
		section(173, icons.ActionInfo, "Omarchy widget", "Managed updates and rollback")
		p.label(g, 24, 206, w-48, 26, 14, p.sub, false, "Middle-click the managed bar icon and open App updates.")
		p.label(g, 24, 232, w-48, 26, 14, p.sub, false, "For a manual install, get the AppImage from Releases.")
		return
	}
	if r.path == "" {
		p.icon(g, 24, 181, 20, p.red, icons.AlertErrorOutline)
		p.label(g, 52, 177, w-76, 28, 14, p.fg, false, r.message)
		return
	}
	span := (w - 56) / 2
	section(170, icons.ActionSystemUpdateAlt, "Channel", "Preview includes betas, release candidates and stable builds.")
	for i, label := range []string{"Stable", "Preview"} {
		preview := i == 1
		p.chip(g, "channel"+label, label, 24+(span+8)*i, 204, span, r.Preview == preview, func() {
			if !r.busy && !r.result.installed && preview != r.Preview && r.save(updatePrefs{Daily: r.Daily, Preview: preview}) {
				r.message = ""
				r.result = updateResult{}
				if p.confirm == "installRelease" {
					p.confirm = ""
				}
			}
		})
	}
	section(258, icons.ActionSchedule, "Check frequency", "Daily checks run while the player window is open.")
	for i, label := range []string{"Manual", "Daily"} {
		daily := i == 1
		p.chip(g, "frequency"+label, label, 24+(span+8)*i, 292, span, r.Daily == daily, func() {
			if !r.busy {
				next := r.updatePrefs
				next.Daily = daily
				r.save(next)
			}
		})
	}
	// Keep the result and the action in place across checks, errors and restarts.
	title, icon, tint := "Check GitHub for updates", icons.ActionUpdate, p.sub
	detail := "You choose when to download an update."
	canInstall := runtime.GOOS == "linux" && filepath.IsAbs(os.Getenv("APPIMAGE"))
	offer := newerRelease(r.Available, desktopVersion, r.Preview)
	confirming := p.confirm == "installRelease"
	if !r.Attempt.IsZero() {
		detail = "Last attempt · " + r.Attempt.Local().Format("Jan 2, 2006 15:04")
	}
	switch {
	case r.downloading:
		title, detail, icon, tint = "Verifying Yakker "+r.Available+"…", "Keep the player open until verification finishes.", icons.NotificationSync, p.accent
	case r.result.installed:
		title, detail, tint = "Yakker "+r.Available+" installed", "Quit the player completely and reopen your AppImage.", p.accent
	case r.result.path != "":
		title, detail, tint = "Yakker "+r.Available+" verified", "Quit Yakker and extract the ZIP to replace your copy.", p.accent
		if runtime.GOOS == "linux" {
			detail = "Quit Yakker and run the downloaded AppImage."
		}
	case confirming && offer:
		title, detail = "Replace this AppImage with "+r.Available+"?", "Your previous version stays beside it as a backup."
	case r.busy:
		title, icon, tint = "Checking GitHub…", icons.NotificationSync, p.accent
	case r.message != "":
		title = r.message
	case offer:
		title, icon, tint = "Yakker "+r.Available+" available", icons.ActionGetApp, p.accent
		if r.alert() {
			detail = "Download and verify this release for your computer."
		} else {
			detail = "Alert dismissed. New versions will still be shown."
		}
	case !r.Preview && newerRelease(desktopVersion, r.Available, true):
		title, detail = "You’re ahead of Stable", "Changing channels won’t downgrade your installation."
	case r.Available != "":
		title, icon, tint = "You’re up to date", icons.ActionCheckCircle, p.accent
	}
	box(g, 24, 352, w-48, 100, 12, blend(p.bg, tint, 8))
	p.icon(g, 40, 371, 22, tint, icon)
	p.label(g, 72, 367, w-112, 30, 16, p.fg, true, title)
	p.label(g, 72, 399, w-112, 28, 13, p.sub, false, detail)
	check := func() { p.confirm = ""; p.checkRelease(time.Now()) }
	switch {
	case r.busy:
		label := "Checking…"
		if r.downloading {
			label = "Downloading…"
		}
		p.chip(g.Disabled(), "updateNow", label, 24, 477, 146, false, check)
	case r.result.path != "":
		label := "Show download"
		if r.result.installed {
			label = "Show backup"
		}
		p.chip(g, "showUpdate", label, 24, 477, 160, true, func() { p.reveal(r.result.path) })
		if !r.result.installed {
			p.chip(g, "updateNow", "Check again", 194, 477, 132, false, func() { r.result = updateResult{}; check() })
		}
	case offer && confirming:
		p.chip(g, "confirmRelease", "Confirm install", 24, 477, 160, true, func() { p.confirm = ""; p.downloadRelease(true) })
		p.chip(g, "cancelRelease", "Cancel", 194, 477, 108, false, func() { p.confirm = "" })
	case offer:
		x := 24
		if canInstall {
			p.chip(g, "installRelease", "Install", x, 477, 96, true, func() { p.confirm = "installRelease" })
			x += 104
		}
		p.chip(g, "downloadRelease", "Download", x, 477, 116, !canInstall, func() { p.downloadRelease(false) })
		p.chip(g, "updateNow", "Check now", x+124, 477, 116, false, check)
		if r.alert() {
			p.chip(g, "dismissUpdate", "Dismiss", w-132, 477, 108, false, func() {
				next := r.updatePrefs
				next.Dismissed = r.Available
				r.save(next)
			})
		}
	default:
		p.captureAction(g, "updateNow", "Check now", 24, 475, 146, icons.ActionUpdate, check)
	}
}
