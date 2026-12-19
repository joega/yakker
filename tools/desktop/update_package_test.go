//go:build gio

package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPackageTargets(t *testing.T) {
	for _, tc := range []struct{ platform, arch, suffix string }{
		{"darwin", "amd64", "macos-amd64.zip"}, {"darwin", "arm64", "macos-arm64.zip"},
		{"linux", "amd64", "linux-x86_64.AppImage"}, {"windows", "amd64", "windows-x64.zip"},
	} {
		if packageName("2.1.0-beta.1", tc.platform, tc.arch) != "Yakker-2.1.0-beta.1-"+tc.suffix {
			t.Fatal(tc)
		}
	}
	if packageName("../../x", "linux", "amd64") != "" || packageName("2.1.0", "linux", "arm64") != "" {
		t.Fatal("invalid target accepted")
	}
}

func TestPackageVerification(t *testing.T) {
	const v = "9.0.0-beta.1"
	name := packageName(v, runtime.GOOS, runtime.GOARCH)
	if name == "" {
		t.Skip("no package for this target")
	}
	payload := "official package"
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))
	for _, mode := range []string{"valid", "moved", "tamper", "missing", "duplicate", "redirect", "oversize", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/desktop-preview.json":
					version := v
					if mode == "moved" {
						version = "9.0.0"
					}
					fmt.Fprintf(w, `{"schemaVersion":1,"version":%q,"linuxAMD64":{"sha256":%q,"size":%d}}`, version, digest, len(payload))
				case "/" + v + "/SHA256SUMS":
					if mode == "missing" {
						return
					}
					fmt.Fprintln(w, digest+"  "+name)
					if mode == "duplicate" {
						fmt.Fprintln(w, digest+"  "+name)
					}
				case "/" + v + "/" + name:
					switch mode {
					case "tamper":
						io.WriteString(w, strings.ToUpper(payload))
					case "redirect":
						http.Redirect(w, r, "/other", 302)
					case "oversize":
						w.Header().Set("Content-Length", fmt.Sprint(packageLimit+1))
					default:
						io.WriteString(w, payload)
					}
				default:
					t.Error(r.URL.Path)
				}
			}))
			defer srv.Close()
			root := srv.URL + "/"
			if _, err := resolvePackage(t.Context(), root, root, v, false); err == nil {
				t.Fatal("stable accepted beta")
			}
			pkg, err := resolvePackage(t.Context(), root, root, v, true)
			if mode == "moved" || mode == "missing" || mode == "duplicate" {
				if err == nil {
					t.Fatal("bad metadata accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "canceled" {
				cancel()
			}
			path, err := pkg.stage(ctx, root, dir)
			if mode == "valid" {
				b, e := os.ReadFile(path)
				if e != nil || err != nil || string(b) != payload || filepath.Base(path) != name {
					t.Fatal(path, err, e)
				}
			} else if items, e := os.ReadDir(dir); err == nil || e != nil || len(items) > 0 {
				t.Fatal("bad download retained", items, err, e)
			}
		})
	}
}

func TestAppImageBackup(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("AppImage")
	}
	dir := t.TempDir()
	old, next := filepath.Join(dir, "Yakker App.AppImage"), filepath.Join(dir, "new")
	for path, data := range map[string]string{old: "original", next: "beta"} {
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("original")))
	link := old + ".link"
	if err := os.Symlink(old, link); err != nil {
		t.Fatal(err)
	}
	if _, err := replaceImage(link, next, digest); err == nil {
		t.Fatal("symlink replaced")
	}
	if _, err := replaceImage(old, next, "wrong"); err == nil {
		t.Fatal("unrecognized image replaced")
	}
	backup, err := replaceImage(old, next, digest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := replaceImage(old, backup, fmt.Sprintf("%x", sha256.Sum256([]byte("beta")))); err == nil {
		t.Fatal("backup overwritten")
	}
	for path, data := range map[string]string{backup: "original", old: "beta"} {
		if b, e := os.ReadFile(path); e != nil || string(b) != data {
			t.Fatal(path, e)
		}
	}
	if err = os.Rename(backup, old); err != nil {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(old); e != nil || string(b) != "original" {
		t.Fatal(e)
	}
}

func TestAppImageHandoff(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("AppImage")
	}
	dir := t.TempDir()
	old := filepath.Join(dir, "Yakker.AppImage")
	if err := os.WriteFile(old, []byte("original"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, busy := range []bool{true, false} {
		tmp, err := os.MkdirTemp(dir, "download-")
		if err != nil {
			t.Fatal(err)
		}
		staged := filepath.Join(tmp, "next")
		if err = os.WriteFile(staged, []byte("new"), 0700); err != nil {
			t.Fatal(err)
		}
		backend := &captureRequests{}
		if busy {
			backend.err = errVerifyUpdate
		}
		result, e := (updateResult{path: staged, current: old, oldDigest: fmt.Sprintf("%x", sha256.Sum256([]byte("original")))}).install(backend)
		if _, err := os.Stat(tmp); !os.IsNotExist(err) {
			t.Fatal("staging directory left behind")
		}
		b, err := os.ReadFile(old)
		if err != nil {
			t.Fatal(err)
		}
		if busy {
			if e == nil || string(b) != "original" || backend.last.Action != "reserveHandoff" {
				t.Fatal("recording not protected", e)
			}
		} else if e != nil || !result.installed || string(b) != "new" || backend.last.Action != "releaseHandoff" {
			t.Fatal(e, result)
		}
	}
}
