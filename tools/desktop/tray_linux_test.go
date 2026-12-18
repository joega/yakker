//go:build gio && !yakker_portable

package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

type testWatcher struct{ registrations chan string }

func (w testWatcher) RegisterStatusNotifierItem(sender dbus.Sender, path string) *dbus.Error {
	if path == string(itemPath) {
		w.registrations <- string(sender)
	}
	return nil
}

// Exercise actual wire signatures on a private bus. The watcher disappears
// and returns while the owner keeps its window closed.
func TestLinuxTray(t *testing.T) {
	if os.Getenv("YAKKER_TEST_BUS") != "1" {
		t.Skip("needs private session bus")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	connect := func() *dbus.Conn {
		bus, err := dbus.ConnectSessionBus()
		must(err)
		t.Cleanup(func() { bus.Close() })
		return bus
	}
	claim := func() (*dbus.Conn, chan string) {
		bus := connect()
		incoming := make(chan string, 4)
		must(bus.Export(testWatcher{incoming}, watcherPath, watcherIF))
		reply, err := bus.RequestName(watcherIF, dbus.NameFlagDoNotQueue)
		must(err)
		if reply != dbus.RequestNameReplyPrimaryOwner {
			t.Fatal("watcher already running")
		}
		return bus, incoming
	}
	wait := func(ch chan string) string {
		select {
		case name := <-ch:
			return name
		case <-time.After(3 * time.Second):
			t.Fatal("tray did not register")
			return ""
		}
	}
	host, registrations := claim()
	p := &panel{session: &session{r: &recorder{}, volume: 98}}
	p.hidden = true
	p.wake = make(chan struct{}, 1)
	m := &mediaBus{bus: connect(), panel: p, queue: make(chan func(), 4)}
	m.startTray()
	name := wait(registrations)
	host.Close()
	host, registrations = claim()
	if wait(registrations) != name {
		t.Fatal("owner changed on watcher restart")
	}
	item := host.Object(name, itemPath)
	menu := host.Object(name, menuPath)
	var pix []trayPixmap
	must(item.StoreProperty(itemIF+".IconPixmap", &pix))
	if len(pix) != 1 || len(pix[0].ARGB) != 64*64*4 {
		t.Fatal("missing ARGB icon")
	}
	layout := func() (uint32, menuLayout) {
		var rev uint32
		var root menuLayout
		must(menu.Call(menuIF+".GetLayout", 0, int32(0), int32(-1), []string{}).Store(&rev, &root))
		if len(root.Children) != int(menuCount-1) {
			t.Fatal("wrong menu", root)
		}
		return rev, root
	}
	rev, _ := layout()
	s := mediaState{playing: true, title: "<Live>", recordings: 1, canChange: true}
	m.updateTray(s)
	next, root := layout()
	if next <= rev {
		t.Fatal("missing menu update")
	}
	var play menuLayout
	must(root.Children[menuPlay-1].Store(&play))
	if play.Props["label"].Value() != "Pause" {
		t.Fatal(play)
	}
	s.position++
	m.updateTray(s)
	if got, _ := layout(); got != next {
		t.Fatal("rebuilt menu for frame advance")
	}
	var tip trayTip
	must(item.StoreProperty(itemIF+".ToolTip", &tip))
	if !strings.Contains(tip.Description, "&lt;Live&gt; · Recording (1)") {
		t.Fatal(tip)
	}
	click := func(id int32) error {
		return menu.Call(menuIF+".Event", 0, id, "clicked", dbus.MakeVariant(int32(0)), uint32(0)).Err
	}
	if click(menuQuit) == nil || click(-1) == nil {
		t.Fatal("accepted disabled or invalid action")
	}
	must(item.Call(itemIF+".Scroll", 0, int32(120), "vertical").Err)
	(<-m.queue)()
	if p.volume != 100 {
		t.Fatal("unbounded volume", p.volume)
	}
	must(click(menuShow))
	(<-m.queue)()
	if p.hidden {
		t.Fatal("show did not restore owner")
	}
	m.updateTray(mediaState{})
	if click(menuQuit) == nil {
		t.Fatal("quit with visible window")
	}
	p.hidden = true
	m.updateTray(mediaState{})
	must(click(menuQuit))
	p.ui.Lock()
	defer p.ui.Unlock()
	if !p.quitting {
		t.Fatal("hidden quit did not reach owner")
	}
}
