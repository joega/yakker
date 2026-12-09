package tool

import (
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

type acceptanceBackground struct {
	requests atomic.Int32
	service  *exec.Cmd
	id, path string
	size     int64
}

func acceptanceAudio(t *testing.T, requests *atomic.Int32) string {
	t.Helper()
	audio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "audio/wav")
		header := make([]byte, 44)
		copy(header, "RIFF")
		binary.LittleEndian.PutUint32(header[4:], 0x7fffffff)
		copy(header[8:], "WAVEfmt ")
		binary.LittleEndian.PutUint32(header[16:], 16)
		binary.LittleEndian.PutUint16(header[20:], 1)
		binary.LittleEndian.PutUint16(header[22:], 1)
		binary.LittleEndian.PutUint32(header[24:], 48000)
		binary.LittleEndian.PutUint32(header[28:], 96000)
		binary.LittleEndian.PutUint16(header[32:], 2)
		binary.LittleEndian.PutUint16(header[34:], 16)
		copy(header[36:], "data")
		binary.LittleEndian.PutUint32(header[40:], 0x7fffffdb)
		if _, err := w.Write(header); err != nil {
			return
		}
		w.(http.Flusher).Flush()
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		samples := make([]byte, 4800)
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				if _, err := w.Write(samples); err != nil {
					return
				}
				w.(http.Flusher).Flush()
			}
		}
	}))
	t.Cleanup(audio.Close)
	return audio.URL
}

func startAcceptanceBackground(t *testing.T, ctx context.Context, desktop *acceptanceDesktop, data, runtimeDir string) *acceptanceBackground {
	t.Helper()
	capture := &acceptanceBackground{}
	audioURL := acceptanceAudio(t, &capture.requests)
	data = filepath.Join(data, "yakker")
	stable := filepath.Join(data, "background", "yakker-controller")
	binary, err := readRegular(filepath.Join(desktop.target, "yakker-controller"), 32<<20)
	if err != nil {
		t.Fatal(err)
	}
	acceptanceWrite(t, stable, binary, 0700)
	acceptanceWrite(t, filepath.Join(data, "background", "preferences.json"), mustJSON(map[string]any{"enabled": true, "protocol": recording.ServiceProtocol}), 0600)
	start := func() (*exec.Cmd, error) {
		service := exec.CommandContext(ctx, stable, "--recording-service", data)
		service.Env, service.Stderr = desktop.env, desktop.logs
		return service, service.Start()
	}
	service, err := start()
	if err != nil {
		t.Fatal(err)
	}
	capture.service = service
	var serviceMu sync.Mutex
	stop := func() {
		if service != nil {
			_ = service.Process.Signal(syscall.SIGTERM)
			_ = service.Wait()
			service = nil
		}
	}
	t.Cleanup(func() { serviceMu.Lock(); defer serviceMu.Unlock(); stop() })
	desktop.restartRecorder = func() error {
		serviceMu.Lock()
		defer serviceMu.Unlock()
		stop()
		next, err := start()
		if err == nil {
			service = next
		}
		return err
	}
	client := recording.Background{DataDir: data, RuntimeBase: runtimeDir}.Client()
	var snapshot *recording.Snapshot
	waitAcceptanceBackground(t, ctx, func() bool {
		reply, err := client.Request(recording.Request{Action: "snapshot"})
		snapshot = reply.Snapshot
		return err == nil && snapshot != nil && snapshot.Available
	}, "background recorder did not become ready")
	rule := recording.Schedule{StationID: "fixture-capture", StationName: "Local audio", StreamURL: audioURL}
	if _, err := client.Request(recording.Request{Action: "startRecording", Revision: snapshot.Revision, Minutes: 1, Schedule: &rule}); err != nil {
		t.Fatal(err)
	}
	reply, err := client.Request(recording.Request{Action: "snapshot"})
	if err != nil || reply.Snapshot == nil || reply.Snapshot.ActiveCount != 1 {
		t.Fatal("isolated background capture did not start", err)
	}
	for _, row := range reply.Snapshot.Recordings {
		if row.Status == "recording" {
			capture.id, capture.path = row.ID, filepath.Join(row.Folder, row.Filename)
		}
	}
	waitAcceptanceBackground(t, ctx, func() bool {
		info, err := os.Stat(capture.path)
		if err != nil {
			return false
		}
		capture.size = info.Size()
		return capture.size > 100
	}, "background capture wrote no audio")
	return capture
}

func (capture *acceptanceBackground) verify(t *testing.T, ctx context.Context, status map[string]any) {
	t.Helper()
	if status["backgroundRecording"] != "running" || status["activeRecordings"] != float64(1) {
		t.Fatal("restarted widget did not reconnect to the active background capture", status)
	}
	snapshot, _ := status["recordings"].(map[string]any)
	rows, _ := snapshot["recordings"].([]any)
	found := false
	for _, candidate := range rows {
		row, _ := candidate.(map[string]any)
		if row["id"] == capture.id && row["status"] == "recording" {
			found = true
		}
	}
	if !found {
		t.Fatal("restarted widget lost the original capture", capture.id)
	}
	waitAcceptanceBackground(t, ctx, func() bool {
		info, err := os.Stat(capture.path)
		return err == nil && info.Size() > capture.size
	}, "background audio did not grow through widget replacement")
	if count := capture.requests.Load(); count != 1 {
		t.Fatal("background recorder reopened the audio stream", count)
	}
	if err := capture.service.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatal("background service process changed", err)
	}
}

func waitAcceptanceBackground(t *testing.T, ctx context.Context, predicate func() bool, failure string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for !predicate() {
		if updateWait(ctx, 75*time.Millisecond) != nil {
			t.Fatal(failure)
		}
	}
}
