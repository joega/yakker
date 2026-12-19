//go:build gio

package main

import (
	"errors"
	"fmt"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// A timed prefix ends at the live edge, even if playback is paused or
// rewound. A bookmark is exact and must never silently slide forward.
func (p *panel) startRetro(q recording.Request, duration, markID int64) (recording.Reply, error) {
	var reply recording.Reply
	if p.remote != nil {
		q.Action, q.Generation, q.RetroSeconds, q.MarkID = "startRetro", p.generation, duration, markID
		return p.remote.Request(q)
	}
	if p.changing || p.p == nil || p.head().ID != "" || p.r == nil || q.Schedule == nil || q.Schedule.StationID != p.r.current.ID {
		return reply, errors.New("Choose the live station to include rewind")
	}
	station, err := p.r.station(".")
	if err != nil {
		return reply, err
	}
	station.Label = q.Schedule.Label
	q.Schedule, q.Action = &station, "startRecording"
	end, _, _ := p.stats()
	available := p.available(end)
	if available <= 0 {
		return reply, errors.New("No rewind audio available")
	}
	var audio *engine.LiveCapture
	switch {
	case markID > 0 && duration == 0:
		frame, e := p.markFrame(markID)
		if e != nil {
			return reply, e
		}
		audio, err = p.p.Subscribe(frame)
	case markID == 0 && (duration == -1 || duration == 300 || duration == 600 || duration == 900):
		if duration > 0 {
			available = min(available, duration*sampleRate)
		}
		audio, err = p.p.SubscribeAll(end - available)
	default:
		return reply, errors.New("Choose a rewind duration or live bookmark")
	}
	if err != nil {
		return reply, err
	}
	input := &recording.BufferedCapture{Source: audio, Frames: audio.End - audio.Start}
	for _, mark := range p.liveMarks() {
		if mark.Frame < audio.Start || mark.Frame > audio.End {
			continue
		}
		name := mark.Name
		if name == "" {
			name = fmt.Sprintf("Live bookmark %d", mark.ID)
		}
		input.Bookmarks = append(input.Bookmarks, recording.Bookmark{Name: name, Position: seconds(mark.Frame - audio.Start)})
	}
	if p.r.manager != nil {
		err = p.r.manager.StartBuffered(q, input)
	} else if b, ok := p.r.backend.(interface {
		StartBuffered(recording.Request, *recording.BufferedCapture) error
	}); ok {
		err = b.StartBuffered(q, input)
	} else {
		err = errors.New("Recorder does not support rewind")
	}
	if err != nil {
		audio.Close()
		return reply, err
	}
	p.liveNotice(fmt.Sprintf("Recording with %s of rewind", clock(input.Frames)))
	return reply, nil
}
