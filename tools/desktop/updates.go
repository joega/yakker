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

func fetchRelease(ctx context.Context, root string, preview bool) (string, error) {
	name := "desktop-stable.json"
	if preview {
		name = "desktop-lock.json"
	}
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
	return r.Daily && !r.busy && r.path != "" && (r.Attempt.IsZero() || now.Sub(r.Attempt) >= 24*time.Hour || r.Attempt.After(now.Add(time.Hour)))
}
func (r *releaseChecks) alert() bool {
	return r.path != "" && !r.managed && r.Available != r.Dismissed && newerRelease(r.Available, desktopVersion, r.Preview)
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
	if r.busy || r.path == "" {
		return
	}
	next := r.updatePrefs
	next.Attempt = now.UTC()
	if !r.save(next) {
		return
	}
	r.busy = true
	r.message = "Checking GitHub…"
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
			next.Available = v
			r.message = "You’re up to date on this channel."
			if newerRelease(v, desktopVersion, r.Preview) {
				r.message = "Open Releases to download the update."
			}
			if v == "" {
				r.message = "No stable desktop release yet."
			}
			r.save(next)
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

func (p *panel) updateView(g C) {
	r := &p.releases
	line := func(y int, s string) { p.label(g, 24, y, width(g)-48, 28, 14, p.sub, false, s) }
	p.label(g, 24, 122, width(g)-48, 32, 17, p.fg, true, "Desktop updates")
	p.chip(g, "releaseList", "Releases ↗", width(g)-160, 120, 136, false, func() { p.check(openReleases()) })
	if r.managed {
		line(178, "Use the Omarchy widget for managed updates and rollback.")
		line(213, "For a manual installation, download the AppImage from Releases.")
		return
	}
	if r.path == "" {
		line(178, r.message)
		return
	}
	line(170, "Preview includes betas, release candidates and stable versions.")
	for i, label := range []string{"Stable", "Preview"} {
		preview := i == 1
		p.chip(g, "channel"+label, label, 24+144*i, 204, 136, r.Preview == preview, func() {
			if !r.busy && preview != r.Preview && r.save(updatePrefs{Daily: r.Daily, Preview: preview}) {
				r.message = ""
			}
		})
	}
	line(258, "Daily checks contact GitHub while the player window is open.")
	for i, label := range []string{"Manual", "Daily"} {
		daily := i == 1
		p.chip(g, "frequency"+label, label, 24+144*i, 292, 136, r.Daily == daily, func() {
			if !r.busy {
				next := r.updatePrefs
				next.Daily = daily
				r.save(next)
			}
		})
	}
	line(343, "Downloads and installation always require your action.")
	if !r.busy {
		p.chip(g, "updateNow", "Check now", 24, 390, 136, true, func() { p.checkRelease(time.Now()) })
	}
	if !r.Attempt.IsZero() {
		p.label(g, 176, 390, width(g)-200, 34, 13, p.sub, false, "Last attempt · "+r.Attempt.Local().Format("Jan 2, 2006 15:04"))
	}
	line(438, r.message)
	if newerRelease(r.Available, desktopVersion, r.Preview) {
		p.label(g, 24, 477, width(g)-190, 34, 15, p.accent, true, "Available · Yakker "+r.Available)
		if r.alert() && !r.busy {
			p.chip(g, "dismissUpdate", "Dismiss", width(g)-160, 477, 136, false, func() {
				next := r.updatePrefs
				next.Dismissed = next.Available
				r.save(next)
			})
		}
	}
}
