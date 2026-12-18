//go:build gio && !yakker_portable

package main

import (
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"reflect"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
	"github.com/joega/yakker/internal/recording"
)

const (
	mediaPath dbus.ObjectPath = "/org/mpris/MediaPlayer2"
	rootIF                    = "org.mpris.MediaPlayer2"
	playerIF                  = rootIF + ".Player"
	mediaName                 = rootIF + ".Yakker"
)

type values = map[string]dbus.Variant
type mediaBus struct {
	tray  *linuxTray
	bus   *dbus.Conn
	queue chan func()
	panel *panel
	mu    sync.RWMutex
	state map[string]values
	last  recording.Snapshot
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
func (t transport) Play() *dbus.Error                     { return t.m.dispatch(func(p *panel) { p.setPlaying(true) }) }
func (t transport) Pause() *dbus.Error                    { return t.m.dispatch(func(p *panel) { p.setPlaying(false) }) }
func (t transport) Stop() *dbus.Error                     { return t.m.dispatch((*panel).stopAudio) }
func (t transport) Next() *dbus.Error                     { return t.step(1) }
func (t transport) Previous() *dbus.Error                 { return t.step(-1) }
func (t transport) step(n int) *dbus.Error                { return t.m.dispatch(func(p *panel) { p.stepStation(n) }) }
func (t transport) SeekRelative(offset int64) *dbus.Error { return t.seek("", offset) }
func (t transport) SetPosition(track dbus.ObjectPath, pos int64) *dbus.Error {
	return t.seek(track, pos)
}
func (t transport) seek(track dbus.ObjectPath, us int64) *dbus.Error {
	return t.m.dispatch(func(p *panel) {
		state := p.mediaTrack()
		if track != "" && track != trackPath(state.key) {
			return
		}
		target, ok := state.seekTarget(track == "", us)
		if !ok {
			return
		}
		if err := p.seek(float64(target) / float64(state.length)); err != nil {
			p.check(err)
			return
		}
		_ = t.m.bus.Emit(mediaPath, playerIF+".Seeked", target)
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

func trackPath(key string) dbus.ObjectPath {
	return dbus.ObjectPath(fmt.Sprintf("/org/mpris/MediaPlayer2/track/t%x", sha256.Sum256([]byte(key))))
}
func (m *mediaBus) close() { m.bus.Close() }

func (m *mediaBus) update(state mediaState) {
	// A detached GUI no longer polls the library. Publish the lightweight
	// owner count so Quickshell sees scheduled starts and finishes too.
	if m.panel != nil && m.panel.split && m.panel.r.manager != nil {
		next := m.panel.r.manager.NoticeSnapshot(&m.last)
		m.last = next
		state.countKnown, state.recordings = true, next.ActiveCount
	}
	m.updateTray(state)
	status := "Stopped"
	meta := values{}
	v := dbus.MakeVariant
	if state.countKnown {
		meta["yakker:recordings"] = v(int32(state.recordings))
	}
	if !state.saved {
		meta["yakker:station"] = v(state.station)
	}
	if state.playing {
		status = "Playing"
		if state.paused {
			status = "Paused"
		}
		meta["mpris:trackid"] = v(trackPath(state.key))
		meta["xesam:title"] = v(state.title)
		if state.saved {
			meta["mpris:length"] = v(state.length)
		} else if state.title != state.station {
			meta["xesam:artist"] = v([]string{state.station})
		}
	}
	next := values{
		"Metadata": v(meta), "PlaybackStatus": v(status), "CanPlay": v(true), "CanPause": v(state.playing),
		"CanControl": v(true), "CanSeek": v(state.length > 0), "CanGoNext": v(state.canChange), "CanGoPrevious": v(state.canChange),
		"Rate": v(state.speed), "MinimumRate": v(state.speed), "MaximumRate": v(state.speed),
		"Volume": v(state.volume), "Position": v(state.position),
	}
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

func startMedia(p *panel) mediaPublisher {
	if p.remote != nil || *bench || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return nil
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil
	}
	v := dbus.MakeVariant
	split := p.wantsBackground()
	m := &mediaBus{bus: bus, panel: p, queue: p.events, state: map[string]values{rootIF: {"CanQuit": v(split), "CanRaise": v(split), "HasTrackList": v(false), "Identity": v("Yakker"), "DesktopEntry": v(desktopID), "SupportedUriSchemes": v([]string{}), "SupportedMimeTypes": v([]string{})}}}
	m.update(p.mediaTrack())
	t := transport{m}
	node := introspect.Node{Name: string(mediaPath), Interfaces: []introspect.Interface{prop.IntrospectData}}
	for name, props := range m.state {
		i := introspect.Interface{Name: name}
		if name == rootIF && split {
			i.Methods = introspect.Methods(mediaRoot{m})
		}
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
	if split {
		// A bus client can call Quit as soon as either name is visible.
		// Publish the initial hidden state and wake channel atomically.
		p.ui.Lock()
		defer p.ui.Unlock()
		if err := bus.Export(mediaRoot{m}, mediaPath, rootIF); err != nil {
			bus.Close()
			return nil
		}
	}
	if reply, err := bus.RequestName(mediaName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		bus.Close()
		return nil
	}
	if split {
		if reply, err := bus.RequestName(ownerName(p.dataDir), dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			bus.Close()
			return nil
		}
		p.split = true
		p.hidden = *backgroundStart
		p.wake = make(chan struct{}, 1)
		if !*widgetOwner {
			m.startTray()
		}
	}
	return m
}
