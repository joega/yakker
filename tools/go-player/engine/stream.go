package engine

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/asticode/go-astits"
	"github.com/grafov/m3u8"
)

// StreamMessage is safe for logs and desktop surfaces. Stream errors can
// otherwise contain signed URLs, credentials, or arbitrary server text.
func StreamMessage(err error) string {
	var code httpStatusError
	switch {
	case errors.Is(err, errUnsupportedAudio):
		return "Unsupported audio · try MP3 or AAC"
	case errors.Is(err, errUnsupportedHLS):
		return "Unsupported HLS · choose another stream"
	case errors.As(err, &code):
		return fmt.Sprintf("Station unavailable · HTTP %d", code)
	default:
		return "Stream interrupted · reconnecting…"
	}
}

var errUnsupportedAudio = errors.New("unsupported audio")
var errUnsupportedHLS = errors.New("unsupported HLS")

type httpStatusError int

func (code httpStatusError) Error() string { return fmt.Sprintf("HTTP %d", int(code)) }

type idleConn struct{ net.Conn }

func (c idleConn) Read(p []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(18 * time.Second)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

var client = &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 12 * time.Second, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	c, err := d.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	return idleConn{c}, nil
}}}

func fetch(ctx context.Context, addr string) (*http.Response, error) {
	return fetchRadio(ctx, addr, false)
}
func fetchRadio(ctx context.Context, addr string, metadata bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", addr, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Yakker/standalone-prototype")
	req.Header.Set("Icy-MetaData", "0")
	if metadata {
		req.Header.Set("Icy-MetaData", "1")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		res.Body.Close()
		return nil, httpStatusError(res.StatusCode)
	}
	return res, nil
}

type icyReader struct {
	r              io.Reader
	interval, left int
	title          func(string)
}

func (i *icyReader) Read(p []byte) (int, error) {
	if i.left == 0 {
		var n [1]byte
		if _, err := io.ReadFull(i.r, n[:]); err != nil {
			return 0, err
		}
		if n[0] != 0 {
			data := make([]byte, int(n[0])*16)
			if _, err := io.ReadFull(i.r, data); err != nil {
				return 0, err
			}
			if i.title != nil {
				if _, rest, ok := strings.Cut(string(data), "StreamTitle='"); ok {
					if title, _, ok := strings.Cut(rest, "';"); ok {
						i.title(strings.Join(strings.Fields(strings.ToValidUTF8(title, "�")), " "))
					}
				}
			}
		}
		i.left = i.interval
	}
	n, err := i.r.Read(p[:min(len(p), i.left)])
	i.left -= n
	return n, err
}

func (h *playlistCursor) receive(ctx context.Context, addr string, sink sampleSink) error {
	res, err := fetchRadio(ctx, addr, h.title != nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var body io.Reader = res.Body
	if interval, _ := strconv.Atoi(res.Header.Get("icy-metaint")); interval > 0 {
		body = &icyReader{body, interval, interval, h.title}
	}
	r := bufio.NewReaderSize(body, 32768)
	magic, err := r.Peek(7)
	if err != nil {
		return err
	}
	if string(magic) != "#EXTM3U" {
		return decode(r, sink)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	rd, wr := io.Pipe()
	done := make(chan struct{})
	go func() { defer close(done); err := h.hls(ctx, res.Request.URL, r, wr, 0); wr.CloseWithError(err) }()
	err = decode(bufio.NewReaderSize(rd, 32768), sink)
	cancel()
	rd.Close()
	<-done
	return err
}

func bounded(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("stream resource too large")
	}
	return b, err
}
func getBytes(ctx context.Context, base *url.URL, ref string, limit int64) (*url.URL, []byte, error) {
	u, err := base.Parse(ref)
	if err != nil {
		return nil, nil, err
	}
	res, err := fetch(ctx, u.String())
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	b, err := bounded(res.Body, limit)
	return res.Request.URL, b, err
}

func (h *playlistCursor) hls(ctx context.Context, base *url.URL, source io.Reader, out io.Writer, depth int) error {
	if depth > 3 {
		return errors.New("nested HLS masters")
	}
	raw, err := bounded(source, 1<<20)
	if err != nil {
		return err
	}

	lastSegment := time.Now()
	for {
		parsed, _, err := m3u8.DecodeFrom(bytes.NewReader(raw), true)
		if err != nil {
			return err
		}
		switch pl := parsed.(type) {
		case *m3u8.MasterPlaylist:
			if len(pl.Variants) == 0 {
				return errors.New("empty HLS master")
			}
			v := pl.Variants[0]
			ref := v.URI
			for _, alt := range v.Alternatives {
				if alt.Type == "AUDIO" && alt.URI != "" {
					ref = alt.URI
					break
				}
			}
			u, b, err := getBytes(ctx, base, ref, 1<<20)
			if err != nil {
				return err
			}
			return h.hls(ctx, u, bytes.NewReader(b), out, depth+1)
		case *m3u8.MediaPlaylist:
			count := int(pl.Count())
			if !h.started || h.next < pl.SeqNo || h.next > pl.SeqNo+uint64(count) {
				h.next = pl.SeqNo + uint64(max(0, count-3))
				h.started = true
			}
			for n := 0; n < count; n++ {
				seq := pl.SeqNo + uint64(n)
				if seq < h.next {
					continue
				}
				s := pl.Segments[n]
				if s.Limit != 0 || s.Map != nil || pl.Map != nil || s.Key != nil && s.Key.Method != "NONE" || pl.Key != nil && pl.Key.Method != "NONE" {
					return fmt.Errorf("%w encryption, byte range or initialization map", errUnsupportedHLS)
				}
				_, b, err := getBytes(ctx, base, s.URI, 8<<20)
				if err != nil {
					return err
				}
				if err = segment(ctx, b, out); err != nil {
					return err
				}
				h.next = seq + 1
				lastSegment = time.Now()
			}
			if pl.Closed {
				return io.EOF
			}
			if time.Since(lastSegment) > 30*time.Second {
				return errors.New("HLS playlist stopped advancing")
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(max(0.5, min(pl.TargetDuration/2, 4)) * float64(time.Second))):
			}
			base, raw, err = getBytes(ctx, base, "", 1<<20)
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w playlist", errUnsupportedHLS)
		}
	}
}

func segment(ctx context.Context, b []byte, out io.Writer) error {
	r := bufio.NewReader(bytes.NewReader(b))
	if err := skipID3(r); err != nil {
		return err
	}
	prefix, err := r.Peek(1)
	if err != nil {
		return err
	}
	if prefix[0] != 0x47 {
		_, err = io.Copy(out, r)
		return err
	}
	d := astits.NewDemuxer(ctx, r, astits.DemuxerOptPacketSize(188))
	var pid uint16
	wrote := false
	for {
		item, err := d.NextData()
		if errors.Is(err, astits.ErrNoMorePackets) && wrote {
			return nil
		}
		if err != nil {
			return err
		}
		if item.PMT != nil {
			for _, st := range item.PMT.ElementaryStreams {
				if st.StreamType == astits.StreamTypeAACAudio {
					pid = st.ElementaryPID
					break
				}
			}
		}
		if item.PES != nil && pid != 0 && item.PID == pid {
			if _, err := out.Write(item.PES.Data); err != nil {
				return err
			}
			wrote = true
		}
	}
}

// Preserve the position in the HLS window across HTTP reconnects.
type playlistCursor struct {
	title   func(string)
	next    uint64
	started bool
}

// RefreshStream interrupts a blocked request or retry wait without discarding
// buffered audio. Multiple environment changes can share one new connection.
func (p *Player) RefreshStream(reason error) {
	select {
	case p.refresh <- reason:
	default:
	}
}

// Stream keeps a single station running until cancellation. A network gap
// adds no synthetic silence to the history and never resets a paused cursor.
func (p *Player) Stream(ctx context.Context, addr string, report func(error, time.Duration)) error {
	return p.StreamWithTitle(ctx, addr, report, nil)
}

// StreamWithTitle requests optional ICY metadata on the primary stream only.
// The callback runs on the stream reader and must not block.
func (p *Player) StreamWithTitle(ctx context.Context, addr string, report func(error, time.Duration), title func(string)) error {
	h := playlistCursor{title: title}
	return p.reconnect(ctx, func(attempt context.Context, sink sampleSink) error { return h.receive(attempt, addr, sink) }, report, time.Second)
}

type receiver func(context.Context, sampleSink) error

// A socket can keep delivering metadata or playlist updates without yielding
// audio. Watch decoded frames independently of the HTTP read deadline.
func (p *Player) attempt(ctx context.Context, receive receiver, timeout time.Duration) (err error, immediate, fatal bool) {
	attempt, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	var sinkErr error
	go func() {
		var conv converter
		done <- receive(attempt, func(samples []int16, rate int) error {
			if err := attempt.Err(); err != nil {
				return err
			}
			sinkErr = conv.push(p.Append, samples, rate)
			return sinkErr
		})
	}()
	last, _, _ := p.Stats()
	progress := time.Now()
	tick := time.NewTicker(min(time.Second, timeout))
	defer tick.Stop()
	for {
		select {
		case err = <-done:
			if sinkErr != nil {
				return sinkErr, false, true
			}
			return err, false, false
		case <-ctx.Done():
			err = ctx.Err()
		case err = <-p.refresh:
			immediate = true
		case <-tick.C:
			end, _, _ := p.Stats()
			if end != last {
				last = end
				progress = time.Now()
				continue
			}
			if time.Since(progress) < timeout {
				continue
			}
			err = errors.New("no decoded audio before timeout")
		}
		// Join the old producer before touching the HLS cursor or encoder again.
		cancel()
		<-done
		client.CloseIdleConnections()
		return err, immediate, false
	}
}

func (p *Player) reconnect(ctx context.Context, receive receiver, report func(error, time.Duration), initial time.Duration) error {
	delay := initial
	for ctx.Err() == nil {
		before, _, _ := p.Stats()
		err, immediate, fatal := p.attempt(ctx, receive, 25*time.Second)
		if fatal {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if immediate {
			delay = initial
			if report != nil {
				report(err, 0)
			}
			continue
		}
		after, _, _ := p.Stats()
		if after-before >= Rate*5 {
			delay = initial
		}
		if report != nil {
			report(err, delay)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.refresh:
			client.CloseIdleConnections()
			delay = initial
		case <-time.After(delay):
			delay = min(8*initial, delay*2)
		}
	}
	return ctx.Err()
}

// Keep device and timeline at one rate when a station changes its source
// format. Carry fractional position across decoder frame boundaries.
type converter struct {
	rate, phase int
	previous    [2]int16
	have        bool
	buf         []int16
}

func (c *converter) push(write func([]int16) error, pcm []int16, rate int) error {
	if rate < 8000 || rate > 192000 {
		return fmt.Errorf("unsupported sample rate %d", rate)
	}
	if rate != c.rate {
		c.rate = rate
		c.have = false
	}
	if rate == Rate {
		return write(pcm)
	}
	c.buf = c.buf[:0]
	for i := 0; i < len(pcm); i += 2 {
		if !c.have {
			c.buf = append(c.buf, pcm[i], pcm[i+1])
			c.have = true
			c.phase = rate
		} else {
			for c.phase <= Rate {
				for k := 0; k < 2; k++ {
					a := int64(c.previous[k])
					b := int64(pcm[i+k])
					c.buf = append(c.buf, int16(a+(b-a)*int64(c.phase)/Rate))
				}
				c.phase += rate
			}
			c.phase -= Rate
		}
		c.previous = [2]int16{pcm[i], pcm[i+1]}
	}
	return write(c.buf)
}
