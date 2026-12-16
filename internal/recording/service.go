package recording

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

const (
	ServiceProtocol = 1
	requestLimit    = 32 << 10
	replyLimit      = 3 * maxIndexBytes
	serviceTimeout  = 4 * time.Second
)

var (
	ErrServiceUnavailable = errors.New("Background recorder is unavailable. Open Storage to retry the service")
	ErrServiceProtocol    = errors.New("Background recorder version is incompatible. Use a compatible Yakker version")
	errBackgroundDisabled = errors.New("Background recording is disabled")
)

type serviceRequest struct {
	Version int
	Request Request
}
type serviceReply struct {
	Version int
	Reply   Reply
	Error   string
}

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

func readServiceMessage(r io.Reader, limit int, value any) error {
	reader := bufio.NewReader(io.LimitReader(r, int64(limit)))
	raw, err := reader.ReadBytes('\n')
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, value)
}

type ServiceClient struct{ RuntimeBase, DataDir string }

func (c ServiceClient) Request(req Request) (Reply, error) {
	path, err := recorderSocket(c.RuntimeBase, c.DataDir, false)
	if err != nil {
		return Reply{}, ErrServiceUnavailable
	}
	conn, err := net.DialTimeout("unix", path, 250*time.Millisecond)
	if err != nil {
		return Reply{}, ErrServiceUnavailable
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(serviceTimeout))
	if err := checkPeer(conn.(*net.UnixConn)); err != nil {
		return Reply{}, ErrServiceUnavailable
	}
	if err := json.NewEncoder(conn).Encode(serviceRequest{ServiceProtocol, req}); err != nil {
		return Reply{}, ErrServiceUnavailable
	}
	var received serviceReply
	if err := readServiceMessage(conn, replyLimit, &received); err != nil {
		return Reply{}, ErrServiceUnavailable
	}
	if received.Version != ServiceProtocol {
		return Reply{}, ErrServiceProtocol
	}
	if received.Error != "" {
		return Reply{}, errors.New(received.Error)
	}
	return received.Reply, nil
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
	for ctx.Err() == nil {
		conn, err := listener.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			return err
		}
		b.serveRequest(conn, manager, prefs, identity)
	}
	return nil
}

func (b Background) serveRequest(conn *net.UnixConn, manager *Manager, prefs *backgroundPreferences, identity string) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(serviceTimeout))
	if checkPeer(conn) != nil {
		return
	}
	var incoming serviceRequest
	if err := readServiceMessage(conn, requestLimit, &incoming); err != nil {
		return
	}
	response := serviceReply{Version: ServiceProtocol}
	if incoming.Version == ServiceProtocol {
		if prefs != nil && incoming.Request.Action == "recordingSleepProtection" && prefs.SleepProtection != incoming.Request.Enabled {
			next := *prefs
			next.SleepProtection = incoming.Request.Enabled
			if err := b.writePreferences(next); err != nil {
				response.Error = "Could not save background sleep protection"
				_ = json.NewEncoder(conn).Encode(response)
				return
			}
			*prefs = next
		}
		reply, err := manager.Request(incoming.Request)
		response.Reply = reply
		response.Reply.ServiceDigest = identity
		if err != nil {
			response.Error = err.Error()
		}
	}
	_ = json.NewEncoder(conn).Encode(response)
}
