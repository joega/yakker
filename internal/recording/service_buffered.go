package recording

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// After an acknowledged start the same authenticated connection carries
// length-prefixed stereo S16LE audio. A zero frame count is clean EOF.
// Any disconnect without that marker is a failed capture.
const (
	wireFrames  = 960
	wireStop    = 'S'
	wireFailed  = 0xffff
	wireTimeout = 90 * time.Second
)

// StartBuffered transfers ownership of input only after the recorder has
// accepted the job. Rejected requests leave the source untouched.
func (c ServiceClient) StartBuffered(q Request, input *BufferedCapture) error {
	if input == nil || input.Source == nil {
		return errors.New("missing buffered recording input")
	}
	conn, err := c.connect()
	if err != nil {
		return err
	}
	q.Action, q.HistoryFrames, q.LiveBookmarks = "startBuffered", input.Frames, input.Bookmarks
	if err := json.NewEncoder(conn).Encode(serviceRequest{ServiceProtocol, q}); err != nil {
		conn.Close()
		return ErrServiceUnavailable
	}
	// Keep any stop byte coalesced with the acknowledgement in this reader.
	reader := bufio.NewReaderSize(conn, requestLimit)
	line, err := reader.ReadSlice('\n')
	var response serviceReply
	if err != nil || json.Unmarshal(line, &response) != nil {
		conn.Close()
		return ErrServiceUnavailable
	}
	if response.Version != ServiceProtocol || !response.Buffered {
		conn.Close()
		return ErrServiceProtocol
	}
	if response.Error != "" {
		conn.Close()
		return errors.New(response.Error)
	}
	conn.SetDeadline(time.Time{})
	go sendCapture(conn, reader, input.Source)
	return nil
}

func sendCapture(conn net.Conn, control *bufio.Reader, source CaptureInput) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if command, err := control.ReadByte(); err != nil || command != wireStop {
			conn.Close()
		}
		// Also wakes a blocked reader on unexpected service disconnect.
		source.Stop()
	}()
	defer func() {
		conn.Close()
		<-done
		source.Close()
	}()
	var pcm [2 * wireFrames]int16
	var packet [2 + 4*wireFrames]byte
	for {
		n, err := source.ReadPCM(pcm[:])
		if n < 0 || n > wireFrames || (n == 0 && err == nil) {
			n, err = 0, io.ErrNoProgress
		}
		conn.SetWriteDeadline(time.Now().Add(wireTimeout))
		if n > 0 {
			binary.LittleEndian.PutUint16(packet[:], uint16(n))
			for i, sample := range pcm[:2*n] {
				binary.LittleEndian.PutUint16(packet[2+i*2:], uint16(sample))
			}
			if _, e := conn.Write(packet[:2+n*4]); e != nil {
				return
			}
		}
		if err != nil {
			count := uint16(wireFailed)
			if err == io.EOF {
				count = 0
			}
			binary.LittleEndian.PutUint16(packet[:], count)
			_, _ = conn.Write(packet[:2])
			return
		}
	}
}

type socketCapture struct {
	conn     net.Conn
	ready    chan struct{}
	stop     sync.Once
	stopping atomic.Bool
	history  int64
	left     int
	buf      [4 * wireFrames]byte
}

// The manager's encoder takes over the socket after the acknowledgement.
// No streaming work runs on the listener or under the manager lock.
func serveBuffered(conn net.Conn, manager *Manager, q Request) {
	source := &socketCapture{conn: conn, ready: make(chan struct{}), history: q.HistoryFrames}
	defer close(source.ready)
	response := serviceReply{Version: ServiceProtocol, Buffered: true}
	if err := manager.StartBuffered(q, &BufferedCapture{Source: source, Frames: q.HistoryFrames, Bookmarks: q.LiveBookmarks}); err != nil {
		response.Error = err.Error()
	}
	if err := json.NewEncoder(conn).Encode(response); err != nil || response.Error != "" {
		conn.Close()
	}
}

func (s *socketCapture) Stop() {
	s.stop.Do(func() {
		<-s.ready
		// Bound the entire drain, even if a broken client keeps sending.
		s.stopping.Store(true)
		s.conn.SetReadDeadline(time.Now().Add(wireTimeout))
		s.conn.SetWriteDeadline(time.Now().Add(serviceTimeout))
		if _, err := s.conn.Write([]byte{wireStop}); err != nil {
			s.Close()
		}
	})
}

func (s *socketCapture) Close() { s.conn.Close() }

func (s *socketCapture) ReadPCM(dst []int16) (int, error) {
	<-s.ready
	if len(dst) < 2 {
		return 0, nil
	}
	if s.left == 0 {
		if !s.stopping.Load() {
			s.conn.SetReadDeadline(time.Now().Add(wireTimeout))
		}
		if _, err := io.ReadFull(s.conn, s.buf[:2]); err != nil {
			return 0, errors.Join(errors.New("recording source disconnected"), errUnexpectedEOF(err))
		}
		n := int(binary.LittleEndian.Uint16(s.buf[:]))
		switch {
		case n == 0:
			if s.history > 0 {
				return 0, io.ErrUnexpectedEOF
			}
			return 0, io.EOF
		case n == wireFailed:
			return 0, errors.New("live recording source failed")
		case n > wireFrames:
			return 0, errors.New("invalid recording audio packet")
		}
		s.left = n
	}
	n := min(s.left, len(dst)/2)
	if _, err := io.ReadFull(s.conn, s.buf[:4*n]); err != nil {
		return 0, errUnexpectedEOF(err)
	}
	for i := range dst[:2*n] {
		dst[i] = int16(binary.LittleEndian.Uint16(s.buf[2*i:]))
	}
	s.history -= int64(n)
	s.left -= n
	return n, nil
}

func errUnexpectedEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
