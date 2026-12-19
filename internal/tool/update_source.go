package tool

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const updateRepository = "https://github.com/joega/yakker"
const updatePinURL = "https://raw.githubusercontent.com/joega/yakker/main/packaging/release-lock.json"
const updateReleaseURL = "https://api.github.com/repos/joega/yakker/releases/latest"
const maxUpdateArchive = 64 << 20

var stableVersion = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var commitPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type UpdateArchive struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}
type ReleasePin struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Tag           string                   `json:"tag"`
	SourceCommit  string                   `json:"sourceCommit"`
	Archives      map[string]UpdateArchive `json:"archives"`
}

func compareVersions(a, b string) (int, error) {
	x, y := stableVersion.FindStringSubmatch(a), stableVersion.FindStringSubmatch(b)
	if x == nil || y == nil {
		return 0, errors.New("invalid stable version")
	}
	for i := 1; i <= 3; i++ {
		n, e := strconv.ParseUint(x[i], 10, 32)
		m, f := strconv.ParseUint(y[i], 10, 32)
		if e != nil || f != nil {
			return 0, errors.New("version exceeds bound")
		}
		if n < m {
			return -1, nil
		}
		if n > m {
			return 1, nil
		}
	}
	return 0, nil
}
func (p ReleasePin) validate() error {
	if p.SchemaVersion != 1 || !strings.HasPrefix(p.Tag, "v1.") || !commitPattern.MatchString(p.SourceCommit) {
		return errors.New("invalid release pin")
	}
	if _, err := compareVersions(p.Tag, p.Tag); err != nil {
		return err
	}
	if len(p.Archives) != 2 {
		return errors.New("release pin requires amd64 and arm64 archives")
	}
	for _, arch := range []string{"amd64", "arm64"} {
		a := p.Archives[arch]
		if !digestPattern.MatchString(a.SHA256) || a.Size <= 0 || a.Size > maxUpdateArchive {
			return errors.New("invalid archive pin")
		}
	}
	return nil
}
func archiveName(tag, arch string) string {
	return "yakker-" + strings.TrimPrefix(tag, "v") + "-linux-" + arch + ".tar.gz"
}

type updateSource struct{ client *http.Client }

func (s updateSource) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	client := s.client
	if client == nil {
		client = &http.Client{Timeout: 180 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			host := r.URL.Hostname()
			if r.URL.Scheme != "https" || r.URL.User != nil || len(via) > 4 || !(host == "github.com" || host == "api.github.com" || host == "raw.githubusercontent.com" || host == "release-assets.githubusercontent.com") {
				return errors.New("unsafe update redirect")
			}
			return nil
		}}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "yakker-updater")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("release request: HTTP %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		return nil, errors.New("update response exceeds bound")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(raw)) > limit {
		return nil, errors.New("update response exceeds bound")
	}
	return raw, err
}
func (s updateSource) published(ctx context.Context, installed string) (ReleasePin, string, error) {
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	raw, err := s.get(ctx, updateReleaseURL, 1<<20)
	if err != nil {
		return ReleasePin{}, "", err
	}
	if err = json.Unmarshal(raw, &release); err != nil {
		return ReleasePin{}, "", err
	}
	if _, err = compareVersions(release.Tag, release.Tag); err != nil || !strings.HasPrefix(release.Tag, "v") || release.Draft || release.Prerelease {
		return ReleasePin{}, "", errors.New("not a stable release")
	}
	// A current installation needs no executable selection. Keep version
	// checks useful before the first updater pin is published.
	if installed != "" {
		if n, err := compareVersions(release.Tag, installed); err == nil && n <= 0 {
			return ReleasePin{}, release.Tag, nil
		}
	}
	raw, err = s.get(ctx, updatePinURL, 8192)
	if err != nil {
		return ReleasePin{}, "", err
	}
	var pin ReleasePin
	if err = json.Unmarshal(raw, &pin); err != nil {
		return pin, "", err
	}
	if err = pin.validate(); err != nil {
		return pin, "", err
	}
	cmp, err := compareVersions(pin.Tag, release.Tag)
	if err != nil || cmp > 0 {
		return pin, "", errors.New("release publication is not consistent yet")
	}
	// A Desktop release can become GitHub Latest. Only a later 1.x tag
	// should put the widget into the waiting-for-publication state.
	if !strings.HasPrefix(release.Tag, "v1.") {
		return pin, pin.Tag, nil
	}
	return pin, release.Tag, nil
}

// Inventory covers every regular file in the runtime except the inventory itself.
// The archive digest comes from the repository pin, independently of the assets.
type UpdateInventory struct {
	SchemaVersion int               `json:"schemaVersion"`
	Files         map[string]string `json:"files"`
}

func prepareUpdate(ctx context.Context, source updateSource, pin ReleasePin, parent, arch string, progress func(string)) (string, error) {
	if err := pin.validate(); err != nil {
		return "", err
	}
	a, ok := pin.Archives[arch]
	if !ok {
		return "", errors.New("updates support Linux amd64 and arm64")
	}
	name := archiveName(pin.Tag, arch)
	base := updateRepository + "/releases/download/" + pin.Tag + "/"
	progress("downloading")
	checks, err := source.get(ctx, base+name+".sha256", 1024)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(checks))
	if len(fields) != 2 || fields[0] != a.SHA256 || fields[1] != name {
		return "", errors.New("release checksum differs from the repository pin")
	}
	raw, err := source.get(ctx, base+name, a.Size)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(raw)
	if int64(len(raw)) != a.Size || hex.EncodeToString(hash[:]) != a.SHA256 {
		return "", errors.New("download differs from the repository pin")
	}
	progress("verifying")
	stage, err := os.MkdirTemp(parent, ".download-")
	if err != nil {
		return "", err
	}
	ok = false
	defer func() {
		if !ok {
			_ = os.RemoveAll(stage)
		}
	}()
	if err = extractUpdate(raw, stage); err != nil {
		return "", err
	}
	bundle := filepath.Join(stage, "yakker")
	if err = verifyUpdateBundle(bundle, pin, arch); err != nil {
		return "", err
	}
	ok = true
	return bundle, nil
}
func extractUpdate(raw []byte, destination string) error {
	zipped, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer zipped.Close()
	reader := tar.NewReader(zipped)
	seen := map[string]bool{}
	var total int64
	for count := 0; ; count++ {
		h, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if count >= 256 {
			return errors.New("archive contains too many files")
		}
		name := h.Name
		if name == "yakker/.local-source.json" || !strings.HasPrefix(name, "yakker/") || path.Clean(name) != name || strings.ContainsAny(name, "\\\x00") || !filepath.IsLocal(name) || seen[name] || h.Typeflag != tar.TypeReg {
			return errors.New("unsafe archive entry")
		}
		if h.Size < 0 || h.Size > 32<<20 {
			return errors.New("archive file exceeds bound")
		}
		total += h.Size
		if total > 128<<20 {
			return errors.New("expanded archive exceeds bound")
		}
		seen[name] = true
		target := filepath.Join(destination, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		mode := os.FileMode(0600)
		if name == "yakker/yakker" || name == "yakker/yakker-controller" {
			mode = 0700
		}
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		_, copyErr := io.CopyN(f, reader, h.Size)
		err = errors.Join(copyErr, f.Sync(), f.Close())
		if err != nil {
			return err
		}
	}
	// Consume gzip's trailer too: tar EOF alone does not verify its checksum.
	n, err := io.Copy(io.Discard, io.LimitReader(zipped, 1025))
	if n > 1024 {
		return errors.New("unexpected archive trailer")
	}
	return err
}
func verifyUpdateBundle(root string, pin ReleasePin, arch string) error {
	var manifest struct{ ID, Version string }
	raw, err := readRegular(filepath.Join(root, "manifest.json"), 16384)
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, &manifest) != nil || manifest.ID != "io.github.joega.yakker" || manifest.Version != strings.TrimPrefix(pin.Tag, "v") {
		return errors.New("archive manifest differs from selected release")
	}
	var build struct {
		Version, Platform, SourceCommit string
		SourceDirty                     bool
	}
	raw, err = readRegular(filepath.Join(root, "BUILDINFO.json"), 16384)
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, &build) != nil || build.Version != manifest.Version || build.Platform != "linux/"+arch || build.SourceCommit != pin.SourceCommit || build.SourceDirty {
		return errors.New("archive build information differs from selected release")
	}
	var inventory UpdateInventory
	raw, err = readRegular(filepath.Join(root, "INVENTORY.json"), 64<<10)
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, &inventory) != nil || inventory.SchemaVersion != 1 || len(inventory.Files) < 4 || len(inventory.Files) > 255 {
		return errors.New("invalid runtime inventory")
	}
	found := 0
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return errors.New("runtime contains a nonregular file")
		}
		name, e := filepath.Rel(root, p)
		if e != nil {
			return e
		}
		name = filepath.ToSlash(name)
		if name == "INVENTORY.json" || name == ".local-source.json" {
			return nil
		}
		want, ok := inventory.Files[name]
		if !ok || !digestPattern.MatchString(want) {
			return errors.New("runtime inventory is incomplete")
		}
		got, e := digest(p)
		if e != nil || got != want {
			return errors.New("runtime inventory checksum mismatch")
		}
		found++
		return nil
	})
	if err != nil {
		return err
	}
	if found != len(inventory.Files) {
		return errors.New("runtime inventory file is missing")
	}
	for _, name := range []string{"yakker", "yakker-controller"} {
		f, err := os.Open(filepath.Join(root, name))
		if err != nil {
			return err
		}
		header := make([]byte, 20)
		_, err = io.ReadFull(f, header)
		f.Close()
		machine := byte(62)
		if arch == "arm64" {
			machine = 183
		}
		if err != nil || string(header[:4]) != "\x7fELF" || header[4] != 2 || header[5] != 1 || header[18] != machine || header[19] != 0 {
			return errors.New("runtime binary architecture mismatch")
		}
	}
	return nil
}
func updateArchitecture() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	return runtime.GOARCH
}
