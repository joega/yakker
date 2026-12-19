//go:build gio && (linux || windows || (darwin && !ios)) && !yakker_portable

package main

import (
	"encoding/gob"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// Drive the same pipe protocol as a real GUI, without a display or network.
// Disconnect mid-playback and reconnect to the same engine and disk ring.
func testGUITransport(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	base := t.TempDir()
	st := station{"fixture", "Yakker café", "http://127.0.0.1:1/test"}
	r, _, err := desktopRecorder(t.Context(), base, []station{st}, st)
	must(err)
	owner := &panel{session: &session{ctx: t.Context(), r: r, dataDir: filepath.Join(base, "yakker-go"), volume: 75, null: true, desktopPolling: true}}
	owner.l.backend = r.backend
	defer owner.close()
	must(owner.loadPreferences())
	must(owner.refresh())
	source, err := engine.New(30)
	must(err)
	owner.p = source
	owner.generation = 3
	owner.halt = source.Close
	must(source.UseDiskHistory(base))
	source.EnableWaveform()
	must(source.Append(make([]int16, 12*sampleRate*2)))
	connect := func() (*panel, func()) {
		requests, send := io.Pipe()
		replies, reply := io.Pipe()
		done := make(chan error, 1)
		go func() { done <- owner.serveGUI(requests, reply, 0); reply.Close() }()
		c := &guiClient{send: gob.NewEncoder(send), receive: gob.NewDecoder(replies)}
		hello, e := c.call(guiRequest{Op: "hello"})
		must(e)
		if len(hello.Stations) != 1 || hello.Stations[0] != st {
			t.Fatal("wrong station catalog")
		}
		client := &panel{session: &session{ctx: t.Context(), remote: c, r: &recorder{stations: hello.Stations, current: st, backend: c}, dataDir: owner.dataDir, desktopPolling: true}}
		client.l.backend = c
		must(client.loadPreferences())
		must(client.refresh())
		must(client.control("state"))
		return client, func() {
			send.Close()
			if e := <-done; !errors.Is(e, io.EOF) {
				t.Fatal(e)
			}
			replies.Close()
			requests.Close()
		}
	}
	ui, detach := connect()
	if _, err := ui.remote.Freeze(0, sampleRate, ui.generation-1); err == nil {
		t.Fatal("stale capture accepted on new station")
	}
	// Store a live mark in the owner, then replace the entire window.
	must(ui.seek(.75))
	must(ui.liveAction("markLive", 0))
	must(ui.renameLive(1, "First play"))
	if len(ui.liveMarks()) != 1 || ui.liveMarks()[0].Frame != 9*sampleRate {
		t.Fatal("missing live mark")
	}
	if _, err := ui.remote.Control("liveAction", "markLive", "0", "12345"); err == nil {
		t.Fatal("stale station accepted")
	}
	ui.gain(32)
	ui.mute()
	ui.toggleFavorite(st.ID)
	must(ui.toggle())
	must(ui.seek(.5))
	end, pos, _ := ui.stats()
	if !ui.paused || !ui.active() || ui.p != nil || end != 12*sampleRate || pos != 6*sampleRate || !owner.muted || owner.volume != 32 || !owner.Favorites[st.ID] {
		t.Fatal("engine mismatch", end, pos)
	}
	detach()
	ui, detach = connect()
	defer detach()
	if _, after, _ := ui.stats(); after != pos || !ui.paused || !ui.muted || ui.volume != 32 {
		t.Fatal("lost transport state")
	}
	if len(ui.liveMarks()) != 1 || ui.liveMarks()[0].Name != "First play" {
		t.Fatal("lost live bookmark name")
	}
	must(ui.liveAction("jumpLive", 0))
	if _, at, _ := ui.stats(); at != 9*sampleRate || ui.paused {
		t.Fatal("lost live mark", at)
	}
	must(ui.liveAction("replay", 10))
	if _, at, _ := ui.stats(); at != 0 {
		t.Fatal("replay not clamped", at)
	}
	must(ui.liveAction("removeLive", 1))
	if len(ui.liveMarks()) != 0 {
		t.Fatal("stale removed live mark")
	}
	must(ui.toggle())
	must(ui.seek(.5))
	ui.status = ""
	must(ui.prepareCut())
	if ui.cut == nil {
		t.Fatal("missing cut", ui.status)
	}
	ui.previewCut("Start")
	if ui.status != "" {
		t.Fatal(ui.status)
	}
	must(ui.saveCut())
	if len(ui.snapshot.Clips) != 1 {
		t.Fatal("clip publication failed", ui.status)
	}
	clip := ui.snapshot.Clips[0]
	must(ui.restartSaved(clip.ID, true))
	if ui.liveAction("markLive", 0) == nil || ui.liveAction("quickSave", 0) == nil {
		t.Fatal("live actions during saved playback")
	}
	if ui.head().ID != clip.ID || !ui.l.clip {
		t.Fatal("saved playback not attached")
	}
	// Bypass the child's cached checks as a stale window would.
	for _, action := range []string{"removeClip", "deleteRecording", "metadataPreview", "metadataRestore"} {
		_, err := ui.r.backend.Request(recording.Request{Action: action, ID: clip.ID, Revision: ui.snapshot.Revision})
		if err == nil || !strings.HasPrefix(err.Error(), "stop ") {
			t.Fatalf("%s bypassed owner safeguard: %v", action, err)
		}
	}
	owner.ui.Lock()
	owner.changing = true
	owner.ui.Unlock()
	_, err = ui.r.backend.Request(recording.Request{Action: "removeClip", ID: clip.ID, Revision: ui.snapshot.Revision})
	if err == nil || err.Error() != "recorder unavailable" {
		t.Fatal("handoff guard", err)
	}
	owner.ui.Lock()
	owner.changing = false
	owner.ui.Unlock()
	must(ui.refresh())
	if len(ui.snapshot.Clips) != 1 {
		t.Fatal("lost playing clip")
	}
	must(ui.adjust("speed", "1.25"))
	if ui.head().Speed != 1.25 {
		t.Fatal("speed")
	}
	ui.stopAudio()
	if ui.active() || owner.active() {
		t.Fatal("still playing")
	}
}

type gatedLibrary struct {
	entered, release chan struct{}
}

func (b gatedLibrary) Request(q recording.Request) (recording.Reply, error) {
	close(b.entered)
	<-b.release
	return recording.Reply{}, nil
}

func TestGUIRecorderHandoff(t *testing.T) {
	requireRecorder(t)
	owner := testPanel(t)
	next := owner.r
	old := gatedLibrary{make(chan struct{}), make(chan struct{})}
	owner.r = &recorder{backend: old}
	requests, send := io.Pipe()
	replies, reply := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- owner.serveGUI(requests, reply, 0); reply.Close() }()
	client := &guiClient{send: gob.NewEncoder(send), receive: gob.NewDecoder(replies)}
	defer func() { send.Close(); replies.Close(); <-done; requests.Close() }()
	result := make(chan error, 1)
	go func() {
		_, err := client.Request(recording.Request{Action: "deleteRecording", ID: "old"})
		result <- err
	}()
	<-old.entered
	if owner.ui.TryLock() {
		owner.ui.Unlock()
		t.Error("recorder can be replaced during deletion")
	}
	swapped := make(chan struct{})
	go func() {
		owner.ui.Lock()
		owner.r = next
		owner.l.replaceBackend(next.backend)
		owner.ui.Unlock()
		close(swapped)
	}()
	close(old.release)
	<-swapped
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	r, err := client.Request(recording.Request{Action: "snapshot"})
	if err != nil || r.Snapshot == nil || !r.Snapshot.Available {
		t.Fatal("new recorder unavailable", err)
	}
}
