package updatestate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLockIdleProtectsUpdaterJournal(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_STATE_HOME", base)
	dir := filepath.Join(base, "yakker", "updates")
	f, err := LockIdle()
	if err != nil {
		t.Fatal(err)
	}
	if other, err := LockIdle(); err == nil {
		other.Close()
		t.Fatal("concurrent lock succeeded")
	}
	f.Close()
	journal := filepath.Join(dir, "transaction.json")
	if err := os.WriteFile(journal, []byte(`{"phase":"replacing"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if other, err := LockIdle(); err == nil {
		other.Close()
		t.Fatal("interrupted update ignored")
	}
	if err := os.WriteFile(journal, []byte(`{"phase":"complete"}`), 0600); err != nil {
		t.Fatal(err)
	}
	f, err = LockIdle()
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	link := filepath.Join(base, "copy")
	if err := os.Link(journal, link); err != nil {
		t.Fatal(err)
	}
	if other, err := LockIdle(); err == nil {
		other.Close()
		t.Fatal("linked journal accepted")
	}
}
