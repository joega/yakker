package recording

import (
	"cmp"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	libraryIndexVersion = 2
	maxClips            = 1024
	maxBookmarks        = 64
)

func validPosition(seconds float64) bool {
	return !math.IsNaN(seconds) && !math.IsInf(seconds, 0) && seconds >= 0
}

func validateBookmarks(bookmarks []Bookmark, duration float64, version int) error {
	if len(bookmarks) > maxBookmarks || (len(bookmarks) != 0 && version < libraryIndexVersion) {
		return errors.New("invalid recording bookmarks")
	}
	ids := make(map[string]bool, len(bookmarks))
	for _, mark := range bookmarks {
		if !identifier.MatchString(mark.ID) || ids[mark.ID] || !textOK(mark.Name, 256) || strings.TrimSpace(mark.Name) == "" || !validPosition(mark.Position) || mark.Position > duration {
			return errors.New("invalid recording bookmark")
		}
		ids[mark.ID] = true
	}
	return nil
}

func compareBookmarkPosition(a, b Bookmark) int { return cmp.Compare(a.Position, b.Position) }

func mergeBookmarks(restored, current []Bookmark, duration float64) []Bookmark {
	for _, mark := range current {
		if mark.Position <= duration && !slices.ContainsFunc(restored, func(b Bookmark) bool { return b.ID == mark.ID }) {
			restored = append(restored, mark)
		}
	}
	slices.SortStableFunc(restored, compareBookmarkPosition)
	return restored
}

func validClipPath(path string) bool {
	return textOK(path, 4096) && filepath.IsAbs(path) && filepath.Clean(path) == path && strings.EqualFold(filepath.Ext(path), ".opus")
}

func validateClip(clip Clip) error {
	if !identifier.MatchString(clip.ID) || !validClipPath(clip.Path) || !textOK(clip.Title, 256) || strings.TrimSpace(clip.Title) == "" || !textOK(clip.StationName, 256) || !textOK(clip.SourceTitle, 256) || parseTime(clip.CreatedAt).IsZero() || parseTime(clip.ModifiedAt).IsZero() || clip.Bytes <= 0 ||
		!validPosition(clip.DurationSeconds) || clip.DurationSeconds <= 0 || clip.DurationSeconds > 120.1 || !validPosition(clip.SourceStart) ||
		(clip.SourceRecordingID != "" && !identifier.MatchString(clip.SourceRecordingID)) {
		return errors.New("invalid clip metadata")
	}
	return nil
}

func validateClips(clips []Clip, version int) error {
	if len(clips) > maxClips || (len(clips) != 0 && version < libraryIndexVersion) {
		return errors.New("invalid clip collection")
	}
	ids, paths := make(map[string]bool, len(clips)), make(map[string]bool, len(clips))
	for _, clip := range clips {
		if validateClip(clip) != nil || ids[clip.ID] || paths[clip.Path] {
			return errors.New("invalid or duplicate clip metadata")
		}
		ids[clip.ID], paths[clip.Path] = true, true
	}
	return nil
}

// InfoMatches keeps an overwritten export from being presented as the old
// quote with its old source link. The player checks the opened file again.
func (clip Clip) InfoMatches(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Size() == clip.Bytes && info.ModTime().Equal(parseTime(clip.ModifiedAt))
}

func (clip Clip) audioAvailable() bool {
	info, err := os.Lstat(clip.Path)
	return err == nil && clip.InfoMatches(info)
}

func (m *Manager) AddClip(clip Clip) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(m.state.Revision); err != nil {
		return err
	}
	if !validClipPath(clip.Path) {
		return errors.New("Choose a local Opus file for the clip.")
	}
	info, err := os.Lstat(clip.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("The exported audio could not be found.")
	}
	clip.ID = newID()
	clip.CreatedAt = m.config.Now().UTC().Format(time.RFC3339Nano)
	clip.ModifiedAt = info.ModTime().UTC().Format(time.RFC3339Nano)
	clip.Bytes, clip.Playable = info.Size(), false
	if err := validateClip(clip); err != nil {
		return err
	}
	s := m.state.clone()
	s.Version = libraryIndexVersion
	if i := slices.IndexFunc(s.Clips, func(c Clip) bool { return c.Path == clip.Path }); i >= 0 {
		clip.ID = s.Clips[i].ID
		s.Clips[i] = clip
	} else {
		if len(s.Clips) >= maxClips {
			return errors.New("Clip Library is full. Remove an older entry and try again.")
		}
		s.Clips = append(s.Clips, clip)
	}
	return m.commitLibrary(s)
}

func (m *Manager) ClipPath(id string) (Clip, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, clip := range m.state.Clips {
		if clip.ID == id {
			if !clip.audioAvailable() {
				return Clip{}, errors.New("The clip file is missing or has changed.")
			}
			return clip, nil
		}
	}
	return Clip{}, errors.New("Clip not found.")
}

func (m *Manager) RemoveClip(revision int64, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(revision); err != nil {
		return err
	}
	s := m.state.clone()
	i := slices.IndexFunc(s.Clips, func(c Clip) bool { return c.ID == id })
	if i < 0 {
		return errors.New("Clip not found.")
	}
	s.Clips = slices.Delete(s.Clips, i, i+1)
	return m.commitLibrary(s)
}

func (m *Manager) AddBookmark(recordingID string, mark Bookmark) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(m.state.Revision); err != nil {
		return err
	}
	mark.Name = strings.TrimSpace(mark.Name)
	if mark.Name == "" || !textOK(mark.Name, 256) || !validPosition(mark.Position) {
		return errors.New("Enter a bookmark name and choose a position in the recording.")
	}
	s := m.state.clone()
	for i := range s.Recordings {
		rec := &s.Recordings[i]
		if rec.ID != recordingID {
			continue
		}
		if rec.Deleting || rec.Status == "recording" || rec.DurationSeconds <= 0 || mark.Position > rec.DurationSeconds+.25 {
			return errors.New("This bookmark is outside the saved recording.")
		}
		if len(rec.Bookmarks) >= maxBookmarks {
			return errors.New("This recording has reached its bookmark limit.")
		}
		mark.ID, mark.Position = newID(), min(mark.Position, rec.DurationSeconds)
		rec.Bookmarks = append(rec.Bookmarks, mark)
		slices.SortStableFunc(rec.Bookmarks, compareBookmarkPosition)
		s.Version = libraryIndexVersion
		return m.commitLibrary(s)
	}
	return errors.New("Original recording not found.")
}

func (m *Manager) RemoveBookmark(revision int64, recordingID, bookmarkID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writable(revision); err != nil {
		return err
	}
	s := m.state.clone()
	for i := range s.Recordings {
		rec := &s.Recordings[i]
		if rec.ID == recordingID {
			j := slices.IndexFunc(rec.Bookmarks, func(b Bookmark) bool { return b.ID == bookmarkID })
			if j < 0 {
				break
			}
			rec.Bookmarks = slices.Delete(rec.Bookmarks, j, j+1)
			return m.commitLibrary(s)
		}
	}
	return errors.New("Bookmark not found.")
}
