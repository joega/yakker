package tool

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func installBackupVersion(t *testing.T, h *betaHarness, n int) {
	t.Helper()
	next := fmt.Sprintf("2.0.0-beta.%d", n)
	h.image = bytes.ReplaceAll(h.image, []byte(h.pin.Version), []byte(next))
	h.pin.Version = next
	h.pin.Image = UpdateArchive{fmt.Sprintf("%x", sha256.Sum256(h.image)), int64(len(h.image))}
	h.run(t, true, "check")
	h.run(t, true, "install", next)
}

func TestBetaBackupRotation(t *testing.T) {
	h := betaTest(t)
	parent := filepath.Dir(filepath.Dir(h.u.target))
	for cycle := range 2 {
		h.run(t, true, "enable")
		for i := 2; i <= 6; i++ {
			installBackupVersion(t, h, i)
			if i == 2 {
				continue
			}
			var b betaBackup
			if err := h.u.readState(betaBackupFile, &b); err != nil {
				t.Fatal(err)
			}
			if b.Version != fmt.Sprintf("2.0.0-beta.%d", i-1) || !betaMatches(filepath.Join(parent, b.Slot, "widget"), b.Version, b.Tree) {
				t.Fatalf("incorrect outgoing widget %+v", b)
			}
			slots, err := filepath.Glob(filepath.Join(parent, ".yakker-desktop-*"))
			if err != nil || len(slots) != 2 {
				t.Fatalf("want rollback slot and one backup, got %v, %v", slots, err)
			}
		}
		h.run(t, true, "rollback")
		slots, err := filepath.Glob(filepath.Join(parent, ".yakker-desktop-*"))
		if err != nil || len(slots) != 1 || !betaMatches(filepath.Join(slots[0], "widget"), h.pin.Version, mustBackupTree(t, h)) {
			t.Fatalf("cycle %d: incorrect rollback backups %v, %v", cycle, slots, err)
		}
	}
}

func mustBackupTree(t *testing.T, h *betaHarness) string {
	t.Helper()
	var b betaBackup
	if err := h.u.readState(betaBackupFile, &b); err != nil {
		t.Fatal(err)
	}
	return b.Tree
}

func TestBetaBackupPreservesUnknownFiles(t *testing.T) {
	for _, kind := range []string{"edited", "extra", "symlink", "untracked", "invalid", "protected", "failed update"} {
		t.Run(kind, func(t *testing.T) {
			h := betaTest(t)
			h.run(t, true, "enable")
			installBackupVersion(t, h, 2)
			installBackupVersion(t, h, 3)
			var b betaBackup
			if err := h.u.readState(betaBackupFile, &b); err != nil {
				t.Fatal(err)
			}
			parent := filepath.Dir(filepath.Dir(h.u.target))
			slot := filepath.Join(parent, b.Slot)
			file := filepath.Join(slot, "widget", "BarWidget.qml")
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "edited":
				must(os.WriteFile(file, []byte("custom"), 0600))
			case "extra":
				must(os.WriteFile(filepath.Join(slot, "notes"), []byte("mine"), 0600))
			case "symlink":
				must(os.Rename(slot, slot+"-saved"))
				must(os.Symlink(slot+"-saved", slot))
			case "untracked":
				must(os.Remove(filepath.Join(h.u.stateDir, betaBackupFile)))
			case "invalid":
				must(os.WriteFile(filepath.Join(h.u.stateDir, betaBackupFile), []byte("{"), 0600))
			case "protected":
				next, err := os.MkdirTemp(parent, ".yakker-desktop-")
				must(err)
				must(os.CopyFS(filepath.Join(next, "widget"), os.DirFS(filepath.Join(slot, "widget"))))
				tree, err := betaTree(filepath.Join(next, "widget"))
				must(err)
				h.u.retainBetaBackup(next, b.Version, tree, b.Slot)
				var newest betaBackup
				must(h.u.readState(betaBackupFile, &newest))
				if newest.Slot != filepath.Base(next) {
					t.Fatal("new backup was not recorded")
				}
			case "failed update":
				h.desktop.holdError = true
				h.run(t, false, "rollback")
				h.desktop.holdError = false
			}
			before, err := os.ReadFile(file)
			must(err)
			if kind != "protected" && kind != "failed update" {
				installBackupVersion(t, h, 4)
			}
			after, err := os.ReadFile(file)
			must(err)
			if !bytes.Equal(before, after) {
				t.Fatal("backup changed")
			}
			h.run(t, true, "rollback")
		})
	}
}

func TestBetaBackupFailedReceiptWrite(t *testing.T) {
	h := betaTest(t)
	h.run(t, true, "enable")
	h.run(t, true, "check")
	var state betaState
	if err := h.u.readState(betaFile, &state); err != nil {
		t.Fatal(err)
	}
	// A directory at the state destination makes the final rename fail.
	file := filepath.Join(h.u.stateDir, betaFile)
	if err := os.Rename(file, file+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0700); err != nil {
		t.Fatal(err)
	}
	if err := h.u.installBeta(t.Context(), h.u.target+"-gio", "", h.pin, &state); err == nil {
		t.Fatal("install with no durable receipt succeeded")
	}
	slots, err := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(h.u.target)), ".yakker-desktop-*"))
	if err != nil || len(slots) != 0 {
		t.Fatalf("staged backup leaked: %v %v", slots, err)
	}
}
