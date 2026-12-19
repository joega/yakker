//go:build gio

package main

import (
	"errors"
	"fmt"
	"os"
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
func (p *panel) quickSave() error { return p.saveHistory(0, 0) }
func (p *panel) saveHistory(duration, markID int64) error {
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
	start := end - p.available(end)
	if markID != 0 {
		frame, err := p.markFrame(markID)
		if err != nil {
			return err
		}
		start = frame
	} else {
		if duration == 0 {
			duration = int64(p.quickSeconds())
		}
		if duration < -1 || duration > 1800 {
			return errors.New("Choose 1–1800 seconds or all rewind")
		}
		if duration > 0 {
			start = max(start, cursor-duration*sampleRate)
		}
	}
	if cursor-start < sampleRate/2 {
		return errors.New("quick save needs at least half a second of rewind before the playhead")
	}

	// Pin this exact selection before a retune can release the disk ring.
	// The costly decode, encode, file sync and indexing all run off the UI loop.
	audio, err := p.p.SubscribeRange(start, cursor)
	if err != nil {
		return err
	}
	ctx := p.ctx
	l := listener{backend: p.l.backend}
	source := recording.Clip{StationName: p.r.current.Name}
	name := time.Now().Format("Yakker-20060102-150405.000000000.opus")
	result := refreshResult{owner: p.r, before: p.lastRead}
	p.quickSaveStatus(true, false, "Saving clip…")
	return p.cutWork(func() error {
		// A split tray owner may not poll the library while its window is
		// closed. Resolve the current folder after any change in the GUI.
		defer audio.Close()
		state, err := l.snapshot()
		if err != nil {
			return err
		}
		folder := state.Settings.Folder
		if !filepath.IsAbs(folder) {
			return errors.New("choose a recording folder in Settings")
		}
		if err := os.MkdirAll(folder, 0700); err != nil {
			return err
		}
		if err := l.publishClip(filepath.Join(folder, name), cursor-start, source, func(path string) error { return audio.Export(ctx, path) }); err != nil {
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
		p.quickSaveStatus(false, false, fmt.Sprintf("Saved %.1f s to Clips", seconds(cursor-start)))
	})
}
