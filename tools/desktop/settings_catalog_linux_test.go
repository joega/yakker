//go:build gio && !yakker_portable

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

func TestUnreadableOwnerPreferences(t *testing.T) {
	p := testPanel(t)
	p.dataDir = t.TempDir()
	path := filepath.Join(p.dataDir, "desktop.json")
	if err := recording.ReplacePrivateFile(path, []byte("null")); err != nil {
		t.Fatal(err)
	}
	if err := p.loadPreferences(); err == nil {
		t.Fatal("accepted null preferences")
	}
	if err := p.acceptPreferences(`{"Listening":{"Volume":75},"Compact":true}`); err == nil || p.Compact || p.Listening != nil {
		t.Fatal("child bypassed owner write guard")
	}
	if err := p.widgetPreferences("favorite", p.r.current.ID, 0, map[string]any{"enabled": true}); err == nil {
		t.Fatal("widget bypassed owner write guard")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "null" {
		t.Fatal("changed original settings", err)
	}
}

// Dispatch synchronously so each edit can also check the owner's engine.
type catalogClient struct {
	remotePlayer
	owner *panel
}

func (c catalogClient) Control(op string, args ...string) (transportState, error) {
	err := c.owner.guiCommand(guiRequest{Op: op, Args: args}, 0, &guiReply{})
	return c.owner.transportSnapshot(), err
}

func TestStationPlaybackEdits(t *testing.T) {
	for _, client := range []string{"local", "split", "widget"} {
		for _, playback := range []string{"live", "paused", "saved"} {
			t.Run(client+"/"+playback, func(t *testing.T) {
				must := func(err error) {
					t.Helper()
					if err != nil {
						t.Fatal(err)
					}
				}
				requested := make(chan string, 1)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requested <- r.URL.Path
					<-r.Context().Done()
				}))
				t.Cleanup(server.Close)
				p := testPanel(t)
				p.dataDir = t.TempDir()
				must(p.loadPreferences())
				earlier := station{"a", "First", server.URL + "/a"}
				current := station{"b", "Second", server.URL + "/b"}
				p.Custom = []station{earlier, current}
				must(p.saveCatalog(0))
				p.selectStation(2)
				source, err := engine.New(30)
				must(err)
				p.p, p.halt = source, source.Close
				must(source.Append(make([]int16, 2*sampleRate)))
				if playback == "paused" {
					must(p.toggle())
				} else if playback == "saved" {
					path := filepath.Join(p.dataDir, "saved.opus")
					must(engine.SaveClip(path, make([]int16, 4*sampleRate), sampleRate))
					p.l.clip = true
					must(p.l.deck.Play([]engine.Part{{ID: "saved", Frames: 2 * sampleRate, Path: func() (string, error) { return path, nil }}}, 0, 1, true))
				}
				p.setTimer(20)
				deadline := p.sleepDeadline.Load()
				ui := p
				if client == "split" {
					ui = &panel{session: &session{remote: catalogClient{owner: p}, r: &recorder{stations: []station{p.r.stations[0]}}, dataDir: p.dataDir, snapshot: p.snapshot}}
					must(ui.loadPreferences())
					must(ui.control("state"))
				}
				edit := func(st station, remove bool) {
					t.Helper()
					if client == "widget" {
						q := map[string]any{"action": "upsertStation", "station": map[string]any{"id": st.ID, "name": st.Name, "streamUrl": st.StreamURL, "city": "Boston"}}
						if remove {
							q["action"], q["stationId"] = "deleteStation", st.ID
						}
						must(p.widgetAction(q, map[string]any{}))
					} else {
						ui.openSettings()
						ui.settings.loadStation(st, stationDetails{City: "Boston"})
						must(ui.customStation(remove))
					}
					if ui.r.current != p.r.current || ui.index != p.index || ui.active() != p.active() {
						t.Fatal("client disagrees with owner", ui.r.current, p.r.current)
					}
				}
				edit(earlier, true)
				current.Name = "Renamed"
				edit(current, false)
				if p.p != source || p.index != 1 || p.r.current != current || p.sleepDeadline.Load() != deadline || p.paused != (playback == "paused") {
					t.Fatal("metadata edit or reindex disrupted playback")
				}
				current.StreamURL = server.URL + "/replacement"
				edit(current, false)
				if playback != "saved" {
					if p.p == source || !p.active() || p.paused != (playback == "paused") || p.sleepDeadline.Load() != deadline {
						t.Fatal("URL edit lost playback state")
					}
					select {
					case path := <-requested:
						if path != "/replacement" {
							t.Fatal(path)
						}
					case <-time.After(5 * time.Second):
						t.Fatal("replacement URL never requested")
					}
				}
				edit(current, true)
				if p.index != 0 || p.Listening.Station != p.r.stations[0].ID {
					t.Fatal("wrong fallback selection")
				}
				if playback == "saved" {
					if p.p != source || p.head().ID != "saved" || p.sleepDeadline.Load() != deadline {
						t.Fatal("station edit interrupted saved audio")
					}
				} else if p.active() || p.sleepDeadline.Load() != 0 {
					t.Fatal("removed stream still active")
				}
			})
		}
	}
}
