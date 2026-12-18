package tool

import (
	"bytes"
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
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const listeningLine = `{"station":"wzgc-fm","volume":41,"muted":true,"buffer":0,"favorites":["wbz-fm","wbz-fm","custom",null,{"evil":true}],"notifications":false,"starts":true}` + "\n"

func betaImportHome(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data with spaces"))
	return filepath.Join(os.Getenv("XDG_DATA_HOME"), "yakker-go", "desktop.json")
}

func TestBetaImportDesktop(t *testing.T) {
	path := betaImportHome(t)
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	done := make(chan error, 1)
	go func() { done <- betaImport("../..", r) }()
	go func() { io.WriteString(w, listeningLine) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("waiting for EOF from Quickshell")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"Listening":{"Station":"wzgc-fm","Volume":41,"Muted":true},"Favorites":{"wbz-fm":true},"Quiet":true,"AnnounceStarts":true,"Buffer":-1,"Minutes":60}`
	var decoded any
	if err = json.Unmarshal([]byte(want), &decoded); err != nil {
		t.Fatal(err)
	}
	expected, _ := json.Marshal(decoded)
	if !bytes.Equal(bytes.TrimSpace(raw), expected) {
		t.Fatalf("desktop.json: %s", raw)
	}
	for file, mode := range map[string]os.FileMode{path: 0600, filepath.Dir(path): 0700} {
		info, err := os.Stat(file)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("%s mode: %v %v", file, info, err)
		}
	}
	if err := betaImport("../..", strings.NewReader("")); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, raw) {
		t.Fatal("existing settings changed", err)
	}
}

func TestBetaImportBoundsAndFallback(t *testing.T) {
	path := betaImportHome(t)
	for _, input := range []string{
		"", strings.TrimSuffix(listeningLine, "\n"), strings.Repeat(" ", 32769) + listeningLine,
		strings.TrimSpace(listeningLine) + " {}\n",
		strings.Replace(listeningLine, "41", "null", 1), strings.Replace(listeningLine, "41", "101", 1),
		strings.Replace(listeningLine, "41", "-1", 1), strings.Replace(listeningLine, "41", "1.5", 1),
		strings.Replace(listeningLine, `"buffer":0`, `"buffer":1`, 1),
		strings.Replace(listeningLine, `"muted":true,`, "", 1),
		strings.Replace(listeningLine, `"muted":true`, `"muted":"false"`, 1),
		strings.Replace(listeningLine, `"starts":true`, `"starts":true,"starts":false`, 1),
		strings.Replace(listeningLine, `"starts":true`, `"starts":true,"Custom":[]`, 1),
		strings.Replace(listeningLine, "wzgc-fm", "\xff", 1),
	} {
		if err := betaImport("../..", strings.NewReader(input)); err == nil {
			t.Errorf("accepted malformed settings, length %d", len(input))
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("invalid input published", err)
		}
	}
	t.Setenv("XDG_DATA_HOME", "relative")
	input := strings.NewReplacer("wzgc-fm", "user-custom", `"buffer":0`, `"buffer":30`).Replace(listeningLine)
	if err := betaImport("../..", strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".local/share/yakker-go/desktop.json"))
	if err != nil || !bytes.Contains(raw, []byte(`"Station":"wbz-fm"`)) || !bytes.Contains(raw, []byte(`"Buffer":30`)) {
		t.Fatal(string(raw), err)
	}
}

func TestBetaImportUnsafePaths(t *testing.T) {
	for _, kind := range []string{"parent", "dir", "writable", "target", "dangling", "catalog", "fifo"} {
		t.Run(kind, func(t *testing.T) {
			path := betaImportHome(t)
			dir := filepath.Dir(path)
			other := t.TempDir()
			root := "../.."
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "parent":
				must(os.Symlink(other, filepath.Dir(dir)))
			case "dir":
				must(os.MkdirAll(filepath.Dir(dir), 0700))
				must(os.Symlink(other, dir))
			case "writable":
				must(os.MkdirAll(dir, 0700))
				must(os.Chmod(dir, 0777))
			case "target", "dangling":
				must(os.MkdirAll(dir, 0700))
				victim := filepath.Join(other, "settings")
				if kind == "target" {
					must(os.WriteFile(victim, []byte("keep"), 0600))
				}
				must(os.Symlink(victim, path))
			case "catalog", "fifo":
				root = t.TempDir()
				catalog := filepath.Join(root, "stations.json")
				if kind == "fifo" {
					must(unix.Mkfifo(catalog, 0600))
				} else {
					target, err := filepath.Abs("../../stations.json")
					must(err)
					must(os.Symlink(target, catalog))
				}
			}
			err := betaImport(root, strings.NewReader(listeningLine))
			if err == nil {
				t.Fatal("accepted unsafe path")
			}
			if kind == "target" || kind == "dangling" {
				if !errors.Is(err, os.ErrExist) {
					t.Fatal(err)
				}
				if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Fatal("symlink changed", err)
				}
			} else if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("wrote settings", err)
			}
			if kind == "target" {
				b, err := os.ReadFile(filepath.Join(other, "settings"))
				if err != nil || string(b) != "keep" {
					t.Fatal("target changed", err)
				}
			} else if entries, err := os.ReadDir(other); err != nil || len(entries) != 0 {
				t.Fatal(entries, err)
			}
		})
	}
}

func TestBetaImportConcurrentCreators(t *testing.T) {
	path := betaImportHome(t)
	done := make(chan error, 16)
	for range cap(done) {
		go func() { done <- betaImport("../..", strings.NewReader(listeningLine)) }()
	}
	successes := 0
	for range cap(done) {
		if err := <-done; err == nil {
			successes++
		} else if !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
	}
	files, err := os.ReadDir(filepath.Dir(path))
	if successes != 1 || err != nil || len(files) != 1 || files[0].Name() != "desktop.json" {
		t.Fatal(successes, files, err)
	}
}

// Optional native compatibility check using the actual pinned release. The playback
// owner is a direct child of the private session, with no desktop or audio UI.
func TestBetaImportReleasedDesktop(t *testing.T) {
	path := os.Getenv("YAKKER_TEST_BETA_APPIMAGE")
	if path == "" {
		t.Skip("set YAKKER_TEST_BETA_APPIMAGE to the released Beta 2 AppImage")
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const digest = "bfbb60d1363515becf76ff5125749330190d04bf61cbfbdf0a0acad74a46d089"
	if fmt.Sprintf("%x", sha256.Sum256(payload)) != digest {
		t.Fatal("expected released Beta 2 AppImage")
	}
	betaImportHome(t)
	if err := betaImport("../..", strings.NewReader(listeningLine)); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	if err = os.WriteFile(filepath.Join(base, "Desktop.AppImage"), payload, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "dbus-run-session", "--", "bash", "-euc", `
./Desktop.AppImage --appimage-extract >/dev/null
app=./squashfs-root/AppRun
"$app" -background -widget-owner -null >&2 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" || true' EXIT
socket="@yakker-qs-v1-$UID-$(printf '%s' "$XDG_DATA_HOME/yakker-go" | sha256sum | cut -d ' ' -f1)"
for attempt in {1..100}; do
	kill -0 "$pid"
	grep -Fq "$socket" /proc/"$pid"/net/unix && break
	sleep .05
done
grep -Fq "$socket" /proc/"$pid"/net/unix
printf '%s\n' '{"action":"status","serial":1}' | "$app" -quickshell -null
`)
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = base
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "XDG_DATA_HOME=" + os.Getenv("XDG_DATA_HOME"), "XDG_RUNTIME_DIR=" + base, "PATH=/usr/bin:/bin"}
	var logs bytes.Buffer
	cmd.Stderr = &logs
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("released desktop: %v: %s", err, logs.Bytes())
	}
	var state struct {
		Version                                                    string
		Station                                                    struct{ ID string }
		Volume, BufferMinutes                                      int
		Muted, RecordingNotifications, RecordingStartNotifications bool
		Favorites                                                  []string
	}
	if err = json.Unmarshal(out, &state); err != nil || state.Version != "2.0.0-beta.2" || state.Station.ID != "wzgc-fm" || state.Volume != 41 || !state.Muted || state.BufferMinutes != 0 || state.RecordingNotifications || !state.RecordingStartNotifications || len(state.Favorites) != 1 || state.Favorites[0] != "wbz-fm" {
		t.Fatalf("released state: %+v, %v, logs %s", state, err, logs.Bytes())
	}
}
