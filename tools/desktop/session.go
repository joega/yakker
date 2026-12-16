package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

//go:embed stations.json
var catalog []byte

type station struct{ ID, Name, StreamURL string }

type session struct {
	ctx                 context.Context
	r                   *recorder
	l                   listener
	p                   *player
	halt                func()
	null, paused, muted bool
	volume, index       int
	status              string
	snapshot            *recording.Snapshot
	lastRead            time.Time
	waveform            bool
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
	p, err := engine.New(engine.Seconds)
	if err != nil {
		return err
	}
	s.p = p
	if s.waveform {
		p.EnableWaveform()
	}
	p.Volume(s.volume)
	p.Mute(s.muted)
	ctx, cancel := context.WithCancel(s.ctx)
	output := superviseOutput(ctx, func(out []byte) {
		if !s.l.render(out, p.Gain()) {
			p.Render(out)
		}
	}, func(cb malgo.DeviceCallbacks) (func(), error) { return openOutput(s.null, cb) }, time.Second)
	stop := watchEnvironment(ctx, p.RefreshStream, output.refresh)
	done := make(chan struct{})
	url := s.r.current.StreamURL
	go func() {
		defer close(done)
		if live {
			if err := p.Stream(ctx, url, func(err error, d time.Duration) { log.Printf("reconnecting in %v: %v", d, err) }); err != nil && ctx.Err() == nil {
				log.Print(err)
			}
		}
	}()
	s.halt = func() { cancel(); stop(); output.close(); <-done; p.Close() }
	s.paused = false
	return nil
}

func (s *session) tune(i int) error {
	if err := s.l.stop(); err != nil {
		return err
	}
	s.index = i
	s.r.current = s.r.stations[i]
	return s.start(true)
}

func (s *session) toggle() error {
	if h := s.l.deck.Head(); h.ID != "" {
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
	return nil
}
func (s *session) live() error {
	if s.l.deck.Head().ID != "" || s.p == nil {
		return s.tune(s.index)
	}
	s.p.Live()
	s.paused = false
	return nil
}
func (s *session) seek(f float64) error {
	f = min(1, max(0, f))
	if h := s.l.deck.Head(); h.ID != "" {
		return s.l.adjust("seek", fmt.Sprint(seconds(h.Length)*f))
	}
	if s.p != nil {
		end, pos, _ := s.p.Stats()
		s.p.SeekFrames(end - pos - int64(float64(min(end, engine.Seconds*sampleRate))*(1-f)))
	}
	return nil
}
func (s *session) gain(v int) {
	s.volume = v
	if s.p != nil {
		s.p.Volume(v)
	}
}
func (s *session) mute() {
	s.muted = !s.muted
	if s.p != nil {
		s.p.Mute(s.muted)
	}
}

func (s *session) refresh() error {
	state, err := s.l.snapshot()
	if err == nil {
		s.snapshot = state
		s.lastRead = time.Now()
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
	return s.change("record", ".", "60")
}
func (s *session) change(args ...string) error {
	if err := s.r.command(args); err != nil {
		return err
	}
	return s.refresh()
}
func (s *session) schedule(date, start, end string) error {
	return s.change("schedule", "once", ".", date, start, end, s.snapshot.LocalTimezone)
}
func (s *session) play(id string) error {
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
}

func clock(n int64) string { return fmt.Sprintf("%02d:%02d", n/sampleRate/60, n/sampleRate%60) }
func (s *session) read() view {
	if time.Since(s.lastRead) > 3*time.Second {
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
	for _, r := range s.snapshot.Recordings {
		if r.Status == "recording" && r.StationID == s.r.current.ID {
			v.rec = "Stop rec"
		}
	}
	if h := s.l.deck.Head(); h.ID != "" {
		for _, r := range s.l.items {
			if r.ID == h.ID {
				v.title = r.Label
			}
		}
		v.detail = "Saved   " + clock(h.Frame) + " / " + clock(h.Length)
		v.fraction = float64(h.Frame) / float64(max(1, h.Length))
		if !h.Paused && !h.Completed {
			v.play = "Pause"
		}
	} else if s.p != nil {
		end, pos, n := s.p.Stats()
		v.played = n
		if !s.paused {
			v.play = "Pause"
		}
		size := min(end, engine.Seconds*sampleRate)
		v.detail = "Connecting…"
		if size > 0 {
			v.fraction = 1 - float64(end-pos)/float64(size)
			v.detail = clock(size) + " buffered     −" + clock(end-pos) + " from live"
		}
	}
	if s.status != "" {
		v.detail = s.status
	}
	return v
}

func main() {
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
	r, err := openRecorder(ctx, *base, list, list[0], false, false)
	if err != nil {
		log.Fatal(err)
	}
	s := &session{ctx: ctx, r: r, volume: 75, null: *null}
	s.l.backend = r.backend
	if err = s.refresh(); err != nil {
		log.Fatal(err)
	}
	runUI(s)
}
func ready() { fmt.Fprintln(os.Stderr, "YAKKER_READY") }
