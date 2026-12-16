package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"

	"github.com/joega/yakker/internal/recording"
)

func (*Recorder) Probe(ctx context.Context, path string) (recording.CaptureResult, error) {
	return probeOpus(ctx, path)
}

// Ogg uses a non-reflected CRC-32 with no initial or final complement.
var oggTable = func() (table [256]uint32) {
	for i := range table {
		v := uint32(i) << 24
		for range 8 {
			if v>>31 != 0 {
				v = v<<1 ^ 0x04c11db7
			} else {
				v <<= 1
			}
		}
		table[i] = v
	}
	return
}()

// Accept the complete, checksummed prefix of an interrupted single-stream
// recording. Never modify the source, even if its final page is torn.
func probeOpus(ctx context.Context, path string) (recording.CaptureResult, error) {
	var result recording.CaptureResult
	f, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return result, err
	}
	if !info.Mode().IsRegular() {
		return result, errors.New("not a regular recording")
	}
	page := make([]byte, 27+255+255*255)
	le := binary.LittleEndian
	var serial uint32
	var skip, last uint64
	for seq := uint32(0); ; seq++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if _, err := io.ReadFull(f, page[:27]); err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				break
			}
			return result, err
		}
		if string(page[:4]) != "OggS" || page[4] != 0 || le.Uint32(page[18:]) != seq {
			break
		}
		header := 27 + int(page[26])
		if _, err := io.ReadFull(f, page[27:header]); err != nil {
			break
		}
		size := header
		for _, n := range page[27:header] {
			size += int(n)
		}
		body := page[header:size]
		if _, err := io.ReadFull(f, body); err != nil {
			break
		}
		expected := le.Uint32(page[22:])
		clear(page[22:26])
		var crc uint32
		for _, v := range page[:size] {
			crc = crc<<8 ^ oggTable[byte(crc>>24)^v]
		}
		if expected != crc {
			break
		}
		if seq == 0 {
			if page[5]&2 == 0 || len(body) < 19 || string(body[:8]) != "OpusHead" || body[9] != 1 {
				break
			}
			serial = le.Uint32(page[14:])
			skip = uint64(le.Uint16(body[10:]))
		} else if serial != le.Uint32(page[14:]) {
			break
		} else if seq == 1 {
			if len(body) < 8 || string(body[:8]) != "OpusTags" {
				break
			}
		} else {
			granule := le.Uint64(page[6:])
			if granule < last || granule > Rate*24*3600 || len(body) == 0 {
				break
			}
			last = granule
		}
		if page[5]&4 != 0 {
			break
		}
	}
	if last <= skip {
		return result, errors.New("no complete Opus audio pages")
	}
	result.Bytes = info.Size()
	result.DurationSeconds = float64(last-skip) / Rate
	return result, nil
}
