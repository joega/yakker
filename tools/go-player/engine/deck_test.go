package engine

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestDeckTransitionsAndCompletion(t *testing.T) {
	const length = Rate/5 + 33
	path := savedTone(t, length, false)
	good := func() (string, error) { return path, nil }
	missing := func() (string, error) { return "", errors.New("removed") }
	parts := []Part{{"first", length, good}, {"gone", length, missing}, {"last", length, good}}
	for _, speed := range []float64{1, 1.5} {
		var d Deck
		if err := d.Play(parts, 0, speed, true); err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		select {
		case <-d.queue.done:
		case <-time.After(time.Second):
			t.Fatal("queue did not fill")
		}
		out := make([]byte, 4*(2*length+100))
		d.Render(out, 100)
		if !bytes.Equal(out, make([]byte, len(out))) || d.Head().Frame != 0 {
			t.Fatal("pause advanced")
		}
		d.Pause(false)
		size := int(float64(length)/speed + .5)
		d.Render(out[:4*(size+31)], 100)
		h, ids, warnings := d.Drain()
		if !slices.Equal(ids, []string{"first"}) || len(warnings) != 1 || h.ID != "last" || h.Speed != speed || h.Frame == 0 {
			t.Fatal(h, ids, warnings)
		}
		if bytes.Equal(out[size*4:(size+31)*4], make([]byte, 31*4)) {
			t.Fatal("silence at part transition")
		}
		d.Render(out[4*(size+31):], 100)
		h, ids, _ = d.Drain()
		if !h.Completed || !h.Paused || !slices.Equal(ids, []string{"last"}) {
			t.Fatal(h, ids)
		}
		if !bytes.Equal(out[:size*4], out[size*4:2*size*4]) {
			t.Fatal("duplicated or dropped samples at boundary")
		}
	}
}

func TestDeckRapidReplacement(t *testing.T) {
	path := savedTone(t, Rate*2, false)
	parts := []Part{{"test", Rate * 2, func() (string, error) { return path, nil }}}
	var d Deck
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1024)
		for range 500 {
			d.Render(buf, 50)
			time.Sleep(time.Microsecond)
		}
	}()
	for i := range 12 {
		if err := d.Play(parts, int64(i*451), 1.25, false); err != nil {
			t.Fatal(err)
		}
		d.Pause(true)
		d.Drain()
	}
	d.Close()
	<-done
}
