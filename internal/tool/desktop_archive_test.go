package tool

import (
	"encoding/json"
	"os"
	"testing"
)

// Exercise the actual verified AppImage, its embedded controller and Omarchy's
// validator in a private HOME. Only HTTP transport and desktop holds are faked.
func TestPinnedDesktopArchive(t *testing.T) {
	path := os.Getenv("YAKKER_TEST_DESKTOP_APPIMAGE")
	if path == "" {
		t.Skip("set YAKKER_TEST_DESKTOP_APPIMAGE to the pinned Linux x86-64 build")
	}
	systemPath := os.Getenv("PATH")
	h := betaTest(t)
	t.Setenv("PATH", systemPath)
	pin, err := os.ReadFile("../../packaging/desktop-preview.json")
	if err != nil {
		t.Fatal(err)
	}
	h.pin = betaPin{}
	if err := json.Unmarshal(pin, &h.pin); err != nil {
		t.Fatal(err)
	}
	h.image, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h.run(t, true, "enable")
	h.run(t, true, "check")
	if s := h.run(t, true, "install", h.pin.Version); !s.InBar || !s.CanRollback || s.Installed != h.pin.Version {
		t.Fatal(s)
	}
	if s := h.run(t, true, "rollback"); s.InBar || s.CanRollback || s.Enabled || s.Installed != "" {
		t.Fatal(s)
	}
}
