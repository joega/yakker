package main

import (
	"errors"

	"github.com/joega/yakker/internal/recording"
)

// No library access is attempted on hosts without secure recorder storage.
// A real ownership, permissions or I/O failure must never select this backend.
type playbackOnlyBackend struct{}

func (playbackOnlyBackend) Request(req recording.Request) (recording.Reply, error) {
	if req.Action == "snapshot" {
		return recording.Reply{Snapshot: &recording.Snapshot{}}, nil
	}
	return recording.Reply{}, errors.ErrUnsupported
}

func (s *session) playbackOnly() bool {
	if s.r == nil {
		return false
	}
	_, ok := s.r.backend.(playbackOnlyBackend)
	return ok
}
