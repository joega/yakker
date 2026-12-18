//go:build gio && !yakker_portable

package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/joega/yakker/internal/recording"
	"golang.org/x/sys/windows"
)

func TestWindowsClosePolicy(t *testing.T) {
	s := recording.Snapshot{}
	if keepRecorder(s) {
		t.Fatal("idle owner")
	}
	s.ActiveCount = 1
	if !keepRecorder(s) {
		t.Fatal("active recording")
	}
	s.ActiveCount = 0
	s.Schedules = []recording.Schedule{{Enabled: true}}
	if !keepRecorder(s) {
		t.Fatal("scheduled recording")
	}
	s.Schedules[0].Enabled = false
	if keepRecorder(s) {
		t.Fatal("disabled schedule")
	}
}

// Use the OS counters of the player process alone, excluding the test driver.
func sampleWindowsPlayer(t *testing.T, process windows.Handle, phase string) {
	t.Helper()
	cpu := func() uint64 {
		var a, b, k, u windows.Filetime
		if err := windows.GetProcessTimes(process, &a, &b, &k, &u); err != nil {
			t.Fatal(err)
		}
		return (uint64(k.HighDateTime)<<32 | uint64(k.LowDateTime)) + (uint64(u.HighDateTime)<<32 | uint64(u.LowDateTime))
	}
	start := time.Now()
	before := cpu()
	var counters struct {
		Size, Faults                                                                                uint32
		Peak, WorkingSet, PeakPaged, Paged, PeakNonPaged, NonPaged, Pagefile, PeakPagefile, Private uintptr
	}
	counters.Size = uint32(unsafe.Sizeof(counters))
	mem := windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	var total uint64
	const samples = 20
	for range samples {
		time.Sleep(200 * time.Millisecond)
		ok, _, err := mem.Call(uintptr(process), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size))
		if ok == 0 {
			t.Fatal(err)
		}
		total += uint64(counters.WorkingSet)
	}
	load := float64(cpu()-before) / 1e5 / time.Since(start).Seconds()
	t.Logf("%s working_set_mib=%.2f private_mib=%.2f cpu_one_core=%.2f%%", phase, float64(total)/samples/(1<<20), float64(counters.Private)/(1<<20), load)
}

// Run only with a disposable library and local audio. Address the launched
// process's own HWNDs, even if another player is running on the same desktop.
func TestWindowsPlayerShell(t *testing.T)   { runWindowsShell(t, "manual") }
func TestWindowsScheduledTray(t *testing.T) { runWindowsShell(t, "scheduled") }

func TestWindowsTrayOnly(t *testing.T) { runWindowsShell(t, "play") }
func runWindowsShell(t *testing.T, mode string) {
	scheduled := mode == "scheduled"
	exe := os.Getenv("YAKKER_QA_EXE")
	if exe == "" {
		t.Skip("set YAKKER_QA_EXE to the packaged player")
	}
	audio, err := os.ReadFile(os.Getenv("YAKKER_MP3"))
	if err != nil || len(audio) < 1600 {
		t.Fatal("missing fixture", err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "audio/mpeg")
		for {
			for i := 0; i < len(audio); i += 1600 {
				chunk := audio[i:min(i+1600, len(audio))]
				if _, err := w.Write(chunk); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
					return
				case <-time.After(time.Duration(len(chunk)) * time.Second / 16000):
				}
			}
		}
	}))
	defer server.Close()
	base := t.TempDir()
	args := []string{"-data", base, "-null", "-stream", server.URL + "/radio.mp3"}
	ctx, cancel := context.WithTimeout(t.Context(), 85*time.Second)
	defer cancel()
	list := []station{{"fixture", "Test stream", server.URL + "/radio.mp3"}}
	if scheduled {
		r, _, err := desktopRecorder(ctx, base, list, list[0])
		if err != nil {
			t.Fatal(err)
		}
		at := time.Now().UTC().Truncate(time.Second).Add(9 * time.Second)
		start := at.Truncate(time.Minute).Add(time.Minute)
		rule := recording.Schedule{Kind: "once", Date: start.Format(time.DateOnly), StationID: "fixture", StationName: "Test stream", StreamURL: server.URL + "/radio.mp3", Label: "Tray test", StartTime: start.Format("15:04"), EndTime: start.Add(time.Minute).Format("15:04"), Timezone: "UTC", Enabled: true, PreRollSeconds: int(start.Sub(at) / time.Second)}
		err = r.manager.UpsertSchedule(r.manager.Snapshot().Revision, rule)
		r.close()
		if err != nil {
			t.Fatal(err)
		}
		args = append(args, "-background")
	}
	var output bytes.Buffer
	if mode == "play" {
		args = append(args, "-background", "-diagnostics")
	}
	player := exec.CommandContext(ctx, exe, args...)
	if mode == "play" {
		player.Stdout = &output
	}
	player.Stderr = os.Stderr
	if err := player.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { player.Wait(); close(done) }()
	defer func() { cancel(); <-done }()
	pid := uint32(player.Process.Pid)
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, pid)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)
	wait := func(label string, ready func() bool) {
		t.Helper()
		limit := time.Now().Add(12 * time.Second)
		for !ready() {
			select {
			case <-done:
				t.Fatal("player exited during", label, player.ProcessState)
			case <-time.After(100 * time.Millisecond):
			}
			if time.Now().After(limit) {
				t.Fatal("timeout waiting for", label)
			}
		}
	}
	var hwnd, tray uintptr
	title := playerUser32.NewProc("GetWindowTextW")
	enum := windows.NewCallback(func(h, unused uintptr) uintptr {
		var owner uint32
		windows.GetWindowThreadProcessId(windows.HWND(h), &owner)
		if owner == pid {
			var buf [64]uint16
			title.Call(h, uintptr(unsafe.Pointer(&buf[0])), 64)
			switch windows.UTF16ToString(buf[:]) {
			case "Yakker":
				hwnd = h
			case "Yakker tray":
				tray = h
			}
		}
		return 1
	})
	scan := func() { hwnd, tray = 0, 0; windows.EnumWindows(enum, nil) }
	wait("tray", func() bool { scan(); return tray != 0 })
	visible := func() bool {
		scan()
		if hwnd == 0 {
			return false
		}
		v, _, _ := playerUser32.NewProc("IsWindowVisible").Call(hwnd)
		return v != 0
	}
	hidden := func() bool { return !visible() }
	post := func(h, msg, w, l uintptr) {
		t.Helper()
		if r, _, err := playerPost.Call(h, msg, w, l); r == 0 {
			t.Fatal(err)
		}
	}
	if mode == "play" {
		wait("background launch", hidden)
		time.Sleep(time.Second)
		post(tray, 0x111, 3, 0)
		wait("tray play", func() bool { return requests.Load() > 0 })
		time.Sleep(2 * time.Second)
		sampleWindowsPlayer(t, handle, "direct tray playback")
		if visible() || requests.Load() != 1 {
			t.Fatal("tray playback raised window or reconnected")
		}
		post(tray, 0x111, 6, 0)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("tray-only quit timed out")
		}
		var played int64
		for _, line := range strings.Split(output.String(), "\n") {
			var end, cursor, n int64
			if _, err := fmt.Sscanf(line, "frames %d %d %d", &end, &cursor, &n); err == nil {
				played = max(n, played)
			}
		}
		if !player.ProcessState.Success() || played < 3*sampleRate {
			t.Fatal("silent renderer did not advance", player.ProcessState, output.String())
		}
		t.Log("rendered frames", played)
		return
	}
	if scheduled {
		wait("background launch", hidden)
		time.Sleep(time.Second)
		sampleWindowsPlayer(t, handle, "tray idle")
		if requests.Load() != 0 || visible() {
			t.Fatal("expected hidden, idle scheduler")
		}
		wait("scheduled start", func() bool { return requests.Load() > 0 })
	} else {
		wait("visible", visible)
		time.Sleep(time.Second)
		sampleWindowsPlayer(t, handle, "idle")
		post(hwnd, 0x319, hwnd, 14<<16) // APPCOMMAND_MEDIA_PLAY_PAUSE
		wait("focused playback", func() bool { return requests.Load() > 0 })
		sampleWindowsPlayer(t, handle, "playing")
		post(tray, 0x111, 2, 0)
		wait("hide", hidden)
		sampleWindowsPlayer(t, handle, "tray playback")
		if requests.Load() != 1 {
			t.Fatal("playback reconnected during hide")
		}

		post(tray, 0x111, 1, 0)
		wait("restore", visible)
		for range 5 {
			post(tray, 0x111, 2, 0)
			wait("hide again", hidden)
			post(tray, 0x111, 1, 0)
			wait("restore again", visible)
		}
		if requests.Load() != 1 {
			t.Fatal("stream restarted on restore")
		}
		post(hwnd, 0x319, hwnd, 13<<16) // APPCOMMAND_MEDIA_STOP
		time.Sleep(time.Second)
		before := requests.Load()
		post(tray, 0x111, 7, 0) // Record or stop the selected station
		wait("recording", func() bool { return requests.Load() > before })
	}
	folder := filepath.Join(base, "yakker-go", "audio")
	size := func(ext string) int64 {
		files, _ := filepath.Glob(filepath.Join(folder, "*."+ext))
		if len(files) != 1 {
			return 0
		}
		stat, e := os.Stat(files[0])
		if e != nil {
			return 0
		}
		return stat.Size()
	}
	wait("first page", func() bool { return size("partial") > 0 })
	if !scheduled {
		post(hwnd, 0x10, 0, 0)
	} else if visible() {
		t.Fatal("schedule raised window")
	}
	wait("close to tray during capture", hidden)
	first := size("partial")
	sampleWindowsPlayer(t, handle, "tray recording")
	wait("growing hidden recording", func() bool { return size("partial") > first })
	if err := exec.CommandContext(ctx, exe, args...).Run(); err != nil {
		t.Fatal("second launch", err)
	}
	wait("second launch restore", visible)
	time.Sleep(time.Second)
	post(tray, 0x111, 7, 0) // Record or stop the selected station
	wait("final file", func() bool { return size("opus") > first })
	post(tray, 0x111, 6, 0)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("tray quit timed out")
	}
	if !player.ProcessState.Success() {
		t.Fatal(player.ProcessState)
	}

	r, _, err := desktopRecorder(ctx, base, list, list[0])
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	saved := r.manager.Snapshot().Recordings
	if len(saved) != 1 || !saved[0].Playable || saved[0].DurationSeconds < 4 {
		t.Fatal("missing saved audio", saved)
	}
	t.Logf("reopened %.2fs recording (%d bytes)", saved[0].DurationSeconds, saved[0].Bytes)
}
