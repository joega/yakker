package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

//go:embed stations.json
var catalog []byte

type station struct{ ID, Name, StreamURL string }

var watchNotices func(context.Context, *recording.Manager, string) func()
var existingSession func(context.Context, string) (bool, error)
var restoreOwner = func(string) bool { return false }

var childSession func(context.Context, string, []station) bool

// Store the reason and the live edge together. New audio automatically
// expires the notice, including in a GUI attached during a retry.
type streamRetry struct {
	Frame  int64
	Reason string
}

type session struct {
	marks                                []liveMark
	nextMark                             int64
	quick                                quickSaveState
	liveUntil                            time.Time
	liveMessage                          string
	remote                               remotePlayer
	state                                transportState
	generation                           uint64
	reclaimAtFrame                       int64
	managed, serviceDown, desktopPolling bool
	sleepDeadline                        atomic.Int64
	retry                                atomic.Pointer[streamRetry]
	program                              atomic.Pointer[string]
	ctx                                  context.Context
	r                                    *recorder
	l                                    listener
	p                                    *player
	halt                                 func()
	null, paused, muted                  bool
	volume, index                        int
	status                               string
	snapshot                             *recording.Snapshot
	lastRead                             time.Time
	waveform                             bool
	dataDir                              string
	bufferMinutes, recordMinutes         int
	nextBuffer                           int
	liveOnly                             bool
	historyFloor                         int64
}

func (s *session) close() {
	if s.halt != nil {
		s.halt()
	}
	if err := s.l.stop(); err != nil {
		log.Print(err)
	}
	if err := s.r.close(); err != nil {
		log.Print(err)
	}
}

// Stop both the callback and producer before freeing native codec state.
func (s *session) start(live bool) error {
	if s.halt != nil {
		s.halt()
		s.halt = nil
		s.p = nil
	}
	if live && s.nextBuffer != 0 {
		s.bufferMinutes = s.nextBuffer
	}
	s.liveOnly = live && s.bufferMinutes == -1
	s.historyFloor = 0
	duration := engine.Seconds
	if s.liveOnly {
		duration = 15 * 60
	}
	if s.bufferMinutes > 0 {
		duration = s.bufferMinutes * 60
	}
	p, err := engine.New(duration)
	if err != nil {
		return err
	}
	s.p = p
	s.generation++
	s.marks = nil
	s.reclaimAtFrame = 0
	if live && s.desktopPolling && !s.liveOnly {
		s.reclaimAtFrame = int64(duration) * sampleRate
		if os.Getenv("YAKKER_REWIND") != "memory" {
			if dir, e := os.UserCacheDir(); e == nil {
				if e = p.UseDiskHistory(filepath.Join(dir, "yakker")); e != nil {
					log.Printf("using memory for rewind: %v", e)
				}
			}
		}
	}
	p.SetLiveOnly(s.liveOnly)
	if s.waveform {
		p.EnableWaveform()
	}
	p.Volume(s.volume)
	p.Mute(s.muted)
	ctx, cancel := context.WithCancel(s.ctx)
	output := supervisePlayback(ctx, func(out []byte) {
		if deadline := s.sleepDeadline.Load(); deadline > 0 && time.Now().UnixNano() >= deadline {
			clear(out)
			return
		}
		if !s.l.render(out, p.Gain()) {
			p.Render(out)
		}
	}, s.null)
	stop := watchEnvironment(ctx, p.RefreshStream, output.refresh)
	done := make(chan struct{})
	url := s.r.current.StreamURL
	s.program.Store(nil)
	s.retry.Store(nil)
	var title func(string)
	if s.waveform {
		title = func(v string) { s.program.Store(&v) }
	}
	go func() {
		defer close(done)
		if live {
			if err := p.StreamWithTitle(ctx, url, func(err error, d time.Duration) {
				s.program.Store(nil)
				end, _, _ := p.Stats()
				reason := engine.StreamMessage(err)
				s.retry.Store(&streamRetry{Frame: end, Reason: reason})
				log.Printf("reconnecting in %v (%s)", d, reason)
			}, title); err != nil && ctx.Err() == nil {
				log.Print(engine.StreamMessage(err))
			}
		}
	}()
	s.halt = func() { cancel(); stop(); output.close(); <-done; p.Close() }
	s.paused = false
	return nil
}

func (s *session) retryReason(end int64) string {
	if retry := s.retry.Load(); retry != nil && retry.Frame == end {
		return retry.Reason
	}
	return ""
}

// Reuse the live producer so manual recovery keeps the buffer, pause state
// and sleep deadline. Ignore stale requests after audio has already resumed.
func (s *session) retryStream() error {
	if s.remote != nil {
		return s.control("retry")
	}
	if s.head().ID != "" {
		return nil
	}
	if !s.active() {
		return s.toggle()
	}
	end, _, _ := s.stats()
	if s.retryReason(end) != "" {
		s.p.RefreshStream(errors.New("manual retry"))
	}
	return nil
}

func (s *session) tune(i int) error {
	if s.remote != nil {
		return s.control("tune", fmt.Sprint(i))
	}
	if err := s.l.stop(); err != nil {
		return err
	}
	s.index = i
	s.r.current = s.r.stations[i]
	return s.start(true)
}

func (s *session) toggle() error {
	if s.remote != nil {
		return s.control("toggle")
	}
	if h := s.head(); h.ID != "" {
		action := "pause"
		if h.Paused || h.Completed {
			action = "resume"
		}
		_, err := s.l.command([]string{action})
		return err
	}
	if s.p == nil {
		return s.tune(s.index)
	}
	s.paused = !s.paused
	s.p.Pause(s.paused)
	if s.liveOnly && s.paused {
		_, s.historyFloor, _ = s.stats()
		s.liveOnly = false
		s.p.SetLiveOnly(false)
	}
	return nil
}
func (s *session) live() error {
	if s.remote != nil {
		return s.control("live")
	}
	if s.head().ID != "" || s.p == nil {
		return s.tune(s.index)
	}
	s.p.Live()
	if s.bufferMinutes == -1 {
		s.liveOnly = true
		s.marks = nil
		s.p.SetLiveOnly(true)
	}
	s.paused = false
	return nil
}
func (s *session) available(end int64) int64 {
	if s.liveOnly {
		return 0
	}
	if s.bufferMinutes == -1 {
		return min(end-s.historyFloor, 15*60*sampleRate)
	}
	if s.active() {
		if s.remote != nil {
			end = max(0, end-s.state.Floor)
		} else {
			end = max(0, end-s.p.HistoryFloor())
		}
	}
	return min(end, s.capacity())
}
func (s *session) capacity() int64 {
	if s.bufferMinutes > 0 {
		return int64(s.bufferMinutes * 60 * sampleRate)
	}
	return engine.Seconds * sampleRate
}
func (s *session) seek(f float64) error {
	if s.remote != nil {
		return s.control("seek", fmt.Sprint(f))
	}
	f = min(1, max(0, f))
	if h := s.head(); h.ID != "" {
		return s.l.adjust("seek", fmt.Sprint(seconds(h.Length)*f))
	}
	if s.p != nil {
		end, pos, _ := s.stats()
		if !s.liveOnly {
			s.p.SeekFrames(end - pos - int64(float64(s.available(end))*(1-f)))
		}
	}
	return nil
}
func (s *session) gain(v int) {
	if s.remote != nil {
		s.check(s.control("gain", fmt.Sprint(v)))
		return
	}
	s.volume = v
	if s.p != nil {
		s.p.Volume(v)
	}
}
func (s *session) mute() {
	if s.remote != nil {
		s.check(s.control("mute"))
		return
	}
	s.muted = !s.muted
	if s.p != nil {
		s.p.Mute(s.muted)
	}
}

func (s *session) refresh() error {
	state, err := s.l.snapshot()
	s.serviceDown = err != nil
	s.lastRead = time.Now()
	if err == nil {
		s.snapshot = state
	}
	return err
}
func (s *session) record() error {
	if err := s.refresh(); err != nil {
		return err
	}
	for _, r := range s.snapshot.Recordings {
		if r.StationID == s.r.current.ID && r.Status == "recording" {
			return s.change("stop", r.ID)
		}
	}
	minutes := s.recordMinutes
	if minutes == 0 {
		minutes = 60
	}
	return s.change("record", ".", fmt.Sprint(minutes))
}
func (s *session) change(args ...string) error {
	if err := s.r.commandTo(args, io.Discard); err != nil {
		return err
	}
	return s.refresh()
}
func (s *session) schedule(date, start, end string) error {
	return s.change("schedule", "once", ".", date, start, end, s.snapshot.LocalTimezone)
}
func (s *session) play(id string) error {
	if s.remote != nil {
		return s.control("play", id)
	}
	if err := s.l.play(id, false, false); err != nil {
		return err
	}
	return s.start(false)
}
func (s *session) check(err error) {
	if err != nil {
		s.status = err.Error()
	} else {
		s.status = ""
	}
}

type view struct {
	title, detail, play, rec, mute string
	fraction                       float64
	played                         int64
	reconnecting, canSkip          bool
}

func clock(n int64) string { return fmt.Sprintf("%02d:%02d", n/sampleRate/60, n/sampleRate%60) }
func (s *session) read() view {
	if s.liveMessage != "" && time.Now().After(s.liveUntil) {
		if s.status == s.liveMessage {
			s.status = ""
		}
		s.liveMessage = ""
	}
	if !s.desktopPolling && time.Since(s.lastRead) > 3*time.Second {
		if err := s.refresh(); err != nil {
			s.check(err)
		}
		if err := s.l.checkpoint(false); err != nil {
			s.check(err)
		}
	}
	v := view{title: s.r.current.Name, detail: "Ready", play: "Play", rec: "Record 1h", mute: "Mute"}
	if s.muted {
		v.mute = "Unmute"
	}
	if s.recordMinutes > 0 && s.recordMinutes != 60 {
		v.rec = fmt.Sprintf("Rec %dm", s.recordMinutes)
	}
	if s.snapshot.ActiveCount > 0 {
		for _, r := range s.snapshot.Recordings {
			if r.Status == "recording" && r.StationID == s.r.current.ID {
				v.rec = "Stop rec"
				break
			}
		}
	}
	if h := s.head(); h.ID != "" {
		for _, r := range s.l.items {
			if r.ID == h.ID {
				v.title = r.Label
			}
		}
		// Playback can outlive a Library rename, including in a GUI child.
		if s.l.clip {
			for i := range s.snapshot.Clips {
				if c := &s.snapshot.Clips[i]; c.ID == h.ID {
					v.title = c.Title
					break
				}
			}
		}
		v.canSkip = h.Length > 0
		v.detail = "Saved   " + clock(h.Frame) + " / " + clock(h.Length)
		v.fraction = float64(h.Frame) / float64(max(1, h.Length))
		if !h.Paused && !h.Completed {
			v.play = "Pause"
		}
	} else if s.active() {
		end, pos, n := s.stats()
		v.played = n
		reason := s.retryReason(end)
		if !s.paused {
			v.play = "Pause"
		}
		size := s.available(end)
		v.canSkip = size > 0
		v.detail = "Connecting…"
		if s.liveOnly && end > 0 {
			v.detail = "Live only   ·   Pause to start rewind"
			v.fraction = 1
		}
		if size > 0 {
			v.fraction = 1 - float64(end-pos)/float64(size)
			v.detail = clock(size) + " buffered     −" + clock(end-pos) + " from live"
		}
		if reason != "" {
			v.reconnecting = true
			v.detail = reason
		}
	}
	if s.status != "" {
		v.detail = s.status
	}
	return v
}

var widgetClient func(string, bool, string) (bool, error)

func main() {
	service := flag.String("recording-service", "", "run the installed login service for this library")
	server := flag.Bool("recorder", false, "run the background recording service without a window")
	base := flag.String("data", "", "recording data root")
	null := flag.Bool("null", false, "use timed silent audio device")
	url := flag.String("stream", "", "prepend a test stream URL")
	flag.Parse()
	if *bench && (!*null || *url == "" || *base == "") {
		flag.Usage()
		os.Exit(2)
	}
	var list []station
	if err := json.Unmarshal(catalog, &list); err != nil {
		log.Fatal(err)
	}
	if *url != "" {
		list = append([]station{{"fixture", "Test stream", *url}}, list...)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if *base == "" {
		dir, err := recording.DataDirectory("")
		if err != nil {
			log.Fatal(err)
		}
		*base = filepath.Dir(dir)
	}
	abs, err := filepath.Abs(*base)
	if err != nil {
		log.Fatal(err)
	}
	*base = abs
	if widgetClient != nil {
		handled, err := widgetClient(abs, *null, *url)
		if err != nil {
			log.Fatal(err)
		}
		if handled {
			return
		}
	}
	if childSession != nil && childSession(ctx, abs, list) {
		return
	}
	if (*service != "" || *server) && (!librarySupported() || !recording.BackgroundSupported()) {
		log.Fatal(recording.ErrServiceUnsupported)
	}
	if *service != "" {
		sig, stop := shutdownContext(ctx)
		defer stop()
		if err := managedService(sig, *service); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *server {
		sig, stop := shutdownContext(ctx)
		defer stop()
		r, err := openRecorder(sig, *base, list, list[0], true, false)
		if err != nil {
			log.Fatal(err)
		}
		var finish func()
		if watchNotices != nil {
			finish = watchNotices(sig, r.manager, filepath.Join(*base, "yakker-go"))
		}
		err = r.manager.Serve(sig, r.runtimeDir)
		if finish != nil {
			finish()
		}
		if closeErr := r.close(); closeErr != nil {
			log.Fatal(closeErr)
		}
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	if existingSession != nil && !*bench {
		handled, err := existingSession(ctx, filepath.Join(*base, "yakker-go"))
		if err != nil {
			log.Fatal(err)
		}
		if handled {
			return
		}
	}
	r, managed, err := desktopRecorder(ctx, *base, list, list[0])
	if errors.Is(err, recording.ErrRecorderOwned) && restoreOwner(filepath.Join(*base, "yakker-go")) {
		return
	}
	if err != nil {
		log.Fatal(err)
	}
	s := &session{managed: managed, dataDir: filepath.Join(*base, "yakker-go"), ctx: ctx, r: r, volume: 75, null: *null}
	s.l.backend = r.backend
	if err = s.refresh(); err != nil {
		if !managed {
			log.Fatal(err)
		}
		s.snapshot = &recording.Snapshot{}
		s.check(err)
	}
	runUI(s)
}
func ready() { fmt.Fprintln(os.Stderr, "YAKKER_READY") }
