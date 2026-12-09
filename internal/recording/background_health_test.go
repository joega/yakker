package recording

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackgroundRetryResetsOnlyItsOwnStartLimit(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	t.Setenv("YAKKER_TEST_UNIT_COMMANDS", filepath.Join(root, "commands"))
	background := Background{DataDir: filepath.Join(root, "data")}
	if err := os.MkdirAll(background.dir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := background.writePreferences(backgroundPreferences{Enabled: true, Protocol: ServiceProtocol}); err != nil {
		t.Fatal(err)
	}
	manager := `#!/bin/sh
printf '%s\n' "$*" >> "$YAKKER_TEST_UNIT_COMMANDS"
case "$3" in
  show) printf '%s\n' 'LoadState=loaded' 'ActiveState=failed' 'Result=start-limit-hit' ;;
  reset-failed) [ "$#" -eq 4 ] && [ "$4" = yakker-recording.service ] ;;
  enable) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "systemctl"), []byte(manager), 0700); err != nil {
		t.Fatal(err)
	}
	if err := background.Start(t.Context()); err == nil {
		t.Fatal("expected the fixture's start failure")
	}
	log, err := os.ReadFile(filepath.Join(root, "commands"))
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimSpace(string(log)), "\n")
	if len(calls) != 3 || calls[1] != "--user --no-ask-password reset-failed yakker-recording.service" ||
		!strings.HasPrefix(calls[2], "--user --no-ask-password enable --now ") {
		t.Fatalf("unexpected background retry calls: %q", calls)
	}
}
