//go:build gio && !yakker_portable

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/joega/yakker/internal/recording"
)

// Run this binary-level test on a private session bus with a real-time MP3 fixture.
func TestLinuxHiddenSchedule(t *testing.T) {
	exe := os.Getenv("YAKKER_LINUX_QA_EXE")
	if exe == "" || os.Getenv("YAKKER_TEST_BUS") != "1" {
		t.Skip("requires packaged Linux player and isolated bus")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	audio, err := os.ReadFile(os.Getenv("YAKKER_MP3"))
	must(err)
	if len(audio) < 1600 {
		t.Fatal("missing MP3 fixture")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		for {
			for i := 0; i < len(audio); i += 1600 {
				b := audio[i:min(len(audio), i+1600)]
				if _, err := w.Write(b); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
					return
				case <-time.After(time.Duration(len(b)) * time.Second / 16000):
				}
			}
		}
	}))
	defer server.Close()
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("XDG_RUNTIME_DIR", base)
	st := station{"fixture", "Test stream", server.URL + "/radio.mp3"}
	open := func() *recorder {
		r, _, err := desktopRecorder(t.Context(), base, []station{st}, st)
		must(err)
		return r
	}
	r := open()
	at := time.Now().UTC().Truncate(time.Second).Add(6 * time.Second)
	start := at.Truncate(time.Minute).Add(time.Minute)
	rule := recording.Schedule{Kind: "once", Date: start.Format(time.DateOnly), StationID: st.ID, StationName: st.Name, StreamURL: st.StreamURL, Label: "Hidden capture", StartTime: start.Format("15:04"), EndTime: start.Add(time.Minute).Format("15:04"), Timezone: "UTC", Enabled: true, PreRollSeconds: int(start.Sub(at) / time.Second)}
	err = r.manager.UpsertSchedule(r.manager.Snapshot().Revision, rule)
	must(r.close())
	must(err)
	bus, err := dbus.ConnectSessionBus()
	must(err)
	defer bus.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	defer cancel()
	player := exec.CommandContext(ctx, exe, "-data", base, "-background", "-null", "-stream", st.StreamURL)
	player.Stderr = os.Stderr
	must(player.Start())
	defer func() {
		if player.ProcessState == nil {
			cancel()
			_ = player.Wait()
		}
	}()
	waitCount := func(n int32, limit time.Duration) {
		t.Helper()
		deadline := time.Now().Add(limit)
		for time.Now().Before(deadline) {
			v, e := bus.Object(mediaName, mediaPath).GetProperty(playerIF + ".Metadata")
			if e == nil {
				meta, ok := v.Value().(map[string]dbus.Variant)
				if ok && meta["yakker:recordings"].Value() == n {
					return
				}
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatal("MPRIS never reported active recording count", n)
	}
	quit := func() ([]byte, error) {
		return exec.CommandContext(ctx, exe, "-data", base, "-quit-background").CombinedOutput()
	}
	waitCount(0, 5*time.Second)
	waitCount(1, 12*time.Second)
	if msg, err := quit(); err == nil || !strings.Contains(string(msg), "stop active recordings") {
		t.Fatal("unsafe quit", err, string(msg))
	}
	waitCount(0, 125*time.Second)
	if msg, err := quit(); err != nil {
		t.Fatal(err, string(msg))
	}
	must(player.Wait())
	saved := open()
	defer saved.close()
	items := saved.manager.Snapshot().Recordings
	if len(items) != 1 || !items[0].Playable || items[0].DurationSeconds < 50 {
		t.Fatal("missing scheduled audio", items)
	}
	t.Logf("reopened %.2fs scheduled audio", items[0].DurationSeconds)
}
