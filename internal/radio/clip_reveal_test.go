package radio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRevealClipOpensParentWhenSelectionIsUnavailable(t *testing.T) {
	bin := t.TempDir()
	request := filepath.Join(bin, "folder-request")
	t.Setenv("PATH", bin)
	t.Setenv("YAKKER_FOLDER_REQUEST", request)
	if err := os.WriteFile(filepath.Join(bin, "busctl"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	opener := filepath.Join(bin, "xdg-open")
	if err := os.WriteFile(opener, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$YAKKER_FOLDER_REQUEST\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(bin, "Clips # 1")
	if err := revealClipFile(t.Context(), filepath.Join(folder, "Quote.opus")); err != nil {
		t.Fatal(err)
	}
	if contents, err := os.ReadFile(request); err != nil || string(contents) != folder+"\n" {
		t.Fatalf("opener received %q instead of the containing folder: %v", contents, err)
	}
	if err := os.WriteFile(opener, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := revealClipFile(t.Context(), filepath.Join(folder, "Quote.opus")); err == nil {
		t.Fatal("a failed folder launch reported success")
	}
}
