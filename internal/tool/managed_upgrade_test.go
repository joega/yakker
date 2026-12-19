package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Exercise the shipped 1.11.4 updater with a managed 2.0 installation, a
// candidate 1.11.5 archive and both pinned AppImages. Only network transport,
// manifest validation and shell IPC are simulated by the acceptance fixture.
func TestManagedWidgetUpgrade(t *testing.T) {
	commit := os.Getenv("YAKKER_WIDGET_COMMIT")
	if commit == "" || runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("set YAKKER_WIDGET_COMMIT to the commit used to build both release archives")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	archives := filepath.Join(root, "dist")
	raw, err := GenerateReleasePin(root, archives, commit)
	if err != nil {
		t.Fatal(err)
	}
	var old, pin ReleasePin
	acceptanceReadJSON(t, filepath.Join(root, "packaging/release-lock.json"), &old)
	if err = json.Unmarshal(raw, &pin); err != nil || old.Tag != "v1.11.4" || pin.Tag != "v1.11.5" {
		t.Fatal(err, old.Tag, pin.Tag)
	}
	legacy := t.TempDir()
	bundle, err := os.ReadFile(filepath.Join(archives, archiveName(old.Tag, "amd64")))
	if err != nil {
		t.Fatal(err)
	}
	if err = extractUpdate(bundle, legacy); err != nil {
		t.Fatal(err)
	}
	widget := filepath.Join(legacy, "yakker")
	if err = verifyUpdateBundle(widget, old, "amd64"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	t.Log(acceptanceScenario(t, ctx, widget, archives, pin, raw, "managed-widget-upgrade"))
}

func managedRoutes(t *testing.T, routes map[string][]byte, archives string) {
	routes[updateReleaseURL] = mustJSON(map[string]any{"tag_name": "v2.0.0", "draft": false, "prerelease": false})
	for _, name := range []string{"desktop-lock.json", "desktop-stable.json", "desktop-preview.json"} {
		path := filepath.Join(filepath.Dir(archives), "packaging", name)
		var pin betaPin
		acceptanceReadJSON(t, path, &pin)
		routes["https://raw.githubusercontent.com/joega/yakker/main/packaging/"+name] = mustJSON(pin)
		image := "Yakker-" + pin.Version + "-linux-x86_64.AppImage"
		data, err := os.ReadFile(filepath.Join(archives, image))
		if err != nil {
			t.Fatal(err)
		}
		routes[updateRepository+"/releases/download/v"+pin.Version+"/"+image] = data
	}
}
