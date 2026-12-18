package recording

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPublishAudioWindowsAliases(t *testing.T) {
	dir := t.TempDir()
	temp := filepath.Join(dir, "audio.partial")
	if err := os.WriteFile(temp, []byte("audio"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CON.opus", "NUL .opus", "existing.file:stream.opus"} {
		if err := PublishAudio(temp, filepath.Join(dir, name)); !errors.Is(err, os.ErrInvalid) {
			t.Errorf("accepted %q: %v", name, err)
		}
	}
}
