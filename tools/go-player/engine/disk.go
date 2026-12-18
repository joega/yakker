package engine

import (
	"errors"
	"hash/crc32"
	"os"
)

type packetPage = [pageSize]packet

const pageBytes = pageSize * len(packet{})

// One producer writes complete pages. A separate reader warms the pages
// around the playback cursor. All metadata is protected by Player.mu.
type diskHistory struct {
	file       *os.File
	checksums  []uint32
	failed     bool
	wake       chan struct{}
	stop, done chan struct{}
	hot        [3]struct {
		number int64
		data   *packetPage
	}
}

// UseDiskHistory is for a newly created continuous rewind player, before
// starting playback. An unavailable cache leaves the memory ring intact.
func (p *Player) UseDiskHistory(dir string) error {
	if p.end != 0 || p.disk != nil || p.peaks != nil || p.liveOnly || dir == "" {
		return errors.New("invalid disk history setup")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "yakker-rewind-*")
	if err != nil {
		return err
	}
	// No named audio persists after a crash. Never write until unlinked.
	if err = os.Remove(f.Name()); err != nil {
		f.Close()
		return err
	}
	// Leave an extra page so starting a new page cannot overwrite a
	// partially retained page (including the decoder's warm-up samples).
	p.packets = newHistory((len(p.packets.pages) + 1) * pageSize)
	p.disk = &diskHistory{
		file: f, checksums: make([]uint32, len(p.packets.pages)),
		wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
	}
	go p.readAhead()
	return nil
}

func (p *Player) page(number int64) *packetPage {
	if data := p.packets.pages[number%int64(len(p.packets.pages))]; data != nil {
		return data
	}
	if d := p.disk; d != nil {
		c := d.hot[number%3]
		if c.number == number {
			return c.data
		}
	}
	return nil
}

func (p *Player) packetAt(index int64) *packet {
	if p.disk == nil {
		return p.packets.at(index)
	}
	data := p.page(index / pageSize)
	if data == nil {
		return nil
	}
	return &data[index%pageSize]
}

func (p *Player) spill(number int64, data *packetPage) {
	d := p.disk
	slot := number % int64(len(p.packets.pages))
	var buf [pageBytes]byte
	for i := range data {
		copy(buf[i*len(packet{}):], data[i][:])
	}
	sum := crc32.ChecksumIEEE(buf[:])
	_, err := d.file.WriteAt(buf[:], slot*int64(pageBytes))
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil || d.failed {
		d.failed = true
		return
	}
	// Keep a page that's currently playing, even if the disk is slow.
	if p.cursor/(block*pageSize) == number {
		c := &d.hot[number%3]
		c.number, c.data = number, data
	}
	d.checksums[slot] = sum
	p.packets.pages[slot] = nil
}

// HistoryFloor excludes audio discarded on a storage failure.
func (p *Player) HistoryFloor() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.floor
}

func (p *Player) playbackPages() (first, current, last int64) {
	first = max(p.reader.minimum, (p.cursor+p.delay)/block-preroll) / pageSize
	current = (p.cursor + p.delay) / (block * pageSize)
	last = min(current+1, (p.end-1)/(block*pageSize))
	return
}

// Called under mu. A cold seek may briefly output silence, but the
// callback never waits on I/O or advances past unheard samples.
func (p *Player) warm() bool {
	d := p.disk
	if d == nil || p.cursor >= p.end-recent {
		return true
	}
	first, current, last := p.playbackPages()
	for n := first; n <= last; n++ {
		if p.page(n) == nil {
			select {
			case d.wake <- struct{}{}:
			default:
			}
			return n > current
		}
	}
	return true
}

func (p *Player) readAhead() {
	d := p.disk
	defer close(d.done)
	var buf [pageBytes]byte
	for {
		select {
		case <-d.stop:
			return
		case <-d.wake:
		}
		p.mu.Lock()
		if p.cursor < p.end-recent {
			first, _, last := p.playbackPages()
			for n := first; n <= last; n++ {
				if p.page(n) != nil {
					continue
				}
				if err := p.readPage(n, buf[:]); err != nil {
					// Ignore a speculative read or a seek superseded during I/O.
					lo, hi, _ := p.playbackPages()
					if p.cursor >= p.end-recent || n < lo || n > hi {
						continue
					}
					// I/O failure: keep live playback and build fresh history in RAM.
					d.failed = true
					p.floor = p.end
					p.cursor = p.end
					p.reader.index = -1
					p.reader.minimum = p.end / block
					break
				}
				data := new(packetPage)
				for i := range data {
					copy(data[i][:], buf[i*len(packet{}):])
				}
				c := &d.hot[n%3]
				c.number, c.data = n, data
			}
		}
		p.mu.Unlock()
	}
}

// The producer may wrap while ReadAt runs. Reject a recycled physical slot.
func (p *Player) readPage(n int64, buf []byte) error {
	count := int64(len(p.packets.pages))
	slot := n % count
	// Snapshot the checksum before releasing the lock. A readable page
	// can still be corrupt, leaving the decoder stuck on a bad packet.
	want := p.disk.checksums[slot]
	p.mu.Unlock()
	_, err := p.disk.file.ReadAt(buf, slot*int64(pageBytes))
	if err == nil && crc32.ChecksumIEEE(buf) != want {
		err = errors.New("damaged rewind page")
	}
	p.mu.Lock()
	if p.end/(block*pageSize) >= n+count || p.packets.pages[slot] != nil {
		return errors.New("rewind page expired")
	}
	return err
}
