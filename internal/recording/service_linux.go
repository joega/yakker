package recording

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// NewServiceClient uses the library directory for standalone sessions
// without a desktop runtime. The Omarchy login service uses the XDG socket.
func NewServiceClient(dataDir string) ServiceClient {
	c := ServiceClient{DataDir: dataDir}
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		c.RuntimeBase = dataDir
	}
	return c
}

// BackgroundSupported reports whether this build includes an authenticated
// recorder transport and login-service implementation.
func BackgroundSupported() bool { return true }

func recorderSocket(base, dataDir string, create bool) (string, error) {
	if base == "" {
		base = os.Getenv("XDG_RUNTIME_DIR")
	}
	if base == "" {
		base = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	if !filepath.IsAbs(base) {
		return "", errors.New("runtime directory must be absolute")
	}
	if err := ownedDirectory(base, 0077); err != nil {
		return "", err
	}
	dir := filepath.Join(base, "yakker-recording")
	if create {
		if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
	}
	if err := ownedDirectory(dir, 0077); err != nil {
		return "", err
	}
	identity := sha256.Sum256([]byte(filepath.Clean(dataDir)))
	path := filepath.Join(dir, fmt.Sprintf("%x.sock", identity[:8]))
	if len(path) >= 104 {
		return "", errors.New("background recorder socket path is too long")
	}
	return path, nil
}

func checkPeer(conn *net.UnixConn) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var peer *unix.Ucred
	var peerErr error
	if err = raw.Control(func(fd uintptr) {
		peer, peerErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return err
	}
	if peerErr != nil {
		return peerErr
	}
	if peer.Uid != uint32(os.Getuid()) {
		return errors.New("unexpected background recorder peer")
	}
	return nil
}

// Authenticate before sending any request, including file names and URLs.
func (c ServiceClient) connect() (net.Conn, error) {
	path, err := recorderSocket(c.RuntimeBase, c.DataDir, false)
	if err != nil {
		return nil, ErrServiceUnavailable
	}
	conn, err := net.DialTimeout("unix", path, 250*time.Millisecond)
	if err != nil {
		return nil, ErrServiceUnavailable
	}

	_ = conn.SetDeadline(time.Now().Add(serviceTimeout))
	if err := checkPeer(conn.(*net.UnixConn)); err != nil {
		_ = conn.Close()
		return nil, ErrServiceUnavailable
	}

	return conn, nil
}

// Serve owns the scheduler for the lifetime of the systemd user unit. Its
// callers must leave the shell's parent-death guard off for this entry point.
func (b Background) Serve(ctx context.Context, cfg Config) error {
	return b.ServeObserved(ctx, cfg, nil)
}

// ServeObserved attaches desktop notifications for the lifetime of this owner.
func (b Background) ServeObserved(ctx context.Context, cfg Config, observe func(*Manager) func()) (err error) {
	if enabled, err := b.Enabled(); err != nil || !enabled {
		return err
	}
	identity, err := ControllerDigest()
	if err != nil {
		return err
	}
	path, err := recorderSocket(b.RuntimeBase, b.DataDir, true)
	if err != nil {
		return err
	}
	var prefs backgroundPreferences
	cfg.DataDir = b.DataDir
	cfg.CheckOwnership = func() error {
		var err error
		prefs, err = b.preferences()
		if err == nil && !prefs.Enabled {
			return errBackgroundDisabled
		}
		return err
	}
	manager, err := Open(cfg)
	if errors.Is(err, errBackgroundDisabled) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, manager.Close()) }()
	manager.SetSleepProtection(prefs.SleepProtection)
	if observe != nil {
		stop := observe(manager)
		defer stop()
	}
	return b.serveManager(ctx, manager, path, &prefs, identity)
}

// Serve exposes an already-open manager over the same private, same-user
// socket as the desktop service, without systemd or background preferences.
// The caller owns the manager and must close it after Serve returns.
func (m *Manager) Serve(ctx context.Context, runtimeBase string) error {
	path, err := recorderSocket(runtimeBase, m.config.DataDir, true)
	if err != nil {
		return err
	}
	return (Background{}).serveManager(ctx, m, path, nil, "")
}

func (b Background) serveManager(ctx context.Context, manager *Manager, path string, prefs *backgroundPreferences, identity string) error {
	// With the index lock held no second service can own this socket.
	if info, statErr := os.Lstat(path); statErr == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("background recorder socket path is occupied")
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := os.Chmod(path, 0600); err != nil {
		return err
	}
	cancelWatch := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer cancelWatch()
	// A slow handshake must not delay snapshots and stop requests. Bound
	// pending work and join it before the manager can be closed.
	var settings *servicePreferences
	if prefs != nil {
		settings = &servicePreferences{current: *prefs}
	}
	slots := make(chan struct{}, 16)
	var requests sync.WaitGroup
	defer requests.Wait()
	for ctx.Err() == nil {
		conn, err := listener.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			return err
		}
		_ = conn.SetDeadline(time.Now().Add(serviceTimeout))
		if checkPeer(conn) != nil {
			_ = conn.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			requests.Go(func() {
				defer func() { <-slots }()
				b.serveRequest(conn, manager, settings, identity)
			})
		default:
			_ = conn.Close()
		}
	}
	return nil
}
