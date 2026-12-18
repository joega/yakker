package engine

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestFrozenLiveTransfer(t *testing.T) {
	p := newTestPlayer(t, 6)
	feed(t, p, 7)
	for _, bounds := range [][2]int64{
		{Rate + 31, 5 * Rate},      // packets only, after wrapping
		{2*Rate + 71, 7*Rate - 29}, // packet/PCM boundary
		{5*Rate + 13, 7 * Rate},    // PCM only
	} {
		a, err := p.Freeze(bounds[0], bounds[1])
		if err != nil {
			t.Fatal(err)
		}
		data, err := a.MarshalLive()
		if err != nil {
			t.Fatal(bounds, err)
		}
		b, err := UnmarshalLive(data)
		if err != nil {
			t.Fatal(bounds, err)
		}
		clear(data)
		want, err := a.Samples(t.Context(), 0, a.Frames())
		if err != nil {
			t.Fatal(err)
		}
		got, err := b.Samples(t.Context(), 0, b.Frames())
		if err != nil || !slices.Equal(got, want) {
			t.Fatal("changed samples", bounds, err)
		}
	}
}

func TestFrozenLiveTransferBounds(t *testing.T) {
	a := &FrozenAudio{frames: 1, tail: []int16{-1, 1}}
	data, err := a.MarshalLive()
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, data[:liveHeader-1], data[:len(data)-1], append(slices.Clone(data), 0)} {
		if _, err := UnmarshalLive(bad); err == nil {
			t.Fatal("accepted invalid message length", len(bad))
		}
	}
	for _, offset := range []int{0, 4, 8, 12} {
		bad := slices.Clone(data)
		binary.LittleEndian.PutUint32(bad[offset:], ^uint32(0))
		if _, err := UnmarshalLive(bad); err == nil {
			t.Fatal("accepted invalid header field", offset)
		}
	}
	a.tail = nil
	a.sizes = []uint16{1}
	a.packets = make([]byte, len(packet{}))
	if _, err := a.MarshalLive(); err == nil {
		t.Fatal("accepted variable packet size")
	}
}
