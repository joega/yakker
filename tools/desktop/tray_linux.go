//go:build gio && !yakker_portable

package main

import (
	"context"
	"fmt"
	"html"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	watcherIF                   = "org.kde.StatusNotifierWatcher"
	watcherPath dbus.ObjectPath = "/StatusNotifierWatcher"
	itemIF                      = "org.kde.StatusNotifierItem"
	itemPath    dbus.ObjectPath = "/StatusNotifierItem"
	menuIF                      = "com.canonical.dbusmenu"
	menuPath    dbus.ObjectPath = "/Menu"
)

type linuxTray struct {
	m     *mediaBus
	props *prop.Properties
	menu  linuxMenu
	tip   string
}

type trayPixmap struct {
	Width, Height int32
	ARGB          []byte
}

type trayTip struct {
	Icon               string
	Pixmaps            []trayPixmap
	Title, Description string
}

// Render the six strokes from yakker.svg in StatusNotifierItem's network
// byte order. Standalone AppImages need no installed icon theme or SVG parser.
func trayIcon() []trayPixmap {
	const size = 64
	pixels := make([]byte, 4*size*size)
	for y := range size {
		for x := range size {
			dx, dy := max(0, 15-x, x-48), max(0, 15-y, y-48)
			if dx*dx+dy*dy > 14*14 {
				continue
			}
			pixel := pixels[(y*size+x)*4:][:4]
			copy(pixel, []byte{255, 16, 20, 30})
			for i, h := range [...]int{3, 11, 17, 8, 14, 4} {
				dx, dy = x-(12+8*i), max(0, 32-y-h, y-32-h)
				if dx*dx+dy*dy <= 4 {
					copy(pixel, []byte{255, 124, 228, 197})
					break
				}
			}
		}
	}
	return []trayPixmap{{size, size, pixels}}
}

func (m *mediaBus) exportTrayObject(path dbus.ObjectPath, iface string, object any, props map[string]*prop.Prop, signals ...introspect.Signal) (*prop.Properties, error) {
	if err := m.bus.Export(object, path, iface); err != nil {
		return nil, err
	}
	p, err := prop.Export(m.bus, path, prop.Map{iface: props})
	if err != nil {
		return nil, err
	}
	node := introspect.Node{Name: string(path), Interfaces: []introspect.Interface{prop.IntrospectData,
		{Name: iface, Methods: introspect.Methods(object), Properties: p.Introspection(iface), Signals: signals},
	}}
	return p, m.bus.Export(introspect.NewIntrospectable(&node), path, "org.freedesktop.DBus.Introspectable")
}

func (m *mediaBus) startTray() {
	t := &linuxTray{m: m}
	t.menu.m = m
	_, err := m.exportTrayObject(menuPath, menuIF, &t.menu, map[string]*prop.Prop{
		"Version": {Value: uint32(3)}, "TextDirection": {Value: "ltr"}, "Status": {Value: "normal"}, "IconThemePath": {Value: []string{}},
	}, introspect.Signal{Name: "LayoutUpdated", Args: []introspect.Arg{{Type: "u"}, {Type: "i"}}})
	if err != nil {
		return
	}
	t.props, err = m.exportTrayObject(itemPath, itemIF, t, map[string]*prop.Prop{
		"Category": {Value: "ApplicationStatus"}, "Id": {Value: "yakker"}, "Title": {Value: "Yakker"}, "Status": {Value: "Active"},
		"WindowId": {Value: int32(0)}, "ItemIsMenu": {Value: false}, "Menu": {Value: menuPath},
		"IconName": {Value: ""}, "IconThemePath": {Value: ""}, "IconPixmap": {Value: trayIcon()},
		"OverlayIconName": {Value: ""}, "OverlayIconPixmap": {Value: []trayPixmap{}},
		"AttentionIconName": {Value: ""}, "AttentionIconPixmap": {Value: []trayPixmap{}}, "AttentionMovieName": {Value: ""},
		"ToolTip": {Value: trayTip{Title: "Yakker"}},
	}, introspect.Signal{Name: "NewToolTip"})
	if err != nil {
		return
	}
	m.tray = t
	m.updateTray(m.panel.mediaTrack())
	go t.watch()
}

// A shell can start after Yakker, or restart while the window is closed.
// Use the same connection as MPRIS so shutdown unregisters both objects.
func (t *linuxTray) watch() {
	bus := t.m.bus
	changes := make(chan *dbus.Signal, 8)
	bus.Signal(changes)
	defer bus.RemoveSignal(changes)
	const daemon = "org.freedesktop.DBus"
	if err := bus.AddMatchSignal(dbus.WithMatchSender(daemon), dbus.WithMatchInterface(daemon), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, watcherIF)); err != nil {
		return
	}
	register := func() {
		ctx, cancel := context.WithTimeout(bus.Context(), 3*time.Second)
		defer cancel()
		// A path registers under the caller's unique bus name.
		bus.Object(watcherIF, watcherPath).CallWithContext(ctx, watcherIF+".RegisterStatusNotifierItem", dbus.FlagNoAutoStart, string(itemPath))
	}
	register()
	for sig := range changes {
		if sig.Sender == daemon && sig.Name == daemon+".NameOwnerChanged" && len(sig.Body) == 3 && sig.Body[0] == watcherIF && sig.Body[2] != "" {
			register()
		}
	}
}

func (m *mediaBus) updateTray(s mediaState) {
	t := m.tray
	if t == nil {
		return
	}
	playing := s.playing && !s.paused
	status := "Stopped"
	if playing {
		status = "Playing"
	} else if s.playing {
		status = "Paused"
	}
	title := s.station
	if s.playing {
		title = s.title
	}
	tip := status + " · " + title
	if s.recordings > 0 {
		tip += fmt.Sprintf(" · Recording (%d)", s.recordings)
	}
	if tip != t.tip {
		t.tip = tip
		t.props.SetMust(itemIF, "ToolTip", trayTip{Title: "Yakker", Description: html.EscapeString(tip)})
		_ = m.bus.Emit(itemPath, itemIF+".NewToolTip")
	}
	t.menu.update(playing, s.playing, s.canChange, m.panel.hidden, m.panel.managed || s.recordings == 0)
}

func (t *linuxTray) Activate(x, y int32) *dbus.Error          { return mediaRoot{t.m}.Raise() }
func (t *linuxTray) SecondaryActivate(x, y int32) *dbus.Error { return transport{t.m}.PlayPause() }

// Hosts normally render the exported menu. Give hosts without a menu
// renderer access to the full controls instead.
func (t *linuxTray) ContextMenu(x, y int32) *dbus.Error { return t.Activate(x, y) }
func (t *linuxTray) Scroll(delta int32, orientation string) *dbus.Error {
	if delta == 0 || orientation != "vertical" {
		return nil
	}
	step := 5
	if delta < 0 {
		step = -step
	}
	return t.m.dispatch(func(p *panel) { p.gain(max(0, min(100, p.volume+step))) })
}
