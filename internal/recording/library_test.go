package recording

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocateClipVerifiesAudioAndPreservesSource(t *testing.T) {
	m, now, _ := metadataFixture(t)
	dir := t.TempDir()
	original := filepath.Join(dir, "quote.opus")
	if err := os.WriteFile(original, []byte("clip audio"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.AddClip(Clip{Title: "Quote", Path: original, DurationSeconds: 4, StationName: "Station",
		SourceRecordingID: "saved", SourceTitle: "Show", SourceStart: 16}); err != nil {
		t.Fatal(err)
	}
	snapshot := m.Snapshot()
	id := snapshot.Clips[0].ID
	before, err := m.ClipPath(id)
	if err != nil || before.AudioSHA256 == "" {
		t.Fatalf("new clip has no audio fingerprint: %v", err)
	}
	backup := filepath.Join(dir, "before-move.json")
	if err := m.MetadataExport(backup); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(dir, "moved quote.opus")
	if err := os.Rename(original, moved); err != nil {
		t.Fatal(err)
	}
	newMtime := now.Add(-time.Hour)
	if err := os.Chtimes(moved, newMtime, newMtime); err != nil {
		t.Fatal(err)
	}
	missing := m.Snapshot().Clips[0]
	if missing.Playable || !missing.CanLocate || missing.AudioSHA256 != "" || missing.Path != "" {
		t.Fatalf("wrong Library actions or private metadata for a moved clip: %+v", missing)
	}
	wrong := filepath.Join(dir, "wrong.opus")
	if err := os.WriteFile(wrong, []byte("fake audio"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.LocateClip(snapshot.Revision, id, wrong); !errors.Is(err, errClipMismatch) {
		t.Fatalf("same-size file returned %v instead of an audio mismatch", err)
	}
	link := filepath.Join(dir, "link.opus")
	if err := os.Symlink(moved, link); err != nil {
		t.Fatal(err)
	}
	if err := m.LocateClip(snapshot.Revision, id, link); err == nil || m.Snapshot().Clips[0].Playable {
		t.Fatal("an invalid replacement changed the saved clip")
	}
	if err := m.LocateClip(snapshot.Revision, id, moved); err != nil {
		t.Fatal(err)
	}
	before.Path, before.ModifiedAt = moved, newMtime.Format(time.RFC3339Nano)
	if err := m.MetadataPreview(backup, ""); err != nil {
		t.Fatal(err)
	}
	if err := m.MetadataRestore(m.Snapshot().Metadata.Preview.Token); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(m.config)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.ClipPath(id)
	if err != nil || got != before || !reopened.Snapshot().Clips[0].Playable {
		t.Fatalf("relink or source changed after restoring an older backup and restarting: %+v %v", got, err)
	}
}

func TestLegacyClipFingerprintRequiresOriginalFile(t *testing.T) {
	m, now, _ := metadataFixture(t)
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "available.opus")
	if err := os.WriteFile(path, []byte("clip audio"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	present := Clip{ID: "present", Title: "Quote", Path: path, DurationSeconds: 4, Bytes: info.Size(),
		CreatedAt: timestamp(*now), ModifiedAt: info.ModTime().UTC().Format(time.RFC3339Nano)}
	missing := present
	missing.ID, missing.Path = "missing", filepath.Join(dir, "missing.opus")
	if err := m.writeLibrary(libraryIndex{Version: 1, Clips: []Clip{present, missing}}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(m.config)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	moved := filepath.Join(dir, "moved.opus")
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	revision := reopened.Snapshot().Revision
	if err := reopened.LocateClip(revision, missing.ID, moved); err == nil {
		t.Fatal("a legacy clip without its original file accepted an unverified replacement")
	}
	if err := reopened.LocateClip(revision, present.ID, moved); err != nil {
		t.Fatalf("a legacy clip with its original file was not fingerprinted: %v", err)
	}
}

func TestClipAndBookmarkMetadataSurviveRestoreAndMissingSource(t *testing.T) {
	m, _, legacy := metadataFixture(t)
	path := filepath.Join(t.TempDir(), "quote.opus")
	if err := os.WriteFile(path, []byte("clip audio"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.AddClip(Clip{Title: "Quote", Path: path, DurationSeconds: 4, SourceRecordingID: "saved", SourceStart: 16}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddBookmark("saved", Bookmark{Name: "  Quote begins  ", Position: 16}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddBookmark("saved", Bookmark{Name: "Invalid", Position: 61}); err == nil {
		t.Fatal("accepted bookmark outside the recording")
	}
	copyPath := filepath.Join(t.TempDir(), "library-backup.json")
	if err := m.MetadataExport(copyPath); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _, err := decodeMetadata(backup)
	if err != nil || len(encoded.Clips) != 1 || len(encoded.Recordings[0].Bookmarks) != 1 {
		t.Fatalf("metadata backup omitted the new Library entries: %v", err)
	}
	if err := m.MetadataPreview(legacy, ""); err != nil {
		t.Fatal(err)
	}
	if preview := m.Snapshot().Metadata.Preview; preview == nil || preview.Clips != 1 || preview.Bookmarks != 1 {
		t.Fatalf("preview omitted retained annotations: %+v", preview)
	}
	if err := m.MetadataRestore(m.Snapshot().Metadata.Preview.Token); err != nil {
		t.Fatal(err)
	}
	s := m.Snapshot()
	if len(s.Clips) != 1 || !s.Clips[0].Playable || len(s.Recordings[0].Bookmarks) != 1 || s.Recordings[0].Bookmarks[0].Name != "Quote begins" {
		t.Fatalf("legacy restore dropped new Library metadata: %+v", s)
	}
	stored, err := loadState(m.path)
	var library libraryIndex
	libraryErr := readLibraryFile(m.libraryPath(libraryFilename), &library)
	if err != nil || stored.Version != 1 || len(stored.Clips) != 0 || len(stored.Recordings[0].Bookmarks) != 0 ||
		libraryErr != nil || len(library.Clips) != 1 || library.Clips[0].Path != path || len(library.Bookmarks["saved"]) != 1 || library.Bookmarks["saved"][0].Position != 16 {
		t.Fatalf("Library index was not durable: %v", err)
	}
	clipID, mark := s.Clips[0].ID, s.Recordings[0].Bookmarks[0]
	if err := m.RemoveBookmark(s.Revision, "saved", mark.ID); err != nil {
		t.Fatal(err)
	}
	if len(m.Snapshot().Recordings[0].Bookmarks) != 0 {
		t.Fatal("bookmark was not removed")
	}
	if err := m.DeleteRecording(m.Snapshot().Revision, "saved"); err != nil {
		t.Fatal(err)
	}
	if clip, err := m.ClipPath(clipID); err != nil || clip.SourceRecordingID != "saved" {
		t.Fatalf("clip lost after deleting its source: %+v %v", clip, err)
	}
	if err := os.WriteFile(path, []byte("replacement audio"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ClipPath(clipID); err == nil || m.Snapshot().Clips[0].Playable {
		t.Fatal("replaced clip was treated as original audio")
	}
	if err := m.RemoveClip(m.Snapshot().Revision, clipID); err != nil {
		t.Fatal(err)
	}
	if audio, err := os.ReadFile(path); err != nil || string(audio) != "replacement audio" {
		t.Fatal("removing a clip entry altered the exported file", err)
	}
}

func TestInterruptedLibraryRestoreUsesCommittedRecordingIndex(t *testing.T) {
	for _, step := range []string{"before-index-replacement", "after-index-replacement"} {
		t.Run(step, func(t *testing.T) {
			m, _, _ := metadataFixture(t)
			if err := m.AddBookmark("saved", Bookmark{Name: "Existing", Position: 4}); err != nil {
				t.Fatal(err)
			}
			if err := m.Close(); err != nil {
				t.Fatal(err)
			}
			core, err := loadState(m.path)
			if err != nil {
				t.Fatal(err)
			}
			core.Revision++
			pending := pendingLibraryRestore{metadataDigest(mustMetadataJSON(core)), libraryIndex{Version: 1,
				Bookmarks: map[string][]Bookmark{"saved": {{ID: "restored", Name: "Restored", Position: 12}}}}}
			if err := replaceIndexFile(m.libraryPath(libraryRestoreFilename), mustMetadataJSON(pending)); err != nil {
				t.Fatal(err)
			}
			want := "Existing"
			if step == "after-index-replacement" {
				if err := persistState(m.path, core); err != nil {
					t.Fatal(err)
				}
				want = "Restored"
			}
			reopened, err := Open(m.config)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			snapshot := reopened.Snapshot()
			marks := snapshot.Recordings[0].Bookmarks
			if snapshot.LibraryError != "" || len(marks) != 1 || marks[0].Name != want {
				t.Fatalf("interrupted restore recovered the wrong bookmark: %+v", snapshot)
			}
		})
	}
}

func TestEditClipTitleAndRelinkAtomically(t *testing.T) {
	m, _, _ := metadataFixture(t)
	dir := t.TempDir()
	original := filepath.Join(dir, "quote.opus")
	moved := filepath.Join(dir, "moved.opus")
	wrong := filepath.Join(dir, "wrong.opus")
	for path, audio := range map[string]string{original: "clip audio", wrong: "fake audio"} {
		if err := os.WriteFile(path, []byte(audio), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.AddClip(Clip{Title: "Quote", Path: original, DurationSeconds: 4, StationName: "Station",
		SourceRecordingID: "saved", SourceTitle: "Show", SourceStart: 16}); err != nil {
		t.Fatal(err)
	}
	s := m.Snapshot()
	id := s.Clips[0].ID
	want, err := m.ClipPath(id)
	if err != nil {
		t.Fatal(err)
	}
	edit := func(title, path string) error {
		_, err := m.Request(Request{Action: "editClip", Revision: s.Revision, ID: id, Path: path,
			Clip: &Clip{Title: title, Path: wrong, SourceTitle: "ignore"}})
		return err
	}
	for _, bad := range []string{" ", "bad\nname", strings.Repeat("é", 129)} {
		if err := edit(bad, ""); err == nil {
			t.Fatalf("accepted title %q", bad)
		}
	}
	if err := os.Rename(original, moved); err != nil {
		t.Fatal(err)
	}
	if err := edit("Changed", wrong); !errors.Is(err, errClipMismatch) || m.Snapshot().Clips[0].Title != want.Title {
		t.Fatal("bad replacement changed the title", err)
	}
	if err := edit("  Café 電台  ", ""); err != nil {
		t.Fatal(err)
	}
	s.Revision--
	if err := edit("Stale", ""); err == nil {
		t.Fatal("accepted stale revision")
	}
	s = m.Snapshot()
	if s.Clips[0].Title != "Café 電台" || s.Clips[0].Playable {
		t.Fatal("bad missing clip", s.Clips)
	}
	if err := edit("Reconnected", moved); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(m.config)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	want.Title, want.Path = "Reconnected", moved
	if got, err := reopened.ClipPath(id); err != nil || got != want {
		t.Fatalf("unexpected persisted edit: %+v %v", got, err)
	}
}

// Preview can quick-save the entire 30-minute buffer. A single such clip
// must not hide the user's other clips or recording bookmarks on rollback.
func TestPreviewClipRollback(t *testing.T) {
	m, _, _ := metadataFixture(t)
	if err := m.AddBookmark("saved", Bookmark{Name: "Original", Position: 15}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, seconds := range map[string]float64{"old": 30, "preview": 1800} {
		path := filepath.Join(dir, name+".opus")
		if err := os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		if name == "preview" {
			if err := os.Truncate(path, (8<<20)+1); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.AddClip(Clip{Title: name, Path: path, DurationSeconds: seconds}); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(m.config)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	s := reopened.Snapshot()
	if s.LibraryError != "" || len(s.Clips) != 2 || len(s.Recordings) != 1 || len(s.Recordings[0].Bookmarks) != 1 {
		t.Fatal(s)
	}
	for _, row := range s.Clips {
		c, err := reopened.ClipPath(row.ID)
		if err != nil || !row.Playable {
			t.Fatal(row, err)
		}
		if row.Title == "preview" {
			if c.DurationSeconds != 1800 || c.Bytes != (8<<20)+1 || c.AudioSHA256 == "" {
				t.Fatal(c)
			}
			oversize := c
			oversize.Bytes = (48 << 20) + 1
			if validateClip(oversize) == nil {
				t.Fatal("accepted oversized clip")
			}
			c.DurationSeconds = 1801
			if validateClip(c) == nil {
				t.Fatal("accepted clip beyond the rewind limit")
			}
		}
	}
}
