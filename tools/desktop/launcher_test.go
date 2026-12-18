//go:build gio && linux && !yakker_portable

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLauncherOwnership(t *testing.T) {
	root := t.TempDir()
	exe := "/tmp/My 50% $Player.AppImage"
	if err := launcher("install", exe, root); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "applications", desktopID+".desktop")
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), `Exec="/tmp/My 50%% \\$Player.AppImage"`) {
		t.Fatal(string(b), err)
	}
	if err = launcher("remove", exe, root); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"install", "remove"} {
		if launcher(action, exe, root) == nil {
			t.Fatal("overwrote an unrelated launcher")
		}
	}
}
