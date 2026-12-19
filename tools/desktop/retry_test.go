//go:build gio && (linux || windows || (darwin && !ios)) && !yakker_portable

package main

import (
	"bytes"
	"encoding/gob"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Drive the GUI command through its inherited pipe, including the owner's
// reason and the state change when the next request starts decoding.
func TestRetryDuringBackoff(t *testing.T) {
	checkRetry(t, func(t *testing.T, p *panel) {
		requests, send := io.Pipe()
		replies, reply := io.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); defer reply.Close(); p.serveGUI(requests, reply, 0) }()
		defer func() { send.Close(); replies.Close(); <-done; requests.Close() }()
		client := &guiClient{send: gob.NewEncoder(send), receive: gob.NewDecoder(replies)}
		child := &session{remote: client, r: &recorder{stations: p.r.stations}, snapshot: p.snapshot, desktopPolling: true}
		if err := child.control("state"); err != nil {
			t.Fatal(err)
		}
		if v := child.read(); !v.reconnecting || !strings.Contains(v.detail, "MP3") {
			t.Fatal(v)
		}
		if err := child.retryStream(); err != nil {
			t.Fatal(err)
		}
	})
}

func checkRetry(t *testing.T, retry func(*testing.T, *panel)) {
	var count atomic.Int32
	var first atomic.Int64
	recovered := make(chan time.Duration, 1)
	// 48 kHz stereo AAC-LC silence.
	audio := bytes.Repeat([]byte{0xff, 0xf1, 0x4c, 0x80, 0x01, 0xbf, 0xfc, 0x21, 0x10, 0x04, 0x60, 0x8c, 0x1c}, 128)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch count.Add(1) {
		case 1:
			first.Store(time.Now().UnixNano())
			_, _ = io.WriteString(w, "OggS....secret-token")
			return
		case 2:
			recovered <- time.Since(time.Unix(0, first.Load()))
		}
		_, _ = w.Write(audio)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	p := testPanel(t)
	defer p.stopAudio()
	p.r.stations[0].StreamURL = server.URL + "/secret-token"
	p.desktopPolling = true
	p.nextBuffer = -1
	if err := p.retryStream(); err != nil {
		t.Fatal(err)
	}
	generation := p.generation
	wait := func(f func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !f() {
			if time.Now().After(deadline) {
				t.Fatal("stream timeout", count.Load(), p.read())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	wait(func() bool { return p.read().reconnecting })
	if v := p.read(); !strings.Contains(v.detail, "MP3") || strings.Contains(v.detail, "secret") {
		t.Fatal(v)
	}
	retry(t, p)
	select {
	case elapsed := <-recovered:
		if elapsed >= time.Second {
			t.Fatal("waited for automatic backoff", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no retry")
	}
	wait(func() bool { end, _, _ := p.stats(); return end > 0 && !p.read().reconnecting })
	if p.generation != generation || count.Load() != 2 {
		t.Fatal("producer replaced or duplicated", count.Load())
	}
}
