package engine

/*
#include <opus.h>
static int reset_saved(OpusDecoder *d) { return opus_decoder_ctl(d, OPUS_RESET_STATE); }
*/
import "C"

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"unsafe"
)

// SavedFile reads the single-stream Ogg Opus files produced by Yakker.
// Only page offsets and granules are indexed. PCM stays bounded even for
// a 12-hour show. The caller supplies the validated length from the library.
type SavedFile struct {
	capture     *FrozenAudio
	f           *os.File
	dec         *C.OpusDecoder
	serial      uint32
	skip        int64
	length      int64
	index       []pageRef
	page        [27 + 255 + 255*255]byte
	next        int
	position    int64
	pcm         [5760 * 2]int16
	pending     []int16
	laces, body []byte
}

type pageRef struct{ offset, granule int64 }

var errPage = errors.New("invalid or damaged Yakker Opus page")
var le = binary.LittleEndian

func OpenSaved(path string, frames int64) (*SavedFile, error) {
	if frames <= 0 || frames > 24*3600*Rate {
		return nil, errors.New("invalid audio length")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	s := &SavedFile{f: f, length: frames, index: []pageRef{{}}}
	for seq := 0; seq < 2; seq++ {
		if err = s.pageAt(seq, true); err != nil {
			s.Close()
			return nil, err
		}
		if seq == 0 {
			if len(s.body) < 19 || string(s.body[:8]) != "OpusHead" || s.body[8] != 1 || (s.body[9] != 1 && s.body[9] != 2) || s.body[18] != 0 || s.page[5]&2 == 0 {
				s.Close()
				return nil, errPage
			}
			s.skip = int64(le.Uint16(s.body[10:]))
		} else if len(s.body) < 8 || string(s.body[:8]) != "OpusTags" {
			s.Close()
			return nil, errPage
		}
	}
	var rc C.int
	s.dec = C.opus_decoder_create(Rate, 2, &rc)
	if rc != 0 {
		s.Close()
		return nil, opusError(rc)
	}
	s.next = 2
	s.position = -s.skip
	s.laces = nil
	return s, nil
}

func (s *SavedFile) Close() {
	if s.dec != nil {
		C.opus_decoder_destroy(s.dec)
		s.dec = nil
	}
	if s.f != nil {
		s.f.Close()
		s.f = nil
	}
}

func oggChecksum(page []byte) bool {
	expected := le.Uint32(page[22:])
	clear(page[22:26])
	var crc uint32
	for _, v := range page {
		crc = crc<<8 ^ oggTable[byte(crc>>24)^v]
	}
	return expected == crc
}

// For long forward seeks skip packet payloads until decoder pre-roll.
// The recordings we write always finish packets within a page.
func (s *SavedFile) pageAt(seq int, decode bool) error {
	ref := s.index[seq]
	b := s.page[:]
	if _, err := s.f.ReadAt(b[:27], ref.offset); err != nil {
		return err
	}
	if seq == 0 {
		s.serial = le.Uint32(b[14:])
	}
	if string(b[:4]) != "OggS" || b[4] != 0 || b[5]&1 != 0 || le.Uint32(b[14:]) != s.serial || le.Uint32(b[18:]) != uint32(seq) {
		return errPage
	}
	header := 27 + int(b[26])
	if _, err := s.f.ReadAt(b[27:header], ref.offset+27); err != nil {
		return err
	}
	size := header
	for _, n := range b[27:header] {
		size += int(n)
	}
	granule := int64(le.Uint64(b[6:]))
	if size == header || b[header-1] == 255 || granule < ref.granule || granule > s.length+s.skip {
		return errPage
	}
	if decode {
		if _, err := s.f.ReadAt(b[header:size], ref.offset+int64(header)); err != nil {
			return err
		}
		if !oggChecksum(b[:size]) {
			return errPage
		}
		s.laces, s.body = b[27:header], b[header:size]
	}
	if len(s.index) == seq+1 {
		s.index = append(s.index, pageRef{ref.offset + int64(size), granule})
	}
	return nil
}

func (s *SavedFile) packet() error {
	if len(s.laces) == 0 {
		if err := s.pageAt(s.next, true); err != nil {
			return err
		}
		s.next++
	}
	size := 0
	for _, v := range s.laces {
		size += int(v)
		s.laces = s.laces[1:]
		if v < 255 {
			break
		}
	}
	if size == 0 || size > len(s.body) {
		return errPage
	}
	if a := s.capture; a != nil {
		if len(a.packets)+size > 12<<20 || len(a.sizes) >= 65536 {
			return errPage
		}
		a.packets = append(a.packets, s.body[:size]...)
		a.sizes = append(a.sizes, uint16(size))
	}
	n := C.opus_decode(s.dec, (*C.uchar)(&s.body[0]), C.opus_int32(size), (*C.opus_int16)(unsafe.Pointer(&s.pcm[0])), 5760, 0)
	if n < 0 {
		return opusError(n)
	}
	s.body = s.body[size:]
	s.pending = s.pcm[:int(n)*2]
	return nil
}

// SeekFrames uses source frames, never device frames or wall time.
func (s *SavedFile) SeekFrames(frame int64) error {
	if frame < 0 || frame > s.length {
		return errors.New("seek outside recording")
	}
	target := max(0, frame+s.skip-Rate/8)
	for s.index[len(s.index)-1].granule < target {
		if err := s.pageAt(len(s.index)-1, false); err != nil {
			return err
		}
	}
	seq := len(s.index) - 1
	for seq > 2 && s.index[seq].granule > target {
		seq--
	}
	if rc := C.reset_saved(s.dec); rc != 0 {
		return opusError(rc)
	}
	s.laces, s.pending = nil, nil
	s.next = seq
	s.position = s.index[seq].granule - s.skip
	if s.capture != nil {
		s.capture.skip = frame - s.position
	}
	for s.position < frame {
		if err := s.packet(); err != nil {
			return err
		}
		n := min(frame-s.position, int64(len(s.pending)/2))
		s.pending = s.pending[2*n:]
		s.position += n
	}
	return nil
}

// ReadPCM returns the number of stereo frames written, trimming both
// Opus pre-skip and encoder padding at the original sample boundary.
func (s *SavedFile) ReadPCM(dst []int16) (int, error) {
	if s.position < 0 {
		if err := s.SeekFrames(0); err != nil {
			return 0, err
		}
	}
	total := 0
	for len(dst) >= 2 {
		if s.position >= s.length {
			return total, io.EOF
		}
		if len(s.pending) == 0 {
			if err := s.packet(); err != nil {
				if err == io.EOF {
					err = io.ErrUnexpectedEOF
				}
				return total, err
			}
		}
		n := min(len(dst)/2, len(s.pending)/2, int(s.length-s.position))
		copy(dst[:n*2], s.pending)
		dst = dst[n*2:]
		s.pending = s.pending[n*2:]
		s.position += int64(n)
		total += n
	}
	return total, nil
}
