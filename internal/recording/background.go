package recording

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var ErrRefreshDeferred = errors.New("background recorder refresh is waiting for an idle window")

type Background struct {
	DataDir, RuntimeBase string
	standalone           bool
}

// StandaloneBackground gives each standalone library its own login unit.
// The Omarchy widget continues to own yakker-recording.service.
func StandaloneBackground(dir string) Background {
	return Background{DataDir: filepath.Clean(dir), standalone: true}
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
	if !BackgroundSupported() {
		return ErrServiceUnsupported
	}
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

// LocalBackend shares the standalone login recorder's preference across
// handoffs. It must only be used while m owns the local recording index.
func (b Background) LocalBackend(m *Manager) (Backend, error) {
	prefs, err := b.preferences()
	if err != nil {
		return nil, err
	}
	if prefs.Enabled {
		return nil, ErrRecorderOwned
	}
	m.SetSleepProtection(prefs.SleepProtection)
	return localBackend{m, b}, nil
}

type localBackend struct {
	*Manager
	background Background
}

func (l localBackend) Request(q Request) (Reply, error) {
	if q.Action != "recordingSleepProtection" {
		return l.Manager.Request(q)
	}
	b := l.background
	lock, err := b.LockConfiguration()
	if err != nil {
		return Reply{}, err
	}
	defer lock.Close()
	prefs, err := b.preferences()
	if err != nil {
		return Reply{}, err
	}
	if prefs.Enabled {
		return Reply{}, ErrRecorderOwned
	}
	if prefs.SleepProtection != q.Enabled {
		// lockFile also creates a private directory with the correct Windows ACL.
		private, err := lockFile(b.dir(), "local.lock")
		if err != nil {
			return Reply{}, err
		}
		defer private.Close()
		prefs.SleepProtection = q.Enabled
		raw, err := json.Marshal(prefs)
		if err != nil {
			return Reply{}, err
		}
		if err = ReplacePrivateFile(filepath.Join(b.dir(), "preferences.json"), append(raw, '\n')); err != nil {
			return Reply{}, err
		}
	}
	return l.Manager.Request(q)
}
