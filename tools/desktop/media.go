//go:build gio

package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"math"
	"os"
	"reflect"
	"runtime/debug"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	mediaPath dbus.ObjectPath = "/org/mpris/MediaPlayer2"
	rootIF                    = "org.mpris.MediaPlayer2"
	playerIF                  = rootIF + ".Player"
	mediaName                 = rootIF + ".Yakker"
)

var diagnostics = flag.Bool("diagnostics", false, "write live frame counters to stdout every five seconds")

type values = map[string]dbus.Variant
type mediaBus struct {
	bus   *dbus.Conn
	queue chan func()
	panel *panel
	mu    sync.RWMutex
	state map[string]values
}
type transport struct{ m *mediaBus }

func (m *mediaBus) dispatch(fn func(*panel)) *dbus.Error {
	select {
	case m.queue <- func() { fn(m.panel) }:
		return nil
	default:
		return dbus.NewError("org.freedesktop.DBus.Error.LimitsExceeded", nil)
	}
}
func (t transport) PlayPause() *dbus.Error {
	return t.m.dispatch(func(p *panel) { p.check(p.toggle()) })
}
func (t transport) Play() *dbus.Error {
	return t.m.dispatch(func(p *panel) {
		if p.read().play == "Play" {
			p.check(p.toggle())
		}
	})
}
func (t transport) Pause() *dbus.Error {
	return t.m.dispatch(func(p *panel) {
		if p.read().play == "Pause" {
			p.check(p.toggle())
		}
	})
}
func (t transport) Stop() *dbus.Error     { return t.m.dispatch((*panel).stopAudio) }
func (t transport) Next() *dbus.Error     { return t.step(1) }
func (t transport) Previous() *dbus.Error { return t.step(-1) }
func (t transport) step(n int) *dbus.Error {
	return t.m.dispatch(func(p *panel) {
		if p.cut != nil {
			p.status = "Close the clip editor before tuning"
			return
		}
		count := len(p.r.stations)
		p.check(p.tune((p.index + count + n) % count))
	})
}
func (t transport) SeekRelative(offset int64) *dbus.Error { return t.seek("", offset) }
func (t transport) SetPosition(track dbus.ObjectPath, pos int64) *dbus.Error {
	return t.seek(track, pos)
}
func (t transport) seek(track dbus.ObjectPath, us int64) *dbus.Error {
	return t.m.dispatch(func(p *panel) {
		id, _, pos, length, _ := p.mediaTrack()
		if length <= 0 {
			return
		}
		if track == "" {
			us = pos + max(-pos, min(us, length-pos))
		} else if id != track || us < 0 || us > length {
			return
		}
		if err := p.seek(float64(us) / float64(length)); err != nil {
			p.check(err)
			return
		}
		_ = t.m.bus.Emit(mediaPath, playerIF+".Seeked", us)
	})
}

func (m *mediaBus) GetAll(iface string) (values, *dbus.Error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if v, ok := m.state[iface]; ok {
		return v, nil
	}
	return nil, prop.ErrIfaceNotFound
}
func (m *mediaBus) Get(iface, key string) (dbus.Variant, *dbus.Error) {
	state, err := m.GetAll(iface)
	if err != nil {
		return dbus.Variant{}, err
	}
	v, ok := state[key]
	if !ok {
		return v, prop.ErrPropNotFound
	}
	return v, nil
}
func (m *mediaBus) Set(iface, key string, v dbus.Variant) *dbus.Error {
	if iface != playerIF || key != "Volume" {
		return prop.ErrReadOnly
	}
	n, ok := v.Value().(float64)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
		return prop.ErrInvalidArg
	}
	return m.dispatch(func(p *panel) {
		p.gain(int(max(0, min(n, 1))*100 + .5))
		if p.muted {
			p.mute()
		}
	})
}

func micros(n int64) int64 { return n * 1000000 / sampleRate }
func (p *panel) mediaTrack() (dbus.ObjectPath, string, int64, int64, float64) {
	key, title := p.r.current.ID, p.r.current.Name
	var pos, length int64
	speed := 1.0
	if h := p.l.deck.Head(); h.ID != "" {
		key = "saved/" + h.ID
		pos, length, speed = h.Frame, h.Length, h.Speed
		for _, r := range p.l.items {
			if r.ID == h.ID {
				title = r.Label
				break
			}
		}
		if p.l.clip {
			for _, c := range p.snapshot.Clips {
				if c.ID == h.ID {
					title = c.Title
					break
				}
			}
		}
	} else if p.p != nil {
		end, frame, _ := p.p.Stats()
		length = p.available(end)
		pos = max(0, length-(end-frame))
		if program := p.program.Load(); program != nil && *program != "" {
			title = *program
		}
	}
	return dbus.ObjectPath(fmt.Sprintf("/org/mpris/MediaPlayer2/track/t%x", sha256.Sum256([]byte(key)))), title, micros(pos), micros(length), speed
}

func (m *mediaBus) update() {
	p := m.panel
	id, title, pos, length, speed := p.mediaTrack()
	status := "Stopped"
	meta := values{}
	v := dbus.MakeVariant
	// Extra keys let the companion show a capture even when playback is
	// stopped. Deliberately omit stream URLs, library paths and schedule names.
	if p.snapshot != nil && !p.serviceDown {
		meta["yakker:recordings"] = v(int32(p.snapshot.ActiveCount))
	}
	if p.l.deck.Head().ID == "" {
		meta["yakker:station"] = v(p.r.current.Name)
	}
	if p.p != nil {
		status = "Playing"
		if h := p.l.deck.Head(); (h.ID == "" && p.paused) || (h.ID != "" && (h.Paused || h.Completed)) {
			status = "Paused"
		}
		meta["mpris:trackid"] = v(id)
		meta["xesam:title"] = v(title)
		if p.l.deck.Head().ID != "" {
			meta["mpris:length"] = v(length)
		} else if title != p.r.current.Name {
			meta["xesam:artist"] = v([]string{p.r.current.Name})
		}
	}
	volume := float64(p.volume) / 100
	if p.muted {
		volume = 0
	}
	next := values{"Metadata": v(meta), "PlaybackStatus": v(status), "CanPlay": v(true), "CanPause": v(p.p != nil), "CanControl": v(true), "CanSeek": v(length > 0), "CanGoNext": v(p.cut == nil), "CanGoPrevious": v(p.cut == nil), "Rate": v(speed), "MinimumRate": v(speed), "MaximumRate": v(speed), "Volume": v(volume), "Position": v(pos)}
	m.mu.Lock()
	old := m.state[playerIF]
	m.state[playerIF] = next
	m.mu.Unlock()
	if old == nil {
		return
	}
	changed := values{}
	for key, value := range next {
		if key != "Position" && !reflect.DeepEqual(value, old[key]) {
			changed[key] = value
		}
	}
	if len(changed) > 0 {
		_ = m.bus.Emit(mediaPath, "org.freedesktop.DBus.Properties.PropertiesChanged", playerIF, changed, []string{})
	}
}

func startMedia(p *panel) *mediaBus {
	if *bench || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return nil
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil
	}
	v := dbus.MakeVariant
	m := &mediaBus{bus: bus, panel: p, queue: p.events, state: map[string]values{rootIF: {"CanQuit": v(false), "CanRaise": v(false), "HasTrackList": v(false), "Identity": v("Yakker"), "DesktopEntry": v(desktopID), "SupportedUriSchemes": v([]string{}), "SupportedMimeTypes": v([]string{})}}}
	m.update()
	t := transport{m}
	node := introspect.Node{Name: string(mediaPath), Interfaces: []introspect.Interface{prop.IntrospectData}}
	for name, props := range m.state {
		i := introspect.Interface{Name: name}
		if name == playerIF {
			i.Methods = introspect.Methods(t)
			for j := range i.Methods {
				if i.Methods[j].Name == "SeekRelative" {
					i.Methods[j].Name = "Seek"
				}
			}
			i.Signals = []introspect.Signal{{Name: "Seeked", Args: []introspect.Arg{{Type: "x"}}}}
		}
		for key, val := range props {
			access := "read"
			if key == "Volume" {
				access = "readwrite"
			}
			i.Properties = append(i.Properties, introspect.Property{Name: key, Type: val.Signature().String(), Access: access})
		}
		node.Interfaces = append(node.Interfaces, i)
	}
	for name, obj := range map[string]any{"org.freedesktop.DBus.Properties": m, playerIF: t, "org.freedesktop.DBus.Introspectable": introspect.NewIntrospectable(&node)} {
		if err := bus.ExportWithMap(obj, map[string]string{"SeekRelative": "Seek"}, mediaPath, name); err != nil {
			bus.Close()
			return nil
		}
	}
	if reply, err := bus.RequestName(mediaName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		bus.Close()
		return nil
	}
	return m
}

var trimGraphicsHeap = func() {}

// Coalesce resize bursts. The driver and Go heap both hold setup scratch
// space. Never trim on every frame, or while holding the UI mutex.
func (p *panel) reclaimDue(now time.Time) bool {
	hidden := !p.lastFrame.IsZero() && now.Sub(p.lastFrame) >= 5*time.Second
	if hidden {
		p.lastFrame = time.Time{}
	}
	if !hidden && (p.reclaimAfter.IsZero() || now.Before(p.reclaimAfter)) {
		return false
	}
	p.reclaimAfter = time.Time{}
	return true
}

// Wayland can block in eglSwapBuffers for the lifetime of a hidden
// workspace. Serialize commands with layout but never hold the player
// lock while waiting for a frame or presenting it.
func (p *panel) desktopLoop(done <-chan struct{}) {
	p.ui.Lock()
	media := startMedia(p)
	p.ui.Unlock()
	if media != nil {
		defer media.bus.Close()
	}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	var nextReport time.Time
	var pending <-chan refreshResult
	defer func() {
		if pending != nil {
			<-pending
		}
	}()
	for {
		var action func()
		var result *refreshResult
		select {
		case <-done:
			return
		case action = <-p.events:
		case value := <-pending:
			result = &value
			pending = nil
		case <-tick.C:
		}
		p.ui.Lock()
		if action != nil {
			action()
		} else if result != nil {
			p.applyRefresh(*result)
		} else {
			if p.p != nil {
				p.checkSleep()
			}
			if pending == nil && !p.changing && time.Since(p.lastRead) >= 3*time.Second {
				pending = p.requestRefresh()
			}
		}
		if media != nil {
			media.update()
		}
		reclaim := p.reclaimDue(time.Now())
		// The rewind ring has finished allocating its pages. Release temporary
		// decoder and layout storage once, keeping every retained packet.
		if p.p != nil && p.reclaimAtFrame > 0 {
			if end, _, _ := p.p.Stats(); end >= p.reclaimAtFrame {
				p.reclaimAtFrame = 0
				reclaim = true
			}
		}
		var counters [3]int64
		report := *diagnostics && p.p != nil && time.Now().After(nextReport)
		if report {
			counters[0], counters[1], counters[2] = p.p.Stats()
			nextReport = time.Now().Add(5 * time.Second)
		}
		p.ui.Unlock()
		if report {
			fmt.Printf("frames %d %d %d\n", counters[0], counters[1], counters[2])
		}
		if reclaim {
			debug.FreeOSMemory()
			trimGraphicsHeap()
		}
		if action != nil {
			p.w.Invalidate()
		}
	}
}
