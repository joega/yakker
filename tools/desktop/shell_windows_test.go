//go:build gio && !yakker_portable

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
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
	"github.com/joega/yakker/tools/go-player/engine"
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

// Identify only GUI children spawned by this library owner. Phase 5E
// hosts the window itself, so it returns zero children throughout the test.
func windowsGUIChild(t *testing.T, owner uint32, exe string) uint32 {
	t.Helper()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snapshot)
	var proc windows.ProcessEntry32
	proc.Size = uint32(unsafe.Sizeof(proc))
	var gui uint32
	for err = windows.Process32First(snapshot, &proc); err == nil; err = windows.Process32Next(snapshot, &proc) {
		if proc.ParentProcessID == owner && strings.EqualFold(windows.UTF16ToString(proc.ExeFile[:]), filepath.Base(exe)) {
			if gui != 0 {
				t.Fatalf("multiple GUI children of %d: %d and %d", owner, gui, proc.ProcessID)
			}
			gui = proc.ProcessID
		}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		t.Fatal(err)
	}
	return gui
}

// Sum owner and GUI counters, excluding the driver. As with RSS, summing
// working sets counts shared pages in both processes. Also log private bytes.
func sampleWindowsPlayer(t *testing.T, phase string, handles ...windows.Handle) {
	t.Helper()
	cpu := func() uint64 {
		var sum uint64
		for _, process := range handles {
			var a, b, k, u windows.Filetime
			if err := windows.GetProcessTimes(process, &a, &b, &k, &u); err != nil {
				t.Fatal(err)
			}
			sum += (uint64(k.HighDateTime)<<32 | uint64(k.LowDateTime)) + (uint64(u.HighDateTime)<<32 | uint64(u.LowDateTime))
		}
		return sum
	}
	t.Logf("tray_sample=%d", len(handles))
	start := time.Now()
	before := cpu()
	var counters struct {
		Size, Faults                                                                                uint32
		Peak, WorkingSet, PeakPaged, Paged, PeakNonPaged, NonPaged, Pagefile, PeakPagefile, Private uintptr
	}
	counters.Size = uint32(unsafe.Sizeof(counters))
	mem := windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	var total, private uint64
	const samples = 20
	for range samples {
		time.Sleep(200 * time.Millisecond)
		for _, process := range handles {
			ok, _, err := mem.Call(uintptr(process), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size))
			if ok == 0 {
				t.Fatal(err)
			}
			total += uint64(counters.WorkingSet)
			private += uint64(counters.Private)
		}
	}
	load := float64(cpu()-before) / 1e5 / time.Since(start).Seconds()
	t.Logf("%s processes=%d working_set_mib=%.2f private_mib=%.2f cpu_one_core=%.2f%%", phase, len(handles), float64(total)/samples/(1<<20), float64(private)/samples/(1<<20), load)
}

// Run only with a disposable library and local audio. Address the launched
// process's own HWNDs, even if another player is running on the same desktop.
func TestWindowsPlayerShell(t *testing.T)   { runWindowsShell(t, "manual") }
func TestWindowsScheduledTray(t *testing.T) { runWindowsShell(t, "scheduled") }

func TestWindowsTrayOnly(t *testing.T) { runWindowsShell(t, "play") }
func TestWindowsEndurance(t *testing.T) {
	if os.Getenv("YAKKER_WINDOWS_SOAK") == "" {
		t.Skip("set YAKKER_WINDOWS_SOAK to a duration, e.g. 35m")
	}
	runWindowsShell(t, "soak")
}
func runWindowsShell(t *testing.T, mode string) {
	var soak time.Duration
	if mode == "soak" {
		var err error
		soak, err = time.ParseDuration(os.Getenv("YAKKER_WINDOWS_SOAK"))
		if err != nil || soak < time.Minute || soak > 11*time.Hour {
			t.Fatal("expected 1m to 11h")
		}
	}
	scheduled := mode == "scheduled"
	exe := os.Getenv("YAKKER_QA_EXE")
	if exe == "" {
		t.Skip("set YAKKER_QA_EXE to the packaged player")
	}
	audio, err := os.ReadFile(os.Getenv("YAKKER_MP3"))
	if err != nil || len(audio) < 1600 {
		t.Fatal("missing fixture", err)
	}
	blocks, err := splitTone(audio)
	if err != nil {
		t.Fatal(err)
	}
	type sourceStats struct {
		samples, bytes int64
		elapsed        time.Duration
	}
	source := make(chan sourceStats, 1)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := requests.Add(1)
		start := time.Now()
		var stats sourceStats
		if soak > 0 && request == 2 {
			defer func() { stats.elapsed = time.Since(start); source <- stats }()
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		for {
			for _, block := range blocks {
				// The second connection belongs to the recorder. Interrupt playback
				// repeatedly while the independent capture continues.
				if soak > 0 && request != 2 && time.Since(start) >= min(5*time.Minute, soak/3) {
					return
				}
				if _, err := w.Write(block.data); err != nil {
					return
				}
				if err := http.NewResponseController(w).Flush(); err != nil {
					return
				}
				stats.samples += block.samples
				stats.bytes += int64(len(block.data))
				select {
				case <-r.Context().Done():
					return
				case <-time.After(time.Until(start.Add(toneTime(stats.samples)))):
				}
			}
		}
	}))
	defer server.Close()
	base := t.TempDir()
	// Pass the case-specific directory name to the Linux sampler. It matches
	// the -data argument in both Wine processes, independent of Wine's PPID.
	t.Logf("tray_case=%s", filepath.Base(filepath.Dir(base)))
	args := []string{"-data", base, "-null", "-stream", server.URL + "/radio.mp3"}
	ctx, cancel := context.WithTimeout(t.Context(), soak+120*time.Second)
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
	if soak > 0 {
		args = append(args, "-diagnostics")
		r, _, e := desktopRecorder(ctx, base, list, list[0])
		if e != nil {
			t.Fatal(e)
		}
		panel := &panel{session: &session{r: r, dataDir: filepath.Join(base, "yakker-go")}}
		if e = panel.loadPreferences(); e != nil {
			t.Fatal(e)
		}
		panel.Minutes = int(soak.Minutes()) + 3
		if e = panel.savePreferences(); e != nil {
			t.Fatal(e)
		}
		r.close()
	}
	if mode == "play" {
		args = append(args, "-background", "-diagnostics")
	}
	player := exec.CommandContext(ctx, exe, args...)
	if mode == "play" || soak > 0 {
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
	var child, windowPID uint32
	title := playerUser32.NewProc("GetWindowTextW")
	enum := windows.NewCallback(func(h, unused uintptr) uintptr {
		var owner uint32
		windows.GetWindowThreadProcessId(windows.HWND(h), &owner)
		if owner == pid || (child != 0 && owner == child) {
			var buf [64]uint16
			title.Call(h, uintptr(unsafe.Pointer(&buf[0])), 64)
			switch windows.UTF16ToString(buf[:]) {
			case "Yakker":
				hwnd, windowPID = h, owner
			case "Yakker tray":
				if owner == pid {
					tray = h
				}
			}
		}
		return 1
	})
	scan := func() {
		child = windowsGUIChild(t, pid, exe)
		hwnd, tray, windowPID = 0, 0, 0
		if err := windows.EnumWindows(enum, nil); err != nil {
			t.Fatal(err)
		}
	}
	wait("tray", func() bool { scan(); return tray != 0 })
	visible := func() bool {
		scan()
		if hwnd == 0 {
			return false
		}
		v, _, _ := playerUser32.NewProc("IsWindowVisible").Call(hwnd)
		if v != 0 && windowPID == pid && os.Getenv("YAKKER_QA_SPLIT") == "1" {
			t.Fatal("expected a separate GUI process")
		}
		return v != 0
	}
	// A disappearing HWND alone is insufficient. The process must have
	// exited before tray sampling or a subsequent restore request.
	hidden := func() bool { return !visible() && child == 0 }
	sample := func(phase string, wantVisible bool) {
		t.Helper()
		if wantVisible && !visible() || !wantVisible && !hidden() {
			t.Fatalf("unexpected window state before %s, gui=%d", phase, child)
		}
		handles := []windows.Handle{handle}
		guiPID := child
		if guiPID != 0 {
			gui, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, guiPID)
			if err != nil {
				t.Fatal(err)
			}
			defer windows.CloseHandle(gui)
			handles = append(handles, gui)
		}
		sampleWindowsPlayer(t, phase, handles...)
		if visible() != wantVisible || child != guiPID {
			t.Fatalf("window or process changed during %s", phase)
		}
	}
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
		sample("direct tray playback", false)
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
		sample("tray idle", false)
		if requests.Load() != 0 || visible() {
			t.Fatal("expected hidden, idle scheduler")
		}
		wait("scheduled start", func() bool { return requests.Load() > 0 })
	} else {
		wait("visible", visible)
		time.Sleep(time.Second)
		sample("idle", true)
		post(hwnd, 0x319, hwnd, 14<<16) // APPCOMMAND_MEDIA_PLAY_PAUSE
		wait("focused playback", func() bool { return requests.Load() > 0 })
		sample("playing", true)
		post(tray, 0x111, 2, 0)
		wait("hide", hidden)
		sample("tray playback", false)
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
		if os.Getenv("YAKKER_QA_GUI_CRASH") == "1" {
			if child == 0 || windowPID != child {
				t.Fatal("no owned GUI child to terminate")
			}
			// Only the disposable player's GUI may be terminated. Never kill the
			// tray owner or a different instance sharing this desktop.
			gui, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, child)
			if err != nil {
				t.Fatal(err)
			}
			if windowsGUIChild(t, pid, exe) != child {
				windows.CloseHandle(gui)
				t.Fatal("GUI changed before termination")
			}
			err = windows.TerminateProcess(gui, 1)
			windows.CloseHandle(gui)
			if err != nil {
				t.Fatal(err)
			}
			wait("GUI process exit", hidden)
			post(tray, 0x111, 1, 0)
			wait("reopen after GUI crash", visible)
		}
		if requests.Load() != 1 {
			t.Fatal("stream restarted on restore")
		}
		if soak == 0 {
			post(hwnd, 0x319, hwnd, 13<<16)
		} // APPCOMMAND_MEDIA_STOP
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
	sample("tray recording", false)
	wait("growing hidden recording", func() bool { return size("partial") > first })
	if soak > 0 {
		start := time.Now()
		for i := 1; time.Since(start) < soak; i++ {
			until := start.Add(min(soak, time.Duration(i)*time.Minute))
			select {
			case <-done:
				t.Fatal("owner exited during endurance")
			case <-time.After(time.Until(until)):
			}
			current := size("partial")
			if current <= first || !hidden() {
				t.Fatal("capture stalled or unexpected window", current)
			}
			first = current
			t.Logf("elapsed=%s requests=%d recorded_bytes=%d", time.Since(start).Round(time.Second), requests.Load(), current)
			if time.Since(start) >= soak {
				break
			}
			post(tray, 0x111, 1, 0)
			wait("soak restore", visible)
			time.Sleep(time.Second)
			post(hwnd, 0x10, 0, 0)
			wait("soak GUI release", hidden)
			if i%5 == 0 {
				sample("endurance", false)
			}
		}
	}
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
	if soak > 0 {
		select {
		case input := <-source:
			seconds := toneTime(input.samples).Seconds()
			savedSeconds := saved[0].DurationSeconds
			t.Logf("source_wall_s=%.6f source_seconds=%.6f source_bytes=%d saved_seconds=%.6f input_minus_saved_s=%.6f", input.elapsed.Seconds(), seconds, input.bytes, savedSeconds, seconds-savedSeconds)
			// Allow for one in-flight block, MP3 lookahead and the capture
			// window's one-time trim. Neither allowance scales with soak time.
			if math.Abs(seconds-input.elapsed.Seconds()) > 1 || input.elapsed < soak || math.Abs(seconds-savedSeconds) > 1 {
				t.Fatal("fixture drift or recording duration mismatch")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("recorder connection did not close")
		}
		verifySoakAudio(t, saved[0])
		var rendered, received int64
		for _, line := range strings.Split(output.String(), "\n") {
			var end, cursor, n int64
			if _, e := fmt.Sscanf(line, "frames %d %d %d", &end, &cursor, &n); e == nil {
				if n < rendered || n-rendered > 8*sampleRate {
					t.Fatal("frame counter discontinuity", rendered, n)
				}
				rendered, received = n, end
			}
		}
		t.Logf("received=%d rendered=%d requests=%d", received, rendered, requests.Load())
		if requests.Load() < 3 || rendered < int64(soak.Seconds()*sampleRate*.9) || saved[0].DurationSeconds < soak.Seconds()*.9 {
			t.Fatal("insufficient playback, recovery or recording")
		}
	}
	t.Logf("reopened %.2fs recording (%d bytes)", saved[0].DurationSeconds, saved[0].Bytes)
}

// Check the actual Opus granules, then decode the complete recording with
// bounded PCM memory. Library metadata alone cannot establish playable length.
func verifySoakAudio(t *testing.T, item recording.Recording) {
	t.Helper()
	path := filepath.Join(item.Folder, item.Filename)
	probe, err := new(engine.Recorder).Probe(t.Context(), path)
	if err != nil || probe.Bytes != item.Bytes || probe.DurationSeconds != item.DurationSeconds {
		t.Fatalf("saved audio differs from library: probe=%+v err=%v", probe, err)
	}
	frames := int64(math.Round(probe.DurationSeconds * engine.Rate))
	audio, err := engine.OpenSaved(path, frames)
	if err != nil {
		t.Fatal(err)
	}
	defer audio.Close()
	buf := make([]int16, 2*engine.Rate)
	var decoded int64
	for {
		n, err := audio.ReadPCM(buf)
		decoded += int64(n)
		if err == io.EOF {
			break
		}
		if err != nil || n == 0 {
			t.Fatalf("decode stopped at frame %d: %v", decoded, err)
		}
	}
	if decoded != frames {
		t.Fatalf("decoded %d frames, expected %d", decoded, frames)
	}
	t.Logf("decoded_frames=%d verified_bytes=%d", decoded, probe.Bytes)
}
