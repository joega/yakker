package recording

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
)

const libraryFilename = "library.json"
const libraryRestoreFilename = "library-restore.json"

// The recorder index stays readable by v1.10.0. New annotations are owned
// by the same locked recorder and are combined with it in metadata backups.
type libraryIndex struct {
	Version   int                   `json:"version"`
	Clips     []Clip                `json:"clips,omitempty"`
	Bookmarks map[string][]Bookmark `json:"bookmarks,omitempty"`
}

func splitLibrary(s diskState) (diskState, libraryIndex) {
	library := libraryIndex{Version: 1, Clips: s.Clips, Bookmarks: map[string][]Bookmark{}}
	if s.Version == libraryIndexVersion {
		s.Recordings = append([]entry{}, s.Recordings...)
		for i, rec := range s.Recordings {
			if rec.Status == "recording" && len(rec.pendingMarks) > 0 {
				library.Bookmarks[rec.ID] = rec.pendingMarks
			} else if len(rec.Bookmarks) > 0 {
				library.Bookmarks[rec.ID] = rec.Bookmarks
				s.Recordings[i].Bookmarks = nil
			}
		}
	}
	s.Version, s.Clips = 1, nil
	return s, library
}

func readLibraryFile(path string, result any) error {
	raw, err := readMetadataFile(path, maxIndexBytes+4096)
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(result) != nil || d.Decode(new(any)) != io.EOF {
		return errors.New("invalid clip and bookmark index")
	}
	return nil
}

func (index libraryIndex) validate() error {
	if index.Version != 1 || len(index.Bookmarks) > maxRecordings {
		return errors.New("unsupported clip and bookmark index")
	}
	if err := validateClips(index.Clips, libraryIndexVersion); err != nil {
		return err
	}
	for id, bookmarks := range index.Bookmarks {
		if !identifier.MatchString(id) {
			return errors.New("invalid bookmark recording identifier")
		}
		if err := validateBookmarks(bookmarks, math.MaxFloat64, libraryIndexVersion); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) libraryPath(name string) string { return filepath.Join(filepath.Dir(m.path), name) }

func (m *Manager) writeLibrary(library libraryIndex) error {
	if err := library.validate(); err != nil {
		return err
	}
	raw := mustMetadataJSON(library)
	if len(raw) > maxIndexBytes {
		return errIndexFull
	}
	return replaceIndexFile(m.libraryPath(libraryFilename), raw)
}

type pendingLibraryRestore struct {
	IndexDigest string       `json:"indexDigest"`
	Library     libraryIndex `json:"library"`
}

// A restore changes both files. The pending annotations become authoritative
// only once the exact replacement recording index is present on disk.
func (m *Manager) finishLibraryRestore() error {
	path := m.libraryPath(libraryRestoreFilename)
	var pending pendingLibraryRestore
	if err := readLibraryFile(path, &pending); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	raw, err := readMetadataFile(m.path, maxIndexBytes)
	if err != nil {
		return err
	}
	if metadataDigest(raw) == pending.IndexDigest {
		if err := m.writeLibrary(pending.Library); err != nil {
			return err
		}
	}
	return os.Remove(path)
}

func (m *Manager) restoreIndex(s diskState) error {
	core, library := splitLibrary(s)
	if err := library.validate(); err != nil {
		return err
	}
	pending := mustMetadataJSON(pendingLibraryRestore{metadataDigest(mustMetadataJSON(core)), library})
	if len(pending) > maxIndexBytes {
		return errIndexFull
	}
	if err := replaceIndexFile(m.libraryPath(libraryRestoreFilename), pending); err != nil {
		return err
	}
	if err := m.persist(m.path, core); err != nil {
		return err
	}
	return m.finishLibraryRestore()
}

func (m *Manager) loadLibrary() error {
	if err := m.finishLibraryRestore(); err != nil {
		return err
	}
	if m.state.Version == libraryIndexVersion {
		// Migrate developer installs that used a combined v2 index. If
		// interrupted, that index is still authoritative on the next open.
		core, library := splitLibrary(m.state)
		if err := m.writeLibrary(library); err != nil {
			return err
		}
		return m.persist(m.path, core)
	}
	var library libraryIndex
	if err := readLibraryFile(m.libraryPath(libraryFilename), &library); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := library.validate(); err != nil {
		return err
	}
	if len(library.Clips) == 0 && len(library.Bookmarks) == 0 {
		return nil
	}
	m.state.Version, m.state.Clips = libraryIndexVersion, library.Clips
	for i := range m.state.Recordings {
		rec := &m.state.Recordings[i]
		if rec.Status == "recording" {
			rec.pendingMarks = library.Bookmarks[rec.ID]
		} else if rec.DurationSeconds > 0 {
			rec.Bookmarks = mergeBookmarks(nil, library.Bookmarks[rec.ID], rec.DurationSeconds)
		}
	}
	return nil
}

func (m *Manager) persistRecordingIndex(s diskState) error {
	core, _ := splitLibrary(s)
	return m.persist(m.path, core)
}

func (m *Manager) saveAnnotations(s diskState) error {
	if m.libraryError != "" {
		return errors.New(m.libraryError)
	}
	// Reserve metadata space for every pending mark, including other
	// simultaneous recordings. Keep them out of the visible snapshot.
	projected := s
	copied := false
	for i, r := range s.Recordings {
		if r.Status == "recording" && len(r.pendingMarks) > 0 {
			if !copied {
				copied = true
				projected.Recordings = slices.Clone(s.Recordings)
			}
			projected.Recordings[i].Bookmarks = r.pendingMarks
		}
	}
	if len(mustMetadataJSON(projected)) > maxIndexBytes {
		return errIndexFull
	}
	_, library := splitLibrary(s)
	return m.writeLibrary(library)
}

func (m *Manager) commitLibrary(s diskState) error {
	err := m.saveAnnotations(s)
	var committed committedWriteError
	if err != nil && !errors.As(err, &committed) {
		return err
	}
	// Library writes do not advance the scheduler revision. Invalidate
	// open clip editors on a rename or relink, including hidden path changes.
	if !slices.Equal(s.Clips, m.state.Clips) {
		m.clipVersion = ""
	}
	m.state = s
	m.restorePlan, m.metadata.Preview = nil, nil
	if err == nil {
		m.automaticMetadataLocked(true)
	}
	m.notify()
	return err
}
