package recording

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSleepProtectionReapsHelperWhenReleased(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "systemd-inhibit")
	t.Setenv("PATH", dir)
	fixture := "#!/bin/sh\n" +
		"test \"$1\" = --what=sleep && test \"$2\" = --mode=block && test \"$5\" = --no-ask-password || exit 1\n" +
		"shift 5\nexec \"$@\"\n"
	if err := os.WriteFile(path, []byte(fixture), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	lease, err := inhibitSleep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lease.Done():
	case <-ctx.Done():
		t.Fatal("inhibitor helper survived EOF")
	}
}
