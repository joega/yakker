package recording

import (
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

// The transport authenticates peers first. Exercise framing independently
// of Linux credentials, a live daemon or a writable recording directory.
func TestRecorderWireProtocol(t *testing.T) {
	c, s := net.Pipe()
	defer c.Close()
	deadline := time.Now().Add(time.Second)
	if err := c.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		// A nil manager must never be dispatched to for a version mismatch.
		Background{}.serveRequest(s, nil, nil, "")
	}()
	if err := json.NewEncoder(c).Encode(serviceRequest{Version: ServiceProtocol + 1, Request: Request{Action: "snapshot"}}); err != nil {
		t.Fatal(err)
	}
	var response serviceReply
	if err := readServiceMessage(c, replyLimit, &response); err != nil || response.Version != ServiceProtocol || response.Reply.Snapshot != nil {
		t.Fatal(response, err)
	}
	<-done
}

func TestRecorderMessageBounds(t *testing.T) {
	const wire = "{\"Version\":1}\n"
	for _, test := range []struct {
		message string
		limit   int
		ok      bool
	}{
		{wire + "second frame", len(wire), true},
		{wire, len(wire) - 1, false},
		{strings.TrimSuffix(wire, "\n"), requestLimit, false},
		{"not JSON\n", requestLimit, false},
	} {
		var req serviceRequest
		err := readServiceMessage(strings.NewReader(test.message), test.limit, &req)
		if (err == nil) != test.ok || test.ok && req.Version != 1 {
			t.Errorf("message %q limit %d: version %d, error %v", test.message, test.limit, req.Version, err)
		}
	}
}
