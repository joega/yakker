package recording

import (
	"os"
	"path/filepath"
	"testing"
)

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
	if err := m.MetadataRestore(m.Snapshot().Metadata.Preview.Token); err != nil {
		t.Fatal(err)
	}
	s := m.Snapshot()
	if len(s.Clips) != 1 || !s.Clips[0].Playable || len(s.Recordings[0].Bookmarks) != 1 || s.Recordings[0].Bookmarks[0].Name != "Quote begins" {
		t.Fatalf("legacy restore dropped new Library metadata: %+v", s)
	}
	stored, err := loadState(m.path)
	if err != nil || stored.Version != libraryIndexVersion || stored.Clips[0].Path != path || stored.Recordings[0].Bookmarks[0].Position != 16 {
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
