//go:build gio

package main

import (
	"time"

	"github.com/joega/yakker/internal/recording"
)

type refreshResult struct {
	owner  *recorder
	before time.Time
	state  *recording.Snapshot
	err    error
}

func (p *panel) checkpointPlayback() {
	if p.l.writing == nil || len(p.l.writing) > 0 {
		if err := p.l.checkpoint(false); err != nil {
			p.check(err)
		}
	}
}

// The desktop loop holds at most one outstanding poll. Only explicit user
// mutations and handoffs can supersede it, even at the same library revision.
func (p *panel) requestRefresh() <-chan refreshResult {
	p.checkpointPlayback()
	out := make(chan refreshResult, 1)
	r := refreshResult{owner: p.r, before: p.lastRead}
	worker := listener{backend: p.l.backend}
	go func() { r.state, r.err = worker.snapshot(); out <- r }()
	return out
}
func (p *panel) applyRefresh(r refreshResult) {
	if p.r != r.owner || p.lastRead != r.before || p.changing {
		return
	}
	p.lastRead = time.Now()
	p.serviceDown = r.err != nil
	if r.err != nil {
		p.check(r.err)
		return
	}
	p.snapshot = r.state
	p.libraryRows = recordingIndex{}
}
