//go:build gio && !yakker_portable

package main

import (
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/joega/yakker/tools/go-player/engine"
)

func TestWidgetReattach(t *testing.T) {
	p := testPanel(t)
	p.dataDir = t.TempDir()
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	e, err := engine.New(30)
	if err != nil {
		t.Fatal(err)
	}
	p.p, p.halt, p.bufferMinutes = e, e.Close, 30
	if err = e.UseDiskHistory(p.dataDir); err != nil {
		t.Fatal(err)
	}
	if err = e.Append(make([]int16, 12*sampleRate*2)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		server, client := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); defer server.Close(); p.widgetStream(t.Context(), server) }()
		client.SetDeadline(time.Now().Add(5 * time.Second))
		enc, dec := json.NewEncoder(client), json.NewDecoder(client)
		send := func(action string, value any) map[string]any {
			t.Helper()
			if err := enc.Encode(map[string]any{"action": action, "serial": 3, "value": value, "minutes": value}); err != nil {
				t.Fatal(err)
			}
			var m map[string]any
			if err := dec.Decode(&m); err != nil {
				t.Fatal(err)
			}
			if m["error"] != nil || m["serial"] != float64(3) {
				t.Fatal(m)
			}
			return m
		}
		status := send("status", nil)
		if status["stations"] == nil || status["recordings"] == nil || status["bufferEnd"] != float64(12) {
			t.Fatal(status)
		}
		if i == 0 {
			if r := send("pause", nil); r["paused"] != true || r["stations"] != nil || r["recordings"] != nil {
				t.Fatal(r)
			}
			send("seek", 5)
			send("skip", -2)
			send("volume", 42)
			send("mute", true)
			send("sleepTimer", 5)
		} else {
			if status["volume"] != float64(42) || status["muted"] != true || status["paused"] != true || status["position"] != float64(3) || widgetNumber(status, "sleepRemaining") < 290 {
				t.Fatal(status)
			}
			if send("live", nil)["paused"] != false {
				t.Fatal("live did not resume")
			}
			if send("stop", nil)["wanted"] != false {
				t.Fatal("stop failed")
			}
		}
		if err = enc.Encode(map[string]string{"action": "quit"}); err != nil {
			t.Fatal(err)
		}
		client.Close()
		<-done
		if p.widgetClients != 0 || p.quitting {
			t.Fatal("shell reload leaked client or quit owner")
		}
	}
}

func TestWidgetPreferences(t *testing.T) {
	p := testPanel(t)
	p.dataDir = t.TempDir()
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	call := func(action string, q map[string]any) error {
		q["action"] = action
		return p.widgetAction(q, map[string]any{})
	}
	if err := call("upsertStation", map[string]any{"station": map[string]any{"name": "Extra", "streamUrl": "https://example.test/live", "city": "Boston"}}); err != nil {
		t.Fatal(err)
	}
	id := p.Custom[0].ID
	if err := call("favorite", map[string]any{"stationId": id, "enabled": true}); err != nil {
		t.Fatal(err)
	}
	if err := call("configure", map[string]any{"stationId": id, "bufferMinutes": float64(0)}); err != nil {
		t.Fatal(err)
	}
	if err := call("configure", map[string]any{"stationId": "missing"}); err == nil {
		t.Fatal("accepted missing station")
	}
	q := testPanel(t)
	q.dataDir = p.dataDir
	if err := q.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	if q.Buffer != -1 || q.r.current.ID != id || !q.Favorites[id] || q.Details[id].City != "Boston" {
		t.Fatal(q.preferences)
	}
	if err := call("deleteStation", map[string]any{"stationId": id}); err != nil {
		t.Fatal(err)
	}
	stale, err := json.Marshal(q.preferences)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.guiCommand(guiRequest{Op: "preferences", Args: []string{string(stale), "0"}}, 0, &guiReply{}); err == nil {
		t.Fatal("stale GUI restored deleted custom station")
	}
	q.state = p.transportSnapshot()
	q.index = q.state.Index
	if err := q.reloadWidgetPreferences(); err != nil {
		t.Fatal(err)
	}
	if len(q.Custom) != 0 || q.r.current.ID != "test" || q.Favorites[id] {
		t.Fatal("stale catalog")
	}
}

func TestWidgetLiveActions(t *testing.T) {
	p := testPanel(t)
	e, err := engine.New(90)
	if err != nil {
		t.Fatal(err)
	}
	p.p, p.halt, p.bufferMinutes = e, e.Close, 5
	if err = e.Append(make([]int16, 70*sampleRate*2)); err != nil {
		t.Fatal(err)
	}
	source := float64(p.widgetSource())
	send := func(action string, value any, fail bool) map[string]any {
		t.Helper()
		out := map[string]any{}
		err := p.widgetAction(map[string]any{"action": action, "value": value, "source": source}, out)
		if err != nil || (out["liveError"] != nil) != fail {
			t.Fatalf("%s: %v %v", action, out, err)
		}
		p.widgetState(out)
		return out
	}
	send("seek", float64(67), false)
	send("markLive", nil, false)
	m := p.liveMarks()
	if len(m) != 1 || m[0].Frame != 67*sampleRate {
		t.Fatal(m)
	}
	id := float64(m[0].ID)
	for _, n := range []any{nil, "30", -2.0, 1801.0, 0.5} {
		send("quickSave", n, true)
	}
	send("saveMark", 0.0, true)
	send("renameLive", id+.5, true)
	out := map[string]any{}
	if err := p.widgetAction(map[string]any{"action": "renameLive", "source": source, "value": id, "name": "First period"}, out); err != nil || out["liveError"] != nil || p.liveMarks()[0].Name != "First period" {
		t.Fatalf("rename: %v %v", out, err)
	}
	send("jumpLive", nil, true)
	send("removeLive", id+.5, true)
	send("replay", float64(15), true)
	for _, n := range []float64{10, 30, 60} {
		send("jumpLive", float64(0), false)
		if got := send("replay", n, false)["position"]; got != 67-n {
			t.Fatalf("replay %v: %v", n, got)
		}
	}
	if got := send("jumpLive", id, false)["position"]; got != float64(67) {
		t.Fatal(got)
	}
	p.generation++
	for _, a := range []string{"replay", "quickSave", "markLive", "jumpLive", "removeLive", "renameLive", "saveMark"} {
		send(a, id, true)
	}
	source = float64(p.widgetSource())
	if got := send("removeLive", id, false)["liveMarks"]; got != nil {
		t.Fatal(got)
	}
	send("jumpLive", id, true)
	send("saveMark", id, true)
}
