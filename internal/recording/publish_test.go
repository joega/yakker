package recording

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFinalizeAudioNoReplace(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Radio des Îles 東京")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	temp, final := filepath.Join(folder, "émission.partial"), filepath.Join(folder, "émission.opus")
	if err := os.WriteFile(temp, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := finalizeFile(temp, final); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(temp, []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := finalizeFile(temp, final); err == nil {
		t.Fatal("final name was already occupied")
	}
	for path, want := range map[string]string{temp: "second", final: "first"} {
		if data, err := os.ReadFile(path); err != nil || string(data) != want {
			t.Fatalf("%s = %q, %v", path, data, err)
		}
	}
}
