//go:build gio

package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The owner serializes bar and window actions. The GUI sends the generation
// it displayed so delayed commands cannot affect a newly tuned station.
func (p *panel) liveAction(action string, value int64) error {
	err := p.applyLiveAction(action, value)
	if err != nil {
		p.liveNotice(err.Error())
	}
	return err
}

func (p *panel) applyLiveAction(action string, value int64) error {
	if p.remote != nil {
		return p.control("liveAction", action, strconv.FormatInt(value, 10), strconv.FormatUint(p.generation, 10))
	}
	if !p.active() || p.head().ID != "" {
		return errors.New("Start a live station first")
	}
	end, pos, _ := p.stats()
	first := end - p.available(end)
	if first >= end {
		return errors.New("No rewind audio available")
	}
	marks := p.liveMarks()
	switch action {
	case "quickSave", "saveMark":
		if p.changing {
			return errors.New("Recorder is changing, try again")
		}
		if action == "saveMark" {
			if value <= 0 {
				return errors.New("Choose a live bookmark")
			}
			return p.saveHistory(0, value)
		}
		return p.saveHistory(value, 0)
	case "replay":
		if value != 10 && value != 30 && value != 60 {
			return errors.New("Choose 10, 30 or 60 seconds")
		}
		target := max(first, pos-value*sampleRate)
		if target >= pos {
			return errors.New("Already at the start of the buffer")
		}
		if !p.p.PlayFrom(target) {
			return errors.New("Replay audio expired")
		}
		p.paused = false
		p.liveNotice(fmt.Sprintf("Replaying %s", clock(pos-target)))
	case "markLive":
		if pos < first {
			return errors.New("Audio has expired")
		}
		if slices.ContainsFunc(marks, func(m liveMark) bool { return m.Frame == pos }) {
			return errors.New("Already bookmarked here")
		}
		if len(marks) == maxLiveMarks {
			marks = slices.Delete(marks, 0, 1)
		}
		p.nextMark++
		p.marks = append(marks, liveMark{ID: p.nextMark, Frame: pos})
		p.liveNotice("Live bookmark added")
	case "jumpLive", "removeLive":
		if len(marks) == 0 {
			return errors.New("No live bookmarks in the buffer")
		}
		if action == "jumpLive" && value == 0 {
			value = marks[len(marks)-1].ID
		}
		i := slices.IndexFunc(marks, func(m liveMark) bool { return m.ID == value })
		if i < 0 {
			return errors.New("Live bookmark has expired")
		}
		if action == "removeLive" {
			p.marks = slices.Delete(marks, i, i+1)
			p.liveNotice("Live bookmark removed")
		} else {
			if !p.p.PlayFrom(marks[i].Frame) {
				return errors.New("Live bookmark has expired")
			}
			p.paused = false
			p.liveNotice("Playing from live bookmark")
		}
	default:
		return errors.New("Unknown live action")
	}
	return nil
}

func (p *panel) renameLive(id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 256 || !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return errors.New("Enter a bookmark name of 1–256 bytes")
	}
	if p.remote != nil {
		return p.control("liveAction", "renameLive", strconv.FormatInt(id, 10), strconv.FormatUint(p.generation, 10), name)
	}
	for i, m := range p.liveMarks() {
		if m.ID == id {
			p.marks[i].Name = name
			p.liveNotice("Live bookmark renamed")
			return nil
		}
	}
	return errors.New("Live bookmark has expired")
}

func (p *panel) markFrame(id int64) (int64, error) {
	for _, m := range p.liveMarks() {
		if m.ID == id {
			return m.Frame, nil
		}
	}
	return 0, errors.New("Live bookmark has expired")
}
