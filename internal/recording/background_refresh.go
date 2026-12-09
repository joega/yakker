package recording

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/joega/yakker/internal/updatestate"
)

const backgroundExecutable = "yakker-controller"
const maxControllerBytes = 64 << 20

var ErrRefreshDeferred = errors.New("background recorder refresh is waiting for an idle window")

func ControllerDigest() (string, error) {
	f, err := os.Open("/proc/self/exe")
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

// Refresh preserves a running legacy service during the widget update and
// reserves the scheduler before replacing or restarting the service later.
func (b Background) Refresh(ctx context.Context, desired string) error {
	update, err := updatestate.LockIdle()
	if err != nil {
		return ErrRefreshDeferred
	}
	defer update.Close()
	configuration, err := b.LockConfiguration()
	if err != nil {
		return ErrRefreshDeferred
	}
	defer configuration.Close()
	if protocol, err := b.Protocol(); err != nil || protocol != ServiceProtocol {
		return ErrRefreshDeferred
	}
	client := b.Client()
	status, err := client.Request(Request{Action: "snapshot"})
	if err != nil || status.Snapshot == nil || !status.Snapshot.Metadata.Writable || status.Hold != "" {
		return ErrRefreshDeferred
	}
	if status.ServiceDigest == desired {
		return nil
	}
	current, err := readMetadataFile(filepath.Join(b.dir(), backgroundExecutable), maxControllerBytes)
	if err != nil {
		return errors.New("Could not read the installed background recorder.")
	}
	binary, err := os.Open("/proc/self/exe")
	if err != nil {
		return err
	}
	defer binary.Close()
	next, err := io.ReadAll(io.LimitReader(binary, maxControllerBytes+1))
	if err != nil || len(next) > maxControllerBytes || fmt.Sprintf("%x", sha256.Sum256(next)) != desired {
		return errors.New("Could not verify the replacement background recorder.")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := client.Request(Request{Action: "reserveHandoff"}); err != nil {
		return ErrRefreshDeferred
	}
	defer func() { _, _ = client.Request(Request{Action: "releaseHandoff"}) }()
	if !bytes.Equal(current, next) {
		// Keep the old executable across an interruption between exchange
		// and systemd restart. A retry can still restore it.
		if err = writeServiceFile(b.dir(), backgroundExecutable+".previous", bytes.NewReader(current), 0700); err != nil {
			return err
		}
		if err = writeServiceFile(b.dir(), backgroundExecutable, bytes.NewReader(next), 0700); err != nil {
			return err
		}
	}
	if err = systemctl(ctx, "restart", BackgroundUnit); err == nil {
		err = b.waitForRefreshedService(ctx, desired)
	}
	if err == nil {
		return nil
	}
	previous, previousErr := readMetadataFile(filepath.Join(b.dir(), backgroundExecutable+".previous"), maxControllerBytes)
	if previousErr != nil {
		return errors.Join(err, previousErr)
	}
	if restoreErr := writeServiceFile(b.dir(), backgroundExecutable, bytes.NewReader(previous), 0700); restoreErr != nil {
		return errors.Join(err, restoreErr)
	}
	return errors.Join(err, systemctl(context.WithoutCancel(ctx), "restart", BackgroundUnit))
}

func (b Background) waitForRefreshedService(ctx context.Context, desired string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		reply, err := b.Client().Request(Request{Action: "snapshot"})
		if err == nil && reply.ServiceDigest == desired && reply.Snapshot != nil && reply.Snapshot.Metadata.Writable {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("The refreshed background recorder did not become ready.")
		case <-ticker.C:
		}
	}
}
