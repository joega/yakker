package main

import (
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// The GUI consumes one coherent playback snapshot per frame. Audio buffers,
// the decoder, the disk ring and saved playback remain with the owner.
type transportState struct {
	Marks                                          []liveMark
	Quick                                          quickSaveState
	LiveFeedback                                   string
	Retry                                          *streamRetry
	Expired                                        bool
	WidgetRevision                                 uint64
	Managed, Active, Paused, Muted, LiveOnly, Clip bool
	Index, Volume, Buffer                          int
	End, Cursor, Played, Floor, History, Deadline  int64
	Program                                        string
	Head                                           engine.Playhead
	Items                                          []recording.Recording
	Peaks                                          []uint16
	Generation                                     uint64
}
type remotePlayer interface {
	recording.Backend
	Control(string, ...string) (transportState, error)
	Freeze(int64, int64, uint64) (*engine.FrozenAudio, error)
	Preview([]int16, bool) error
}

func (s *session) active() bool {
	if s.remote != nil {
		return s.state.Active
	}
	return s.p != nil
}

func (s *session) head() engine.Playhead {
	if s.remote != nil {
		return s.state.Head
	}
	return s.l.deck.Head()
}
func (s *session) historyExpired() bool {
	if s.remote != nil {
		return s.state.Expired
	}
	return s.p != nil && s.p.HistoryExpired()
}
func (s *session) stats() (int64, int64, int64) {
	if s.remote != nil {
		return s.state.End, s.state.Cursor, s.state.Played
	}
	return s.p.Stats()
}
func (s *session) control(name string, args ...string) error {
	st, err := s.remote.Control(name, args...)
	if err != nil {
		return err
	}
	s.managed = st.Managed
	s.generation = st.Generation
	if st.Quick.Serial != s.quick.Serial {
		if s.quick.Busy || st.Quick.Busy || name == "liveAction" {
			s.liveNotice(st.Quick.Message)
		}
		if !st.Quick.Busy {
			s.lastRead = time.Time{}
		}
	}
	s.quick = st.Quick
	if name == "liveAction" && st.LiveFeedback != "" {
		s.liveNotice(st.LiveFeedback)
	}
	s.state = st
	s.l.clip, s.l.items = st.Clip, st.Items
	s.index, s.volume, s.paused, s.muted = st.Index, st.Volume, st.Paused, st.Muted
	if st.Index >= 0 && st.Index < len(s.r.stations) {
		s.r.current = s.r.stations[st.Index]
	}
	s.bufferMinutes, s.liveOnly, s.historyFloor = st.Buffer, st.LiveOnly, st.History
	s.program.Store(&st.Program)
	s.retry.Store(st.Retry)
	s.sleepDeadline.Store(st.Deadline)
	return nil
}
func (s *session) adjust(action, value string) error {
	if s.remote != nil {
		return s.control("adjust", action, value)
	}
	return s.l.adjust(action, value)
}
