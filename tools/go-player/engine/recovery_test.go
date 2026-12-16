package engine

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestADTSRecovery(t *testing.T) {
	// 48 kHz stereo AAC-LC silence, followed by a bad payload and stray bytes.
	good := []byte{0xff, 0xf1, 0x4c, 0x80, 0x01, 0xbf, 0xfc, 0x21, 0x10, 0x04, 0x60, 0x8c, 0x1c}
	bad := append(bytes.Clone(good[:7]), make([]byte, 6)...)
	data := bytes.Join([][]byte{good, bad, []byte("junk"), good}, nil)
	count := 0
	err := decode(bufio.NewReaderSize(bytes.NewReader(data), 32768), func(pcm []int16, rate int) error {
		if len(pcm) != 2048 || rate != Rate {
			t.Fatal(len(pcm), rate)
		}
		count++
		return nil
	})
	if !errors.Is(err, io.EOF) || count != 2 {
		t.Fatal(err, count)
	}
	err = decodeAAC(bufio.NewReader(bytes.NewReader(make([]byte, 40000))), nil)
	if err == nil || errors.Is(err, io.EOF) {
		t.Fatal("unbounded resync", err)
	}
}
func TestReconnectPreservesTimeline(t *testing.T) {
	p := newTestPlayer(t, 8)
	p.Pause(true)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var delays []time.Duration
	err := p.reconnect(ctx, func(sink sampleSink) error {
		if len(delays) == 0 || len(delays) == 5 {
			seconds := 1
			if len(delays) == 5 {
				seconds = 5
			}
			if e := sink(make([]int16, 2*Rate*seconds), Rate); e != nil {
				return e
			}
		}
		return io.ErrUnexpectedEOF
	}, func(err error, d time.Duration) {
		delays = append(delays, d)
		if len(delays) == 6 {
			cancel()
		}
	}, time.Millisecond)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for i, m := range []time.Duration{1, 2, 4, 8, 8, 1} {
		if delays[i] != m*time.Millisecond {
			t.Fatal(delays)
		}
	}
	if end, cur, _ := p.Stats(); end != 6*Rate || cur != 0 {
		t.Fatal(end, cur)
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestHLSReconnect(t *testing.T) {
	old := client
	defer func() { client = old }()
	failed := false
	client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/two" && !failed {
			failed = true
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{Request: r, StatusCode: 200, Body: io.NopCloser(strings.NewReader(r.URL.Path))}, nil
	})}
	base, _ := url.Parse("https://test.invalid/")
	var h playlistCursor
	var out bytes.Buffer
	run := func(seq string) error {
		return h.hls(t.Context(), base, strings.NewReader("#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXT-X-MEDIA-SEQUENCE:"+seq+"\n#EXTINF:2,\none\n#EXTINF:2,\ntwo\n#EXT-X-ENDLIST\n"), &out, 0)
	}
	if !errors.Is(run("100"), io.ErrUnexpectedEOF) {
		t.Fatal("expected segment failure")
	}
	if !errors.Is(run("100"), io.EOF) || out.String() != "/one/two" {
		t.Fatal(out.String())
	}
	if !errors.Is(run("200"), io.EOF) || h.next != 202 {
		t.Fatal(h.next)
	}
}
