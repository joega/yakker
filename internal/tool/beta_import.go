package tool

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/joega/yakker/internal/recording"
	"golang.org/x/sys/unix"
)

// betaImport handles the separate, explicit opt-in after installing Desktop.
// An existing entry, even a dangling symlink, is never opened or replaced.
func betaImport(root string, input io.Reader) error {
	legacy, err := recording.DataDirectory("")
	if err != nil {
		return err
	}
	dir, err := betaSettingsDir(filepath.Join(filepath.Dir(legacy), "yakker-go"))
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	const target = "desktop.json"
	var stat unix.Stat_t
	if err = unix.Fstatat(dir, target, &stat, unix.AT_SYMLINK_NOFOLLOW); err == nil {
		return os.ErrExist
	}
	if !errors.Is(err, unix.ENOENT) {
		return err
	}

	data, err := betaListeningJSON(root, input)
	if err != nil {
		return err
	}
	tmp := ".listening-" + rand.Text()
	fd, err := unix.Openat(dir, tmp, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	defer unix.Unlinkat(dir, tmp, 0)
	f := os.NewFile(uintptr(fd), tmp)
	if _, err = f.Write(append(data, '\n')); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// The desktop may have started after the check above. Publish the entire
	// file in one step, returning EEXIST if another writer got there first.
	return unix.Renameat2(dir, tmp, dir, target, unix.RENAME_NOREPLACE)
}

// Pin each directory while walking the data path. Avoid following a symlink
// into a different library, including when creating missing parent folders.
func betaSettingsDir(path string) (int, error) {
	if !filepath.IsAbs(path) {
		return -1, errors.New("expected an absolute desktop data path")
	}
	const flags = unix.O_CLOEXEC | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_RDONLY
	dir, err := unix.Open("/", flags, 0)
	if err != nil {
		return -1, err
	}
	for part := range strings.SplitSeq(strings.TrimPrefix(path, "/"), "/") {
		next, err := unix.Openat(dir, part, flags, 0)
		if errors.Is(err, unix.ENOENT) {
			if err = unix.Mkdirat(dir, part, 0700); err == nil || errors.Is(err, unix.EEXIST) {
				next, err = unix.Openat(dir, part, flags, 0)
			}
		}
		unix.Close(dir)
		if err != nil {
			return -1, err
		}
		dir = next
	}
	var info unix.Stat_t
	if err = unix.Fstat(dir, &info); err == nil && (info.Uid != uint32(os.Getuid()) || info.Mode&0022 != 0) {
		err = errors.New("unsafe desktop settings directory")
	}
	if err != nil {
		unix.Close(dir)
		return -1, err
	}
	return dir, nil
}

func betaListeningJSON(root string, input io.Reader) ([]byte, error) {
	// Quickshell leaves stdin open while it waits for this process to exit.
	// Limit the first line independently of EOF and reject ambiguous objects.
	const limit = 32768
	line, err := bufio.NewReaderSize(input, limit+1).ReadSlice('\n')
	bad := errors.New("invalid widget listening settings")
	if err != nil || len(line) > limit+1 || !utf8.Valid(line) {
		return nil, bad
	}
	d := json.NewDecoder(bytes.NewReader(line))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return nil, bad
	}
	var station string
	var volume, buffer int
	var muted, notifications, starts bool
	var favorites []any
	fields := map[string]any{
		"station": &station, "volume": &volume, "buffer": &buffer,
		"muted": &muted, "notifications": &notifications, "starts": &starts,
		"favorites": &favorites,
	}
	for d.More() {
		k, err := d.Token()
		key, ok := k.(string)
		if err != nil || !ok || fields[key] == nil {
			return nil, bad
		}
		var raw json.RawMessage
		if d.Decode(&raw) != nil || bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, fields[key]) != nil {
			return nil, bad
		}
		delete(fields, key)
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') || len(fields) != 0 || d.Decode(new(any)) != io.EOF || volume < 0 || volume > 100 {
		return nil, bad
	}
	switch buffer {
	case 0:
		buffer = -1
	case 5, 15, 30:
	default:
		return nil, bad
	}
	ids, first, err := betaStationIDs(root)
	if err != nil {
		return nil, err
	}
	if !ids[station] {
		station = first
	}
	kept := map[string]bool{}
	for _, favorite := range favorites {
		if id, ok := favorite.(string); ok && ids[id] {
			kept[id] = true
		}
	}
	return json.Marshal(map[string]any{
		"Listening": map[string]any{"Station": station, "Muted": muted, "Volume": volume},
		"Favorites": kept, "Quiet": !notifications, "AnnounceStarts": starts, "Buffer": buffer, "Minutes": 60,
	})
}

func betaStationIDs(root string) (map[string]bool, string, error) {
	path := filepath.Join(root, "stations.json")
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, "", err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	const limit = 1 << 20
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return nil, "", errors.New("unsafe station catalog")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	var stations []struct{ ID string }
	if err != nil || len(data) > limit || json.Unmarshal(data, &stations) != nil || len(stations) == 0 {
		return nil, "", errors.New("invalid station catalog")
	}
	ids := map[string]bool{}
	for _, item := range stations {
		if item.ID == "" || ids[item.ID] || len(item.ID) > 512 {
			return nil, "", errors.New("invalid station identifier")
		}
		ids[item.ID] = true
	}
	return ids, stations[0].ID, nil
}
