//go:build gio

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/joega/yakker/internal/recording"
)

func (p *panel) quickSaveStatus(busy, failed bool, message string) {
	p.quick = quickSaveState{Serial: p.quick.Serial + 1, Busy: busy, Failed: failed, Message: message}
	p.liveNotice(message)
}

// Only the playback owner accepts this action. Both the widget and the GUI
// use its playhead and configured folder, never a caller-supplied file path.
func (p *panel) quickSave() error {
	if p.quick.Busy {
		return errors.New("a clip is already being saved")
	}
	if p.p == nil || p.head().ID != "" {
		return errors.New("start live radio to quick save")
	}
	if p.playbackOnly() || p.changing || p.r == nil || p.l.backend == nil {
		return errors.New("clip library unavailable")
	}
	end, cursor, _ := p.stats()
	start := max(end-p.available(end), cursor-30*sampleRate)
	if cursor-start < sampleRate/2 {
		return errors.New("quick save needs at least half a second of rewind before the playhead")
	}

	// Pin this exact selection before a retune can release the disk ring.
	// The costly decode, encode, file sync and indexing all run off the UI loop.
	audio, err := p.p.Freeze(start, cursor)
	if err != nil {
		return err
	}
	c := cutEditor{ctx: p.ctx, audio: audio}
	l := listener{backend: p.l.backend}
	source := recording.Clip{StationName: p.r.current.Name}
	name := time.Now().Format("Yakker-20060102-150405.000000000.opus")
	result := refreshResult{owner: p.r, before: p.lastRead}
	p.quickSaveStatus(true, false, "Saving clip…")
	return p.cutWork(func() error {
		// A split tray owner may not poll the library while its window is
		// closed. Resolve the current folder after any change in the GUI.
		state, err := l.snapshot()
		if err != nil {
			return err
		}
		folder := state.Settings.Folder
		if !filepath.IsAbs(folder) {
			return errors.New("choose a recording folder in Settings")
		}
		if err := c.export(&l, folder, filepath.Join(folder, name), source, 0, audio.Frames()); err != nil {
			return err
		}
		result.state, result.err = l.snapshot()
		return nil
	}, func(err error) {
		if err != nil {
			// The backend distinguishes export errors from a successful
			// write followed by an indexing failure. Keep that distinction.
			p.quickSaveStatus(false, true, err.Error())
			return
		}
		p.applyRefresh(result)
		if result.err != nil {
			p.quickSaveStatus(false, true, "Clip saved, but the library could not refresh")
			return
		}
		p.quickSaveStatus(false, false, fmt.Sprintf("Saved %.1f s to Clips", seconds(audio.Frames())))
	})
}
