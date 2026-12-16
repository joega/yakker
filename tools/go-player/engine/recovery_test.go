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
	err := p.reconnect(ctx, func(_ context.Context, sink sampleSink) error {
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

func TestStalledProducerJoined(t *testing.T) {
	p := newTestPlayer(t, 1)
	joined := false
	err, immediate, fatal := p.attempt(t.Context(), func(ctx context.Context, _ sampleSink) error {
		<-ctx.Done()
		joined = true
		return ctx.Err()
	}, 10*time.Millisecond)
	if err == nil || immediate || fatal || !joined {
		t.Fatal(err, immediate, fatal, joined)
	}
}

func TestSwitchDuringReadAndBackoff(t *testing.T) {
	p := newTestPlayer(t, 3)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	p.Pause(true)
	attempts := 0
	err := p.reconnect(ctx, func(ctx context.Context, sink sampleSink) error {
		attempts++
		if err := sink(make([]int16, Rate*2), Rate); err != nil {
			return err
		}
		switch attempts {
		case 1:
			p.RefreshStream(errors.New("wifi lost"))
			<-ctx.Done()
		case 2:
			return io.EOF
		case 3:
			cancel()
		}
		return ctx.Err()
	}, func(_ error, delay time.Duration) {
		if delay > 0 {
			p.RefreshStream(errors.New("ethernet connected"))
		}
	}, time.Hour)
	if !errors.Is(err, context.Canceled) || attempts != 3 {
		t.Fatal(err, attempts)
	}
	if end, cur, _ := p.Stats(); end != 3*Rate || cur != 0 {
		t.Fatal(end, cur)
	}
}
