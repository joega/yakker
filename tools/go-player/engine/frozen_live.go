package engine

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// The live ring uses fixed-size Opus packets. A clip transfer needs only its
// frame bounds, those packets (including decoder preroll), and the stereo PCM
// tail. Variable-sized packets from saved files stay local to the editor.
const liveHeader = 16

var errLiveSnapshot = errors.New("invalid live audio snapshot")

func livePacketCount(frames, skip, tail int64) (int, error) {
	if frames < 1 || frames > 120*Rate || tail < 0 || tail > min(frames, recent) ||
		skip < 0 || skip >= (preroll+1)*block || (tail == frames && skip != 0) {
		return 0, errLiveSnapshot
	}
	return int((frames - tail + skip + block - 1) / block), nil
}

// MarshalLive encodes a snapshot from Player.Freeze for a sibling GUI process.
func (a *FrozenAudio) MarshalLive() ([]byte, error) {
	tail := int64(len(a.tail) / 2)
	count, err := livePacketCount(a.frames, a.skip, tail)
	if err != nil || len(a.tail)%2 != 0 || len(a.sizes) != count || len(a.packets) != count*len(packet{}) {
		return nil, errLiveSnapshot
	}
	for _, n := range a.sizes {
		if int(n) != len(packet{}) {
			return nil, errLiveSnapshot
		}
	}
	data := make([]byte, liveHeader+len(a.packets)+2*len(a.tail))
	copy(data, "YKL1")
	binary.LittleEndian.PutUint32(data[4:], uint32(a.frames))
	binary.LittleEndian.PutUint32(data[8:], uint32(a.skip))
	binary.LittleEndian.PutUint32(data[12:], uint32(tail))
	copy(data[liveHeader:], a.packets)
	_, err = binary.Encode(data[liveHeader+len(a.packets):], binary.LittleEndian, a.tail)
	return data, err
}

// UnmarshalLive verifies all bounds before allocating or exposing packet
// lengths to the native decoder. The result owns its bytes.
func UnmarshalLive(data []byte) (*FrozenAudio, error) {
	if len(data) < liveHeader || string(data[:4]) != "YKL1" {
		return nil, errLiveSnapshot
	}
	frames := int64(binary.LittleEndian.Uint32(data[4:]))
	skip := int64(binary.LittleEndian.Uint32(data[8:]))
	tail := int64(binary.LittleEndian.Uint32(data[12:]))
	count, err := livePacketCount(frames, skip, tail)
	end := liveHeader + count*len(packet{})
	if err != nil || int64(len(data)-end) != 4*tail {
		return nil, errLiveSnapshot
	}
	a := &FrozenAudio{
		frames: frames, skip: skip, packets: bytes.Clone(data[liveHeader:end]),
		sizes: make([]uint16, count), tail: make([]int16, tail*2),
	}
	for i := range a.sizes {
		a.sizes[i] = uint16(len(packet{}))
	}
	if _, err := binary.Decode(data[end:], binary.LittleEndian, a.tail); err != nil {
		return nil, err
	}
	return a, nil
}
