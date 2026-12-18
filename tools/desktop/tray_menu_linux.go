//go:build gio && !yakker_portable

package main

import (
	"slices"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

// DBusMenu's wire layout is (ia{sv}av). Stable IDs let a host retain
// its selection across playback and window state changes.
const (
	menuRoot int32 = iota
	menuShow
	menuPlay
	menuPrevious
	menuNext
	menuStop
	menuQuit
	menuCount
)

type menuLayout struct {
	ID       int32
	Props    values
	Children []dbus.Variant
}
type menuProps struct {
	ID    int32
	Props values
}
type menuEvent struct {
	ID   int32
	Name string
	Data dbus.Variant
	Time uint32
}
type menuEntry struct {
	label   string
	enabled bool
}
type linuxMenu struct {
	m       *mediaBus
	mu      sync.RWMutex
	rev     uint32
	entries [menuCount]menuEntry
}

func (a *linuxMenu) update(playing, active, canChange, hidden, canQuit bool) {
	toggle := "Play"
	if playing {
		toggle = "Pause"
	}
	quit := "Quit Yakker"
	if !hidden {
		quit = "Close window to quit"
	} else if !canQuit {
		quit = "Stop recording to quit"
	}
	next := [menuCount]menuEntry{
		menuShow:     {"Show Yakker", hidden},
		menuPlay:     {toggle, true},
		menuPrevious: {"Previous station", canChange},
		menuNext:     {"Next station", canChange},
		menuStop:     {"Stop playback", active},
		menuQuit:     {quit, hidden && canQuit},
	}
	a.mu.Lock()
	if a.entries == next {
		a.mu.Unlock()
		return
	}
	a.entries = next
	a.rev++
	rev := a.rev
	a.mu.Unlock()
	_ = a.m.bus.Emit(menuPath, menuIF+".LayoutUpdated", rev, menuRoot)
}

func (e menuEntry) props(names []string) values {
	out := values{}
	add := func(k string, v any) {
		if len(names) == 0 || slices.Contains(names, k) {
			out[k] = dbus.MakeVariant(v)
		}
	}
	if e.label == "" {
		add("children-display", "submenu")
	} else {
		add("label", e.label)
		add("enabled", e.enabled)
		add("visible", true)
	}
	return out
}

func (a *linuxMenu) GetLayout(id, depth int32, names []string) (uint32, menuLayout, *dbus.Error) {
	if id < 0 || id >= menuCount {
		return 0, menuLayout{}, prop.ErrInvalidArg
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := menuLayout{ID: id, Props: a.entries[id].props(names)}
	if id == menuRoot && depth != 0 {
		for n := menuShow; n < menuCount; n++ {
			out.Children = append(out.Children, dbus.MakeVariant(menuLayout{ID: n, Props: a.entries[n].props(names)}))
		}
	}
	return a.rev, out, nil
}

func (a *linuxMenu) GetGroupProperties(ids []int32, names []string) ([]menuProps, *dbus.Error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	var out []menuProps
	for n, e := range a.entries {
		if len(ids) == 0 || slices.Contains(ids, int32(n)) {
			out = append(out, menuProps{int32(n), e.props(names)})
		}
	}
	return out, nil
}
func (a *linuxMenu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	_, row, err := a.GetLayout(id, 0, []string{name})
	if err != nil {
		return dbus.Variant{}, err
	}
	v, ok := row.Props[name]
	if !ok {
		return dbus.Variant{}, prop.ErrPropNotFound
	}
	return v, nil
}

func (a *linuxMenu) Event(id int32, name string, data dbus.Variant, timestamp uint32) *dbus.Error {
	if id < 0 || id >= menuCount {
		return prop.ErrInvalidArg
	}
	if name != "clicked" {
		return nil
	}
	a.mu.RLock()
	enabled := a.entries[id].enabled
	a.mu.RUnlock()
	if !enabled {
		return prop.ErrInvalidArg
	}
	t := transport{a.m}
	switch id {
	case menuShow:
		return mediaRoot{a.m}.Raise()
	case menuPlay:
		return t.PlayPause()
	case menuPrevious:
		return t.Previous()
	case menuNext:
		return t.Next()
	case menuStop:
		return t.Stop()
	case menuQuit:
		return mediaRoot{a.m}.Quit()
	}
	return prop.ErrInvalidArg
}
func (a *linuxMenu) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	var failed []int32
	for _, e := range events {
		if a.Event(e.ID, e.Name, e.Data, e.Time) != nil {
			failed = append(failed, e.ID)
		}
	}
	return failed, nil
}
func (*linuxMenu) AboutToShow(id int32) (bool, *dbus.Error)                     { return false, nil }
func (*linuxMenu) AboutToShowGroup(ids []int32) ([]int32, []int32, *dbus.Error) { return nil, nil, nil }
