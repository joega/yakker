//go:build gio

package main

import (
	"context"
	"crypto/sha256"
	hexutil "encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/joega/yakker/internal/recording"
)

const packageRoot = "https://github.com/joega/yakker/releases/download/v"
const packageLimit = 32 << 20

var errVerifyUpdate = errors.New("Update verification failed. Check again.")
var errFetchUpdate = errors.New("Download failed. Check your connection and retry.")

type updatePackage struct {
	version, name, digest string
	size                  int64
}
type updateResult struct {
	path, current, oldDigest string
	installed                bool
}

func packageName(version, platform, arch string) string {
	if _, ok := versionKey(version); !ok {
		return ""
	}
	suffix := map[string]string{
		"linux/amd64":   "linux-x86_64.AppImage",
		"windows/amd64": "windows-x64.zip",
		"darwin/arm64":  "macos-arm64.zip",
		"darwin/amd64":  "macos-amd64.zip",
	}[platform+"/"+arch]
	if suffix == "" {
		return ""
	}
	return "Yakker-" + version + "-" + suffix
}

func updateResponse(ctx context.Context, url string, limit int64) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, errFetchUpdate
	}
	client := http.Client{CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if len(via) > 3 || next.URL.Scheme != "https" || next.URL.Host != "release-assets.githubusercontent.com" {
			return errFetchUpdate
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return nil, errFetchUpdate
	}
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		res.Body.Close()
		return nil, errFetchUpdate
	}
	return res.Body, nil
}

func updateText(ctx context.Context, url string) ([]byte, error) {
	body, err := updateResponse(ctx, url, 4096)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, 4097))
	if err != nil || len(b) > 4096 {
		return nil, errVerifyUpdate
	}
	return b, nil
}

func publishedDigest(ctx context.Context, root, version, name string) (string, error) {
	b, err := updateText(ctx, root+version+"/SHA256SUMS")
	if err != nil {
		return "", err
	}
	var digest string
	for _, line := range strings.Split(string(b), "\n") {
		if len(line) < 66 || line[64:] != "  "+name {
			continue
		}
		if _, err = hexutil.DecodeString(line[:64]); err != nil || digest != "" {
			return "", errVerifyUpdate
		}
		digest = line[:64]
	}
	if digest == "" {
		return "", errVerifyUpdate
	}
	return digest, nil
}

// Re-read the selected channel on confirmation. A saved preference or
// notification is never sufficient authority to choose a download.
func resolvePackage(ctx context.Context, feed, root, version string, preview bool) (updatePackage, error) {
	var pkg updatePackage
	name := packageName(version, runtime.GOOS, runtime.GOARCH)
	if name == "" || !newerRelease(version, desktopVersion, preview) {
		return pkg, errVerifyUpdate
	}
	b, err := updateText(ctx, feed+releaseFeed(preview))
	if err != nil {
		return pkg, err
	}
	var pin struct {
		SchemaVersion int
		Version       string
		LinuxAMD64    struct {
			Size   int64
			SHA256 string
		}
	}
	if json.Unmarshal(b, &pin) != nil || pin.SchemaVersion != 1 || pin.Version != version {
		return pkg, errors.New("Offer changed. Check for updates again.")
	}
	digest, err := publishedDigest(ctx, root, version, name)
	if err != nil {
		return pkg, err
	}
	pkg = updatePackage{version: version, name: name, digest: digest}
	if runtime.GOOS == "linux" {
		pkg.size = pin.LinuxAMD64.Size
		if pkg.size <= 0 || pkg.size > packageLimit || digest != pin.LinuxAMD64.SHA256 {
			return updatePackage{}, errVerifyUpdate
		}
	}
	return pkg, nil
}

// Publish only a complete verified file. Never overwrite a previous download.
func (pkg updatePackage) stage(ctx context.Context, root, dir string) (string, error) {
	body, err := updateResponse(ctx, root+pkg.version+"/"+pkg.name, packageLimit)
	if err != nil {
		return "", err
	}
	defer body.Close()
	folder, err := os.MkdirTemp(dir, "Yakker-update-")
	if err != nil {
		return "", errors.New("Cannot create update folder.")
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(folder)
		}
	}()
	path := filepath.Join(folder, pkg.name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(body, packageLimit+1))
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return "", errFetchUpdate
	}
	if n == 0 || n > packageLimit || pkg.size != 0 && n != pkg.size || hexutil.EncodeToString(h.Sum(nil)) != pkg.digest {
		return "", errVerifyUpdate
	}
	if runtime.GOOS == "linux" {
		if err = os.Chmod(path, 0700); err != nil {
			return "", err
		}
	}
	if err = markDownloaded(path); err != nil {
		return "", errors.New("Cannot mark download origin. Use Releases.")
	}
	ok = true
	return path, nil
}

// A mounted AppImage keeps using its old inode until the player quits.
// Only replace a matching official image. Keep the old file beside it.
func replaceImage(current, staged, oldDigest string) (string, error) {
	info, err := os.Lstat(current)
	if err != nil || !info.Mode().IsRegular() || info.Size() > packageLimit {
		return "", errVerifyUpdate
	}
	f, err := os.Open(current)
	if err != nil {
		return "", err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return "", errVerifyUpdate
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, packageLimit+1))
	if err != nil || n != info.Size() || hexutil.EncodeToString(h.Sum(nil)) != oldDigest {
		return "", errVerifyUpdate
	}
	backup := current + "." + desktopVersion + ".previous"
	if err = os.Link(current, backup); err != nil {
		return "", err
	}
	linked, err := os.Lstat(backup)
	if err != nil || !os.SameFile(info, linked) {
		return "", errVerifyUpdate
	}
	if err = os.Rename(staged, current); err != nil {
		os.Remove(backup)
		return "", err
	}
	return backup, nil
}

func obtainUpdate(ctx context.Context, version string, preview, install bool) (updateResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	pkg, err := resolvePackage(ctx, updateRoot, packageRoot, version, preview)
	if err != nil {
		return updateResult{}, err
	}
	var dir string
	current := os.Getenv("APPIMAGE")
	if install {
		if runtime.GOOS != "linux" || !filepath.IsAbs(current) {
			return updateResult{}, errVerifyUpdate
		}
		dir = filepath.Dir(current)
	} else {
		dir, err = downloadDirectory()
		if err != nil || !filepath.IsAbs(dir) {
			return updateResult{}, errors.New("Cannot locate Downloads. Use Releases.")
		}
		if err = os.MkdirAll(dir, 0700); err != nil {
			return updateResult{}, err
		}
	}
	path, err := pkg.stage(ctx, packageRoot, dir)
	if err != nil {
		return updateResult{}, err
	}
	if !install {
		return updateResult{path: path}, nil
	}
	digest, err := publishedDigest(ctx, packageRoot, desktopVersion, packageName(desktopVersion, "linux", "amd64"))
	if err != nil || ctx.Err() != nil {
		os.Remove(path)
		os.Remove(filepath.Dir(path))
		return updateResult{}, errFetchUpdate
	}
	return updateResult{path: path, current: current, oldDigest: digest}, nil
}

// Run on the UI thread after all network work. A manual, scheduled or
// recovery recording may have started while the package was in transit.
func (r updateResult) install(backend recording.Backend) (updateResult, error) {
	defer os.Remove(filepath.Dir(r.path))
	defer os.Remove(r.path)
	if backend == nil {
		return updateResult{}, errors.New("Recorder unavailable. Try again later.")
	}
	if _, err := backend.Request(recording.Request{Action: "reserveHandoff"}); err != nil {
		return updateResult{}, err
	}
	defer backend.Request(recording.Request{Action: "releaseHandoff"})
	backup, err := replaceImage(r.current, r.path, r.oldDigest)
	if err != nil {
		return updateResult{}, errors.New("Cannot replace this AppImage. Use Download.")
	}
	return updateResult{path: backup, installed: true}, nil
}
