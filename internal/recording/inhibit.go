package recording

import (
	"context"
	"time"
)

type sleepLease interface {
	Close() error
	Done() <-chan struct{}
}

type sleepRequest struct{ cancel context.CancelFunc }

func (m *Manager) SetSleepProtection(enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sleepEnabled = enabled
	m.syncSleepLocked()
	m.notify()
}

func (m *Manager) releaseSleepLocked() {
	if m.sleepRequest != nil {
		m.sleepRequest.cancel()
		m.sleepRequest = nil
	}
	if m.sleepLease != nil {
		_ = m.sleepLease.Close()
		m.sleepLease = nil
	}
	m.sleepFailed = false
}

func (m *Manager) sleepStatusLocked() string {
	switch {
	case !m.sleepEnabled:
		return "off"
	case m.sleepLease != nil:
		return "active"
	case m.sleepRequest != nil:
		return "starting"
	case m.sleepFailed:
		return "unavailable"
	default:
		return "standby"
	}
}

func (m *Manager) syncSleepLocked() {
	if !m.sleepEnabled {
		m.releaseSleepLocked()
		return
	}
	active := false
	for _, job := range m.jobs {
		if !job.completed {
			active = true
			break
		}
	}
	if !active {
		m.releaseSleepLocked()
		return
	}
	if m.closed || m.sleepLease != nil || m.sleepRequest != nil || m.sleepFailed {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	request := &sleepRequest{cancel}
	m.sleepRequest = request
	go m.acquireSleep(ctx, request)
}

func (m *Manager) acquireSleep(ctx context.Context, request *sleepRequest) {
	defer request.cancel()
	lease, err := m.inhibit(ctx)
	m.mu.Lock()
	if m.sleepRequest != request {
		m.mu.Unlock()
		if lease != nil {
			_ = lease.Close()
		}
		return
	}
	m.sleepRequest = nil
	if err != nil {
		m.sleepFailed = true
		m.notify()
		m.mu.Unlock()
		return
	}
	m.sleepLease = lease
	m.notify()
	m.mu.Unlock()

	<-lease.Done()
	m.mu.Lock()
	if m.sleepLease == lease {
		m.sleepLease = nil
		_ = lease.Close()
		m.sleepFailed = true
		m.notify()
	}
	m.mu.Unlock()
}
