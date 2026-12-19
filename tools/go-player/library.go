package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// A preview temporarily takes over output without advancing or flushing the
// show queue. It never changes resume metadata or applies listening speed.
type previewLoop struct {
	mu   sync.Mutex
	pcm  []int16
	next int
	once bool
}

func (p *previewLoop) set(pcm []int16) {
	p.mu.Lock()
	p.pcm = pcm
	p.next = 0
	p.once = false
	p.mu.Unlock()
}
func (p *previewLoop) playOnce(pcm []int16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pcm = pcm
	p.next = 0
	p.once = true
}
func (p *previewLoop) render(out []byte, gain int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.pcm) == 0 {
		return false
	}
	for i := 0; i+1 < len(out); i += 2 {
		binary.LittleEndian.PutUint16(out[i:], uint16(int(p.pcm[p.next])*gain/100))
		p.next++
		if p.next == len(p.pcm) {
			if p.once {
				p.pcm = nil
				clear(out[i+2:])
				break
			}
			p.next = 0
		}
	}
	return true
}
func (l *listener) render(out []byte, gain int) bool {
	return l.preview.render(out, gain) || l.deck.Render(out, gain)
}

func (l *listener) jump(id string, position float64) error {
	return l.change(func(h engine.Playhead) error {
		state, err := l.snapshot()
		if err != nil {
			return err
		}
		parts, _, err := selectedParts(state.Recordings, id, true)
		if err != nil {
			return err
		}
		speed := h.Speed
		if speed == 0 {
			speed = 1
		}
		return l.load(parts, min(frames(position), frames(parts[0].DurationSeconds)-1), speed, false, false)
	})
}

func (l *listener) marks(a []string, h engine.Playhead) error {
	state, err := l.snapshot()
	if err != nil {
		return err
	}
	out := json.NewEncoder(l.output())
	switch a[0] {
	case "bookmark":
		if h.ID == "" || l.clip {
			return errors.New("play a recording to add a bookmark")
		}
		if len(a) < 2 {
			return errors.New("bookmark NAME")
		}
		mark := recording.Bookmark{Name: strings.Join(a[1:], " "), Position: seconds(h.Frame)}
		if _, err = l.backend.Request(recording.Request{Action: "addBookmark", ID: h.ID, Bookmark: &mark}); err != nil {
			return err
		}
		state, err = l.snapshot()
		if err != nil {
			return err
		}
		fallthrough
	case "bookmarks":
		id := h.ID
		if a[0] == "bookmarks" && len(a) > 1 {
			id = a[1]
		}
		for _, r := range state.Recordings {
			if r.ID == id {
				return out.Encode(append([]recording.Bookmark{}, r.Bookmarks...))
			}
		}
		return errors.New("specify a recording ID")
	case "jump", "unmark":
		if len(a) != 2 {
			return errors.New("specify a bookmark ID")
		}
		for _, r := range state.Recordings {
			for _, m := range r.Bookmarks {
				if m.ID != a[1] {
					continue
				}
				if a[0] == "jump" {
					return l.jump(r.ID, m.Position)
				}
				_, err = l.backend.Request(recording.Request{Action: "removeBookmark", Revision: state.Revision, ID: r.ID, Bookmark: &m})
				return err
			}
		}
		return errors.New("bookmark not found")
	}
	return nil
}

func (l *listener) browse(a []string) error {
	s, err := l.snapshot()
	if err != nil {
		return err
	}
	out := json.NewEncoder(l.output())
	switch a[0] {
	case "parts":
		if len(a) != 2 {
			return errors.New("parts SHOW-ID")
		}
		var parts []recording.Recording
		for _, r := range s.Recordings {
			if r.ShowID == a[1] {
				parts = append(parts, r)
			}
		}
		if len(parts) == 0 {
			return errors.New("show not found")
		}
		sortParts(parts)
		return out.Encode(parts)
	case "locate-clip":
		if len(a) < 3 {
			return errors.New("locate-clip CLIP-ID PATH.opus")
		}
		path, err := filepath.Abs(strings.Join(a[2:], " "))
		if err != nil {
			return err
		}
		_, err = l.backend.Request(recording.Request{Action: "locateClip", ID: a[1], Revision: s.Revision, Path: path})
		return err
	case "remove-clip":
		if len(a) != 2 {
			return errors.New("remove-clip CLIP-ID removes the index entry only")
		}
		if l.clip && l.deck.Head().ID == a[1] {
			return errors.New("stop clip playback first")
		}
		_, err = l.backend.Request(recording.Request{Action: "removeClip", ID: a[1], Revision: s.Revision})
		return err
	case "source":
		if len(a) != 2 {
			return errors.New("source CLIP-ID")
		}
		for _, c := range s.Clips {
			if c.ID == a[1] && c.SourceRecordingID != "" {
				return l.jump(c.SourceRecordingID, c.SourceStart)
			}
		}
		return errors.New("clip has no saved source")
	case "clips":
		return out.Encode(append([]recording.Clip{}, s.Clips...))
	case "shows":
		type show struct {
			ID       string  `json:"id"`
			Title    string  `json:"title"`
			Station  string  `json:"station"`
			Parts    int     `json:"parts"`
			Playable int     `json:"playable"`
			Duration float64 `json:"durationSeconds"`
		}
		rows := []show{}
		index := map[string]int{}
		query := strings.ToLower(strings.Join(a[1:], " "))
		for _, r := range s.Recordings {
			i, ok := index[r.ShowID]
			if !ok {
				i = len(rows)
				index[r.ShowID] = i
				rows = append(rows, show{ID: r.ShowID, Title: r.Label, Station: r.StationName})
			}
			rows[i].Parts++
			if r.Playable {
				rows[i].Playable++
				rows[i].Duration += r.DurationSeconds
			}
		}
		rows = slices.DeleteFunc(rows, func(r show) bool { return !strings.Contains(strings.ToLower(r.Title+" "+r.Station), query) })
		return out.Encode(rows)
	}
	return nil
}

func selection(a []string, h engine.Playhead) (start, end int64, path string, err error) {
	switch a[0] {
	case "clip":
		if len(a) < 3 {
			return 0, 0, "", errors.New("clip SECONDS PATH.opus")
		}
		n, err := parseSeconds(a[1])
		if err != nil {
			return 0, 0, "", err
		}
		start, end, path = h.Frame-n, h.Frame, strings.Join(a[2:], " ")
	case "extract", "preview-clip":
		if a[0] == "extract" && len(a) < 4 || a[0] == "preview-clip" && len(a) != 3 {
			return 0, 0, "", errors.New("extract START END PATH.opus or preview-clip START END")
		}
		if start, err = parseSeconds(a[1]); err != nil {
			return
		}
		if end, err = parseSeconds(a[2]); err != nil {
			return
		}
		path = strings.Join(a[3:], " ")
	}
	if start < 0 || end > h.Length || end-start < sampleRate/2 || end-start > 120*sampleRate {
		return 0, 0, "", errors.New("select 0.5 to 120 seconds within this recording part")
	}
	return
}

func (l *listener) extract(a []string, h engine.Playhead) error {
	start, end, path, err := selection(a, h)
	if err != nil {
		return err
	}
	var src string
	var source recording.Clip
	if l.clip {
		reply, e := l.backend.Request(recording.Request{Action: "clipPath", ID: h.ID})
		if e != nil {
			return e
		}
		src = reply.Clip.Path
		source = recording.Clip{StationName: reply.Clip.StationName, SourceRecordingID: reply.Clip.SourceRecordingID, SourceTitle: reply.Clip.SourceTitle, SourceStart: reply.Clip.SourceStart}
	} else {
		src, err = l.path(h.ID, false)
	}
	if err != nil {
		return err
	}
	file, err := engine.OpenSaved(src, h.Length)
	if err != nil {
		return err
	}
	defer file.Close()
	if err = file.SeekFrames(start); err != nil {
		return err
	}
	pcm := make([]int16, 2*(end-start))
	if _, err = file.ReadPCM(pcm); err != nil {
		return err
	}
	if a[0] == "preview-clip" {
		l.preview.set(pcm)
		return nil
	}
	i := slices.IndexFunc(l.items, func(r recording.Recording) bool { return r.ID == h.ID })
	if i < 0 {
		return errors.New("recording changed")
	}
	if !l.clip {
		r := l.items[i]
		source = recording.Clip{SourceRecordingID: r.ID, StationName: r.StationName, SourceTitle: r.Label}
	}
	source.SourceStart += seconds(start)
	return l.export(path, pcm, source)
}

func (l *listener) export(path string, pcm []int16, c recording.Clip) error {
	return l.publishClip(path, int64(len(pcm)/2), c, func(abs string) error { return engine.SaveClip(abs, pcm, sampleRate) })
}
func (l *listener) publishClip(path string, length int64, c recording.Clip, write func(string) error) error {
	if !strings.EqualFold(filepath.Ext(path), ".opus") {
		return errors.New("use an .opus filename")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	c.Title = strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	if strings.TrimSpace(c.Title) == "" || len(c.Title) > 256 {
		return errors.New("choose a clip name between 1 and 256 bytes")
	}
	c.Path, c.DurationSeconds = abs, seconds(length)
	if err = write(abs); err != nil {
		return err
	}
	if _, err = l.backend.Request(recording.Request{Action: "addClip", Clip: &c}); err != nil {
		return fmt.Errorf("saved %s but could not index it: %w", abs, err)
	}
	fmt.Fprintln(l.output(), "Saved", abs)
	return nil
}

func (l *listener) liveClip(p *player, a []string, station string) error {
	n, err := parseSeconds(a[1])
	if err != nil {
		return err
	}
	if n < sampleRate/2 || n > 120*sampleRate {
		return errors.New("choose 0.5 to 120 seconds")
	}
	pcm, err := p.Clip(n)
	if err != nil {
		return err
	}
	return l.export(strings.Join(a[2:], " "), pcm, recording.Clip{StationName: station})
}
