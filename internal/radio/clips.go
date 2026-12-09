package radio

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joega/yakker/internal/recording"
	"golang.org/x/sys/unix"
)

const (
	clipMinSeconds = 0.5
	clipMaxSeconds = 120
)

type clipSelection struct {
	start, end float64
}

type clipPlayhead struct {
	Serial   int64   `json:"serial"`
	Position float64 `json:"position"`
	First    float64 `json:"first"`
	Last     float64 `json:"last"`
	Error    string  `json:"error,omitempty"`
}

type clipWaveform struct {
	Serial int64   `json:"serial"`
	First  float64 `json:"first"`
	Last   float64 `json:"last"`
	Peaks  []int   `json:"peaks,omitempty"`
	Error  string  `json:"error,omitempty"`
}

func (r *controller) clipBounds(data map[string]json.RawMessage) (first, last float64, err error) {
	var source int64
	if err := decodeRecordingField(data, "source", &source); err != nil {
		return 0, 0, err
	}
	if r.player == nil || r.player.conn == nil || source == 0 || source != r.state.ClipSource {
		return 0, 0, errors.New("The audio source changed. Open Clip again.")
	}
	if r.state.PlaybackKind == "recording" && r.state.Duration > 0 {
		return 0, r.state.Duration, nil
	}
	r.player.cacheMu.Lock()
	cache := r.player.cache
	r.player.cacheMu.Unlock()
	if r.state.DVR && cache.valid {
		return r.retainedStart(cache), cache.end, nil
	}
	return 0, 0, errors.New("Buffered audio is unavailable. Try again when playback is ready.")
}

func (r *controller) clipRange(data map[string]json.RawMessage) (clipSelection, error) {
	var selection clipSelection
	first, last, err := r.clipBounds(data)
	if err != nil {
		return selection, err
	}
	if err := decodeRecordingField(data, "start", &selection.start); err != nil {
		return selection, err
	}
	if err := decodeRecordingField(data, "end", &selection.end); err != nil {
		return selection, err
	}
	start, end := selection.start, selection.end
	if end-start < clipMinSeconds-1e-9 || end-start > clipMaxSeconds+1e-9 {
		return selection, errors.New("Choose between half a second and two minutes of audio.")
	}
	if start < first || end > last {
		if r.state.PlaybackKind == "recording" {
			return selection, errors.New("The clip is outside the recording.")
		}
		return selection, errors.New("This audio is no longer in the rewind buffer. Choose a new range.")
	}
	return selection, nil
}

func (r *controller) previewClip(data map[string]json.RawMessage) error {
	selection, err := r.clipRange(data)
	if err != nil {
		return err
	}
	if r.state.ClipPreview {
		if err := r.stopClipPreview(false); err != nil {
			return err
		}
	}
	// Enabling the loop after pausing avoids inheriting the old playback
	// position between the two property writes and the queued seek.
	if err := r.setPaused(true); err != nil {
		return err
	}
	r.clipPreviewStart = selection.start
	r.state.ClipPreview = true
	for _, command := range [][]any{
		{"set_property", "ab-loop-a", selection.start},
		{"set_property", "ab-loop-b", selection.end},
	} {
		if err := r.ipc(command); err != nil {
			_ = r.stopClipPreview(false)
			return err
		}
	}
	if err := r.seekPlayback(selection.start); err != nil {
		_ = r.stopClipPreview(false)
		return err
	}
	if err := r.setPaused(false); err != nil {
		_ = r.stopClipPreview(false)
		return err
	}
	return nil
}

func (r *controller) stopClipPreview(pause bool) error {
	if !r.state.ClipPreview {
		return nil
	}
	r.state.ClipPreview = false
	var err error
	if r.clipEdgeTicker == nil {
		err = errors.Join(r.ipc([]any{"set_property", "ab-loop-a", "no"}), r.ipc([]any{"set_property", "ab-loop-b", "no"}))
	}
	r.clearClipEdge()
	if pause {
		err = errors.Join(err, r.setPaused(true))
	}
	return err
}

func (r *controller) clipAround(data map[string]json.RawMessage, radius float64) (clipSelection, error) {
	first, last, err := r.clipBounds(data)
	if err != nil {
		return clipSelection{}, err
	}
	var at float64
	if err := decodeRecordingField(data, "position", &at); err != nil {
		return clipSelection{}, err
	}
	if at < first || at > last {
		return clipSelection{}, errors.New("This marker is outside the available audio.")
	}
	return clipSelection{start: max(first, at-radius), end: min(last, at+radius)}, nil
}

func (r *controller) previewClipEdge(data map[string]json.RawMessage) error {
	selection, err := r.clipAround(data, 2)
	if err != nil {
		return err
	}
	// Leave a small gap before EOF, where mpv would stop the recording.
	if r.state.PlaybackKind == "recording" {
		selection.end = min(selection.end, r.state.Duration-.15)
	}
	if selection.end-selection.start < .25 {
		return errors.New("There is too little audio around this marker to preview it.")
	}
	if err := r.stopClipPreview(false); err != nil {
		return err
	}
	if err := r.seekPlayback(selection.start); err != nil {
		return err
	}
	if err := r.setPaused(false); err != nil {
		return err
	}
	r.clipPreviewStart = selection.start
	r.clipEdgeEnd = selection.end
	r.clipEdgeDeadline = time.Now().Add(12 * time.Second)
	r.clipEdgeTicker = time.NewTicker(40 * time.Millisecond)
	r.state.ClipPreview, r.state.ClipEdgePreview = true, true
	return nil
}

func (r *controller) clearClipEdge() {
	if r.clipEdgeTicker != nil {
		r.clipEdgeTicker.Stop()
		r.clipEdgeTicker = nil
	}
	r.clipEdgeStarted, r.state.ClipEdgePreview = false, false
}

func (r *controller) updateClipEdge() {
	position := r.currentPosition()
	if !r.clipEdgeStarted && position >= r.clipPreviewStart-.1 && position < r.clipEdgeEnd-.1 {
		r.clipEdgeStarted = true
	}
	if r.state.Paused || (r.clipEdgeStarted && position >= r.clipEdgeEnd-.06) || time.Now().After(r.clipEdgeDeadline) {
		_ = r.stopClipPreview(true)
		_ = r.publish()
	}
}

func (r *controller) saveClip(ctx context.Context, data map[string]json.RawMessage) error {
	selection, err := r.clipRange(data)
	if err != nil {
		return err
	}
	var path string
	if err := decodeRecordingField(data, "path", &path); err != nil {
		return err
	}
	if !filepath.IsAbs(path) || len(path) > 4096 || strings.ContainsRune(path, 0) || !strings.EqualFold(filepath.Ext(path), ".opus") {
		return errors.New("Choose a local .opus filename.")
	}
	path = filepath.Clean(path)
	if _, err := os.Lstat(path); err == nil {
		return errors.New("A file with that name already exists. Choose a new filename.")
	} else if !os.IsNotExist(err) {
		return errors.New("Could not access the selected clip destination.")
	}
	encoder, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New("Install FFmpeg with libopus to save clips.")
	}

	audio, err := r.openClipAudio()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	r.clipCancel = cancel
	result := make(chan error, 1)
	r.clipResult = result
	r.state.ClipBusy = true
	if r.recorder != nil {
		clip := r.savedClipInfo(path, selection)
		r.pendingClip = &clip
	}
	go func() {
		defer cancel()
		result <- r.writeClip(ctx, encoder, path, selection, audio)
	}()
	return nil
}

func (r *controller) savedClipInfo(path string, selection clipSelection) recording.Clip {
	title := strings.TrimSpace(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	if title == "" {
		title = "Clip"
	}
	clip := recording.Clip{Path: path, Title: title, DurationSeconds: selection.end - selection.start, SourceStart: max(0, selection.start)}
	if r.playingClip != nil {
		original := r.playingClip
		clip.StationName, clip.SourceRecordingID, clip.SourceTitle = original.StationName, original.SourceRecordingID, original.SourceTitle
		clip.SourceStart += original.SourceStart
	} else if r.state.PlaybackKind == "recording" {
		clip.SourceRecordingID, clip.SourceTitle = r.state.RecordingID, r.state.RecordingTitle
		if r.state.Recordings != nil {
			for _, rec := range r.state.Recordings.Recordings {
				if rec.ID == clip.SourceRecordingID {
					clip.StationName = rec.StationName
					break
				}
			}
		}
	} else {
		clip.StationName, _ = r.state.Station["name"].(string)
	}
	return clip
}

type clipAudio struct {
	file *os.File
	conn net.Conn
}

func (r *controller) openClipAudio() (clipAudio, error) {
	if r.state.PlaybackKind != "recording" {
		// Connect while the event loop still owns the selected player.
		conn, err := net.DialTimeout("unix", r.socket, 250*time.Millisecond)
		if err != nil {
			return clipAudio{}, errors.New("The rewind player is no longer available.")
		}
		return clipAudio{conn: conn}, nil
	}
	if r.playingClip != nil {
		file, err := openLibraryClip(*r.playingClip)
		return clipAudio{file: file}, err
	}
	fd, err := unix.Open(r.recordingPath, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return clipAudio{}, errors.New("The recording file is no longer available.")
	}
	file := os.NewFile(uintptr(fd), r.recordingPath)
	if stat, err := file.Stat(); err != nil || !stat.Mode().IsRegular() {
		_ = file.Close()
		return clipAudio{}, errors.New("The recording file is no longer available.")
	}
	return clipAudio{file: file}, nil
}

func (r *controller) withClipAudio(ctx context.Context, audio clipAudio, selection clipSelection, use func(input string, offset float64, files []*os.File) error) error {
	if audio.file != nil {
		defer audio.file.Close()
		return use("/proc/self/fd/3", selection.start, []*os.File{audio.file})
	}
	defer audio.conn.Close()
	dir, err := os.MkdirTemp(filepath.Dir(r.socket), "clip-")
	if err != nil {
		return errors.New("Could not reserve temporary space for the clip.")
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, "audio.mkv")
	// mpv allows a single cache dump at a time. Audio decoding can overlap.
	r.clipDumpMu.Lock()
	err = ctx.Err()
	if err == nil {
		err = dumpClip(ctx, audio.conn, selection, input)
	}
	r.clipDumpMu.Unlock()
	if err != nil {
		return err
	}
	return use(input, 0, nil)
}

func dumpClip(ctx context.Context, conn net.Conn, selection clipSelection, path string) error {
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := json.NewEncoder(conn).Encode(map[string]any{
		"command": []any{"dump-cache", selection.start, selection.end, path}, "request_id": 1,
	}); err != nil {
		return errors.New("The rewind player disconnected while saving the clip.")
	}
	var reply struct {
		ID    int    `json:"request_id"`
		Error string `json:"error"`
	}
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		reply.ID = 0
		if json.Unmarshal(scanner.Bytes(), &reply) != nil || reply.ID != 1 {
			continue
		}
		if reply.Error == "success" {
			return nil
		}
		return errors.New("mpv could not export that part of the rewind buffer.")
	}
	return errors.New("The rewind player stopped responding while saving the clip.")
}

func clipSeconds(value float64) string { return strconv.FormatFloat(value, 'f', 6, 64) }

func (r *controller) writeClip(ctx context.Context, ffmpeg, path string, selection clipSelection, audio clipAudio) error {
	return r.withClipAudio(ctx, audio, selection, func(input string, offset float64, files []*os.File) error {
		return encodeClip(ctx, ffmpeg, path, selection.end-selection.start, input, offset, files)
	})
}

func encodeClip(ctx context.Context, ffmpeg, path string, duration float64, input string, offset float64, files []*os.File) error {
	output, err := os.CreateTemp(filepath.Dir(path), ".yakker-clip-")
	if err != nil {
		return errors.New("Could not write to the selected clip folder.")
	}
	defer os.Remove(output.Name())
	if err := output.Close(); err != nil {
		return errors.New("Could not prepare the clip file.")
	}
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-xerror",
		"-protocol_whitelist", "file,pipe", "-ss", clipSeconds(offset), "-i", input, "-t", clipSeconds(duration),
		"-map", "0:a:0", "-map_metadata", "-1", "-c:a", "libopus", "-b:a", "64k", "-f", "opus", "-y", output.Name())
	cmd.ExtraFiles = files
	if err := cmd.Run(); err != nil {
		return errors.New("Could not encode this clip. Check that FFmpeg supports libopus and try again.")
	}
	probe, err := recording.ProbeRecording(ctx, "ffprobe", output.Name())
	if err != nil || probe.DurationSeconds < duration-.2 || probe.DurationSeconds <= 0 {
		return errors.New("The full selection could not be saved. Try a range with more audio on either side.")
	}
	if err := ctx.Err(); err != nil {
		return errors.New("Clip export timed out.")
	}
	if err := unix.Renameat2(unix.AT_FDCWD, output.Name(), unix.AT_FDCWD, path, unix.RENAME_NOREPLACE); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("A file with that name already exists. Choose a new filename.")
		}
		return errors.New("Could not save the clip in the selected folder.")
	}
	return nil
}

func (r *controller) startClipWaveform(ctx context.Context, data map[string]json.RawMessage) error {
	selection, err := r.clipAround(data, 4)
	if err != nil {
		return err
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New("Install FFmpeg to see the waveform.")
	}
	audio, err := r.openClipAudio()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	result := make(chan clipWaveform, 1)
	wave := clipWaveform{Serial: r.state.Serial, First: selection.start, Last: selection.end}
	r.clipWaveCancel, r.clipWaveResult = cancel, result
	r.state.ClipWaveBusy = true
	go func() {
		defer cancel()
		err := r.withClipAudio(ctx, audio, selection, func(input string, offset float64, files []*os.File) error {
			peaks, err := readClipPeaks(ctx, ffmpeg, input, offset, wave.Last-wave.First, files)
			wave.Peaks = peaks
			return err
		})
		if err != nil {
			wave.Error = head(err.Error(), 240)
		}
		result <- wave
	}()
	return nil
}

func readClipPeaks(ctx context.Context, ffmpeg, input string, offset, duration float64, files []*os.File) ([]int, error) {
	const rate, bins = 8000, 160
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-protocol_whitelist", "file,pipe",
		"-ss", clipSeconds(offset), "-i", input, "-t", clipSeconds(duration),
		"-map", "0:a:0", "-ac", "1", "-ar", strconv.Itoa(rate), "-f", "s16le", "-")
	cmd.ExtraFiles = files
	pcm, err := cmd.Output()
	if err != nil || len(pcm) < 2 {
		return nil, errors.New("The waveform could not be read for this marker.")
	}
	peaks := make([]int, bins)
	samples := max(1, int(math.Round(duration*rate)))
	for i := 0; i < min(samples, len(pcm)/2); i++ {
		value := int(int16(binary.LittleEndian.Uint16(pcm[2*i:])))
		bin := i * bins / samples
		peaks[bin] = max(peaks[bin], value, -value)
	}
	return peaks, nil
}

func (r *controller) finishClip(err error) {
	r.clipResult, r.clipCancel = nil, nil
	clip := r.pendingClip
	r.pendingClip = nil
	r.state.ClipBusy = false
	if err != nil {
		r.state.ClipError = head(err.Error(), 240)
		return
	}
	r.state.ClipSaved = true
	if clip != nil {
		if err := r.recordingRequest(recording.Request{Action: "addClip", Clip: clip}); err != nil {
			r.state.ClipError = head("Audio was saved, but the clip could not be added to Library. "+err.Error(), 240)
		} else {
			r.state.ClipInLibrary = true
		}
		r.refreshRecordings()
	}
}

func (r *controller) clipCommand(ctx context.Context, action string, data map[string]json.RawMessage) {
	switch action {
	case "previewClip":
		r.state.ClipPreviewError = ""
		if err := r.previewClip(data); err != nil {
			r.state.ClipPreviewError = head(err.Error(), 240)
		}
	case "previewClipEdge":
		r.state.ClipPreviewError = ""
		if err := r.previewClipEdge(data); err != nil {
			r.state.ClipPreviewError = head(err.Error(), 240)
		}
	case "clipPlayhead":
		first, last, err := r.clipBounds(data)
		anchor := clipPlayhead{Serial: r.state.Serial, First: first, Last: last}
		if err != nil {
			anchor.Error = head(err.Error(), 240)
		} else {
			seek := r.player.seekTarget.Load()
			position := r.currentPosition()
			if seek != nil && time.Now().Before(seek.expires) {
				position = seek.position
			}
			anchor.Position = max(first, min(last, position))
		}
		r.state.ClipPlayhead = &anchor
	case "clipWaveform":
		if r.clipWaveResult != nil {
			return
		}
		if err := r.startClipWaveform(ctx, data); err != nil {
			r.state.ClipWaveform = &clipWaveform{Serial: r.state.Serial, Error: head(err.Error(), 240)}
		}
	case "stopClipPreview":
		_ = r.stopClipPreview(true)
	case "saveClip":
		if r.state.ClipBusy {
			return
		}
		r.state.ClipSaveSerial = r.state.Serial
		r.state.ClipError, r.state.ClipSaved, r.state.ClipInLibrary = "", false, false
		if err := r.saveClip(ctx, data); err != nil {
			r.state.ClipError = head(err.Error(), 240)
		}
	}
}
