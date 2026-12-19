package main

import (
	"slices"
	"time"
)

// Frame is absolute within one tune. IDs are never reused during the
// owner's lifetime, even when the rolling history is discarded.
type liveMark struct{ ID, Frame int64 }

const maxLiveMarks = 32

func (s *session) liveMarks() []liveMark {
	if s.remote != nil {
		return s.state.Marks
	}
	if len(s.marks) == 0 {
		return nil
	}
	if !s.active() || s.liveOnly || s.head().ID != "" {
		s.marks = nil
		return nil
	}
	end, _, _ := s.stats()
	floor := end - s.available(end)
	// A later mark can be further back after a seek.
	s.marks = slices.DeleteFunc(s.marks, func(m liveMark) bool { return m.Frame < floor })
	return s.marks
}

func (s *session) liveNotice(message string) {
	s.status, s.liveMessage = message, message
	s.liveUntil = time.Now().Add(4 * time.Second)
}
