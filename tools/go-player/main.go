package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/joega/yakker/tools/go-player/engine"
)

//go:embed stations.json
var catalog []byte

//go:embed credits.txt
var notices string

var resourceReport = func() string { return "" }

type station struct{ ID, Name, StreamURL string }

func run() (runErr error) {
	library := flag.Bool("library", false, "open saved recordings without connecting to a station")
	server := flag.Bool("recorder", false, "run the standalone scheduler without audio output")
	ctl := flag.Bool("ctl", false, "send a command to the standalone recorder")
	base := flag.String("data-dir", "", "parent directory for the isolated yakker-go library")
	list := flag.Bool("list", false, "list embedded stations")
	null := flag.Bool("null", false, "use a paced virtual audio device for headless tests")
	verify := flag.Duration("verify", 0, "verify playback, rewind by this duration, export two seconds, then return to live")
	clipPath := flag.String("clip-file", "", "new Opus output file for verification")
	credits := flag.Bool("credits", false, "show licenses and dependency notices")
	flag.Parse()
	if *credits {
		fmt.Print(notices)
		return nil
	}
	var stations []station
	if err := json.Unmarshal(catalog, &stations); err != nil {
		return err
	}
	if *list {
		for _, s := range stations {
			fmt.Printf("%-18s %s\n", s.ID, s.Name)
		}
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if *server || *ctl {
		if *server && (*ctl || flag.NArg() != 0) {
			return errors.New("use -recorder alone or -ctl COMMAND")
		}
		r, err := openRecorder(ctx, *base, stations, station{}, *server, *ctl)
		if err != nil {
			return err
		}
		defer func() { runErr = errors.Join(runErr, r.close()) }()
		if *ctl {
			return r.command(flag.Args())
		}
		return r.manager.Serve(ctx, r.runtimeDir)
	}
	if (!*library && flag.NArg() != 1) || (*library && (flag.NArg() != 0 || *verify != 0)) {
		return errors.New("usage: yakker-go [options] STATION-ID|URL (use -list for IDs)")
	}
	if *verify < 0 || *verify > 29*time.Minute || *verify > 0 && *clipPath == "" {
		return errors.New("verification needs a duration up to 29m and -clip-file PATH")
	}
	var selected station
	for _, s := range stations {
		if s.ID == flag.Arg(0) {
			selected = s
			break
		}
	}
	if strings.HasPrefix(flag.Arg(0), "http://") || strings.HasPrefix(flag.Arg(0), "https://") {
		selected = station{"custom", "Custom stream", flag.Arg(0)}
	}
	if !*library && selected.ID == "" {
		return fmt.Errorf("unknown station %q", flag.Arg(0))
	}
	p, err := engine.New(engine.Seconds)
	if err != nil {
		return err
	}
	defer p.Close()
	var listen listener
	output := superviseOutput(ctx, func(out []byte) {
		if !listen.render(out, p.Gain()) {
			p.Render(out)
		}
	}, func(callbacks malgo.DeviceCallbacks) (func(), error) {
		return openOutput(*null, callbacks)
	}, time.Second)
	defer output.close()
	stopWatch := watchEnvironment(ctx, p.RefreshStream, output.refresh)
	defer stopWatch()
	done := make(chan error, 1)
	if !*library {
		stopped := make(chan struct{})
		defer func() { cancel(); <-stopped }()
		go func() {
			defer close(stopped)
			done <- p.Stream(ctx, selected.StreamURL, func(err error, delay time.Duration) {
				fmt.Fprintf(os.Stderr, "Stream interrupted (%v). Reconnecting in %s.\n", err, delay)
			})
		}()
		fmt.Println("Station:", selected.Name)
	}
	if *verify > 0 {
		return verifyPlayback(ctx, p, done, *verify, *clipPath)
	}
	fmt.Println("Commands: pause, resume, back 30, forward 30, volume 75, mute, unmute, live, clip 2 filename.opus, status, quit")
	var recorder *recorder
	if *library || !*null || *base != "" {
		recorder, err = openRecorder(ctx, *base, stations, selected, false, false)
		if err != nil {
			if *library {
				return err
			}
			fmt.Fprintln(os.Stderr, "Recorder unavailable:", err)
		} else {
			defer func() { runErr = errors.Join(runErr, recorder.close()) }()
			listen.backend = recorder.backend
			defer func() { runErr = errors.Join(runErr, listen.stop()) }()
			fmt.Println("Recorder:", recorderCommands)
			fmt.Println("Saved: shows, parts SHOW-ID, play ID, restart ID, seek SECONDS, speed 1.25, stop-playback, bookmark NAME, bookmarks, jump ID, unmark ID, extract START END FILE.opus, preview-clip START END, stop-preview, clips, play-clip ID, source ID")
		}
	}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	input := make(chan string)
	go func() {
		defer close(input)
		scan := bufio.NewScanner(os.Stdin)
		for scan.Scan() {
			select {
			case input <- scan.Text():
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-done:
			return err
		case <-tick.C:
			if err := listen.checkpoint(false); err != nil {
				fmt.Fprintln(os.Stderr, "Saving playback:", err)
			}
		case line, ok := <-input:
			if !ok || strings.TrimSpace(line) == "quit" {
				return nil
			}
			fields := strings.Fields(line)
			if recorder != nil {
				if len(fields) > 0 && fields[0] == "stop-playback" && listen.deck.Head().ID != "" {
					p.Pause(true)
				}
				handled, err := listen.command(fields)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					continue
				}
				if handled {
					continue
				}
			}
			if recorder != nil && len(fields) > 0 && recordingCommand(fields[0]) {
				if err := recorder.command(fields); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
				continue
			}
			if len(fields) > 0 && *library && fields[0] != "volume" && fields[0] != "mute" && fields[0] != "unmute" {
				fmt.Fprintln(os.Stderr, "Library mode: choose a saved recording with play ID")
				continue
			}
			if recorder != nil && len(fields) >= 3 && fields[0] == "clip" {
				if err := listen.liveClip(p, fields, selected.Name); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
				continue
			}
			if err := command(p, line); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}
	}
}
func command(p *player, line string) error {
	s := strings.Fields(line)
	if len(s) == 0 {
		return nil
	}
	switch s[0] {
	case "pause":
		p.Pause(true)
	case "resume":
		p.Pause(false)
	case "live":
		p.Live()
	case "status":
		end, cur, played := p.Stats()
		fmt.Printf("%.1fs buffered, %.1fs behind live, %.1fs rendered%s\n", float64(min(end, engine.Seconds*sampleRate))/sampleRate, float64(end-cur)/sampleRate, float64(played)/sampleRate, resourceReport())
	case "mute", "unmute":
		p.Mute(s[0] == "mute")
	case "volume":
		if len(s) != 2 {
			return errors.New("specify volume 0-100")
		}
		v, err := strconv.Atoi(s[1])
		if err != nil || v < 0 || v > 100 {
			return errors.New("volume must be 0-100")
		}
		p.Volume(v)
	case "back", "forward", "clip":
		if len(s) < 2 {
			return errors.New("specify seconds")
		}
		sec, err := strconv.Atoi(s[1])
		if err != nil || sec < 1 || sec > engine.Seconds {
			return errors.New("seconds must be between 1 and 1800")
		}
		frames := int64(sec * sampleRate)
		if s[0] == "back" {
			n := -p.SeekFrames(-frames)
			fmt.Printf("Rewound %.2fs\n", float64(n)/sampleRate)
			return nil
		}
		if s[0] == "forward" {
			fmt.Printf("Advanced %.2fs\n", float64(p.SeekFrames(frames))/sampleRate)
			return nil
		}
		path := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "clip")), s[1]))
		if path == "" {
			return errors.New("specify an output filename")
		}
		pcm, err := p.Clip(frames)
		if err != nil {
			return err
		}
		if err = engine.SaveClip(path, pcm, sampleRate); err != nil {
			return err
		}
		fmt.Println("Saved", path)
	default:
		return errors.New("unknown command")
	}
	return nil
}
func verifyPlayback(ctx context.Context, p *player, done <-chan error, rewind time.Duration, path string) error {
	target := int64(rewind.Seconds() * sampleRate)
	ctx, cancel := context.WithTimeout(ctx, rewind+50*time.Second)
	defer cancel()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	wait := func(condition func() bool) error {
		for !condition() {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-done:
				if err == nil {
					return io.ErrUnexpectedEOF
				}
				return err
			case <-tick.C:
			}
		}
		return nil
	}
	if err := wait(func() bool { _, cur, _ := p.Stats(); return cur >= target+2*sampleRate+sampleRate/4 }); err != nil {
		return err
	}
	p.Pause(true)
	if n := -p.SeekFrames(-target); n != target {
		return errors.New("rewind distance mismatch")
	}
	pcm, err := p.Clip(2 * sampleRate)
	if err != nil {
		return err
	}
	if err = engine.SaveClip(path, pcm, sampleRate); err != nil {
		return err
	}
	_, start, played := p.Stats()
	p.Pause(false)
	if err = wait(func() bool { _, _, now := p.Stats(); return now >= played+sampleRate/4 }); err != nil {
		return err
	}
	_, cur, _ := p.Stats()
	if cur <= start {
		return errors.New("rewound playhead did not advance")
	}
	p.Live()
	end, cur, played := p.Stats()
	if end-cur > sampleRate {
		return errors.New("did not return to live")
	}
	fmt.Printf("PASS rendered=%.2fs rewind=%s clip=2s behind_live=%.3fs%s\n", float64(played)/sampleRate, rewind, float64(end-cur)/sampleRate, resourceReport())
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
