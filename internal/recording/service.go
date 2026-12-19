package recording

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

const (
	ServiceProtocol = 1
	requestLimit    = 32 << 10
	replyLimit      = 3 * maxIndexBytes
	serviceTimeout  = 4 * time.Second
)

var (
	ErrServiceUnsupported = errors.New("background recording is unsupported on this platform")
	ErrServiceUnavailable = errors.New("Background recorder is unavailable. Open Storage to retry the service")
	ErrServiceProtocol    = errors.New("Background recorder version is incompatible. Use a compatible Yakker version")
	errBackgroundDisabled = errors.New("Background recording is disabled")
)

type serviceRequest struct {
	Version int
	Request Request
}
type serviceReply struct {
	Version  int
	Reply    Reply
	Error    string
	Buffered bool `json:",omitempty"`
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
	conn, err := c.connect()
	if err != nil {
		return Reply{}, err
	}
	defer conn.Close()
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

type servicePreferences struct {
	mu      sync.Mutex
	current backgroundPreferences
}

// The platform adapter must authenticate the peer and set a bounded
// deadline before handing a connection to the shared protocol.
func (b Background) serveRequest(conn net.Conn, manager *Manager, prefs *servicePreferences, identity string) {
	var incoming serviceRequest
	if err := readServiceMessage(conn, requestLimit, &incoming); err != nil {
		_ = conn.Close()
		return
	}
	if incoming.Version == ServiceProtocol && incoming.Request.Action == "startBuffered" {
		serveBuffered(conn, manager, incoming.Request)
		return
	}
	defer conn.Close()
	response := serviceReply{Version: ServiceProtocol}
	if incoming.Version == ServiceProtocol {
		if prefs != nil && incoming.Request.Action == "recordingSleepProtection" {
			prefs.mu.Lock()
			defer prefs.mu.Unlock()
			if prefs.current.SleepProtection != incoming.Request.Enabled {
				next := prefs.current
				next.SleepProtection = incoming.Request.Enabled
				if err := b.writePreferences(next); err != nil {
					response.Error = "Could not save background sleep protection"
					_ = json.NewEncoder(conn).Encode(response)
					return
				}
				prefs.current = next
			}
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
