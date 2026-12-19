package engine

import "testing"

func TestPausedHistoryExpiry(t *testing.T) {
	for _, disk := range []bool{false, true} {
		p, err := New(1)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		if disk {
			if err := p.UseDiskHistory(t.TempDir()); err != nil {
				t.Fatal(err)
			}
		}
		appendFrames := func(n int) {
			t.Helper()
			if err := p.Append(make([]int16, n*2)); err != nil {
				t.Fatal(err)
			}
		}
		appendFrames(2 * Rate)
		if p.HistoryExpired() {
			t.Fatal("normal roll produced a pause warning")
		}
		p.SeekFrames(Rate)
		p.Pause(true)
		appendFrames(Rate)
		if p.HistoryExpired() {
			t.Fatal("reported expiration before overwrite")
		}
		appendFrames(block)
		if !p.HistoryExpired() || !p.HistoryExpired() {
			t.Fatal("missing persistent warning")
		}
		end, pos, _ := p.Stats()
		if pos != end-Rate {
			t.Fatal("incorrect oldest position", pos)
		}
		p.SeekFrames(block)
		if p.HistoryExpired() {
			t.Fatal("seek did not acknowledge displacement")
		}
		appendFrames(2 * block)
		if !p.HistoryExpired() {
			t.Fatal("second overwrite was missed")
		}
		p.Pause(false)
		if p.HistoryExpired() {
			t.Fatal("resume did not acknowledge displacement")
		}
		p.Pause(true)
		appendFrames(Rate)
		p.Live()
		if p.HistoryExpired() {
			t.Fatal("live did not clear displacement")
		}
	}
}
