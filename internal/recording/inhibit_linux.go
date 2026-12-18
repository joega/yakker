package recording

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
)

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
