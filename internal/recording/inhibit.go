package recording

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"time"
)

type sleepLease interface {
	Close() error
	Done() <-chan struct{}
}

type inhibitorProcess struct {
	input io.WriteCloser
	done  chan struct{}
}

func (p *inhibitorProcess) Close() error          { return p.input.Close() }
func (p *inhibitorProcess) Done() <-chan struct{} { return p.done }

// systemd-inhibit locks sleep before launching cat. A pipe round trip verifies
// that the lock is held, and EOF releases it even if the controller is killed.
func inhibitSleep(ctx context.Context) (sleepLease, error) {
	const marker = "yakker recording\n"
	cmd := exec.Command("systemd-inhibit", "--what=sleep", "--mode=block",
		"--who=Yakker", "--why=Recording audio", "--no-ask-password", "/usr/bin/cat")
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		_ = input.Close()
		return nil, err
	}
	cmd.Stdout = writer
	if err := cmd.Start(); err != nil {
		_ = input.Close()
		_ = reader.Close()
		_ = writer.Close()
		return nil, err
	}
	_ = writer.Close()
	process := &inhibitorProcess{input: input, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(process.done)
	}()
	reply := make(chan bool, 1)
	go func() {
		defer reader.Close()
		var data [len(marker)]byte
		_, err := io.ReadFull(reader, data[:])
		reply <- err == nil && string(data[:]) == marker
	}()
	// This short write fits in an empty pipe even while logind is answering.
	if _, err := io.WriteString(input, marker); err == nil {
		select {
		case ok := <-reply:
			if ok && ctx.Err() == nil {
				return process, nil
			}
		case <-ctx.Done():
		}
	}
	_ = input.Close()
	_ = reader.Close()
	_ = cmd.Process.Kill()
	return nil, errors.New("could not acquire sleep protection")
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
