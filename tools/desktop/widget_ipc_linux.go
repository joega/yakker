//go:build gio && !yakker_portable

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/joega/yakker/internal/recording"
)

var widgetOwner = flag.Bool("widget-owner", false, "run the Quickshell owner without a second tray icon")
var quickshell = flag.Bool("quickshell", false, "connect Quickshell to the desktop engine over JSON lines")

func init() {
	widgetClient = func(base string, null bool, url string) (bool, error) {
		if !*quickshell {
			return false, nil
		}
		return true, runWidgetClient(base, null, url)
	}
	startWidget = serveWidget
}

// Linux abstract sockets disappear with their owner. Check credentials in both
// directions, including before sending user data to an existing listener.
func widgetAddress(dir string) *net.UnixAddr {
	return &net.UnixAddr{Net: "unix", Name: fmt.Sprintf("@yakker-qs-v1-%d-%x", os.Getuid(), sha256.Sum256([]byte(filepath.Clean(dir))))}
}
func widgetPeer(c *net.UnixConn) bool {
	raw, err := c.SyscallConn()
	if err != nil {
		return false
	}
	ok := false
	err = raw.Control(func(fd uintptr) {
		cred, e := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		ok = e == nil && cred.Uid == uint32(os.Getuid())
	})
	return err == nil && ok
}
func runWidgetClient(base string, null bool, url string) error {
	addr := widgetAddress(filepath.Join(base, "yakker-go"))
	c, err := net.DialUnix("unix", nil, addr)
	if err != nil {
		if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
			return errors.New("Quickshell needs a desktop session bus")
		}
		exe, e := os.Executable()
		if e != nil {
			return e
		}
		cmd := exec.Command(exe, "-background", "-widget-owner", "-data", base)
		if null {
			cmd.Args = append(cmd.Args, "-null")
		}
		if url != "" {
			cmd.Args = append(cmd.Args, "-stream", url)
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if e = cmd.Start(); e != nil {
			return e
		}
		go cmd.Wait()
		for deadline := time.Now().Add(8 * time.Second); err != nil && time.Now().Before(deadline); {
			time.Sleep(80 * time.Millisecond)
			c, err = net.DialUnix("unix", nil, addr)
		}
		if err != nil {
			return fmt.Errorf("cannot attach to Yakker, close older desktop builds and retry: %w", err)
		}
	}
	defer c.Close()
	if !widgetPeer(c) {
		return errors.New("unexpected owner of widget socket")
	}
	go func() { io.Copy(c, os.Stdin); c.CloseWrite() }()
	_, err = io.Copy(os.Stdout, c)
	return err
}
func serveWidget(p *panel) func() {
	if p.remote != nil || *bench || p.playbackOnly() {
		return func() {}
	}
	if *widgetOwner && !p.split {
		log.Fatal("could not start background player")
	}
	listener, err := net.ListenUnix("unix", widgetAddress(p.dataDir))
	if err != nil {
		if *widgetOwner {
			log.Fatal(err)
		}
		log.Print(err)
		return func() {}
	}
	ctx, cancel := context.WithCancel(p.ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, e := listener.AcceptUnix()
			if e != nil {
				return
			}
			if !widgetPeer(c) {
				c.Close()
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer c.Close()
				stop := context.AfterFunc(ctx, func() { c.Close() })
				defer stop()
				p.widgetStream(ctx, c)
			}()
		}
	}()
	return func() {
		cancel()
		listener.Close()
		wg.Wait()
		p.ui.Lock()
		p.cancelWidgetPreview()
		p.ui.Unlock()
	}
}
func (p *panel) widgetStream(ctx context.Context, c net.Conn) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	requests := make(chan map[string]any)
	go func() {
		defer close(requests)
		scan := bufio.NewScanner(c)
		scan.Buffer(make([]byte, 4096), 1<<20)
		for scan.Scan() {
			var req map[string]any
			if json.Unmarshal(scan.Bytes(), &req) != nil || req == nil {
				return
			}
			select {
			case requests <- req:
			case <-ctx.Done():
				return
			}
		}
	}()
	p.ui.Lock()
	p.widgetClients++
	p.ui.Unlock()
	preview := false
	defer func() {
		p.ui.Lock()
		p.widgetClients--
		if preview && p.widgetClients == 0 {
			p.widgetCut("stopClipPreview", nil, nil)
		}
		p.ui.Unlock()
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var last []byte
	var snapshot *recording.Snapshot
	var custom []station
	var details map[string]stationDetails
	var serial float64
	for {
		var req map[string]any
		select {
		case <-ctx.Done():
			return
		case req = <-requests:
			if req == nil || widgetString(req, "action") == "quit" {
				return
			}
			serial = max(serial, widgetNumber(req, "serial"))
		case <-tick.C:
		}
		p.ui.Lock()
		out := map[string]any{"serial": serial}
		if req != nil {
			switch widgetString(req, "action") {
			case "previewClip", "previewClipEdge":
				preview = true
			case "stopClipPreview":
				preview = false
			}
			if err := p.widgetAction(req, out); err != nil {
				out["error"] = err.Error()
			}
		}
		p.widgetState(out)
		// Catalog and library can dwarf the transport. Send a complete initial
		// snapshot and subsequent updates only when their content changes.
		full := last == nil || widgetString(req, "action") == "status"
		if !full && slices.Equal(custom, p.Custom) && maps.Equal(details, p.Details) {
			delete(out, "stations")
		} else {
			custom, details = slices.Clone(p.Custom), maps.Clone(p.Details)
		}
		if !full && reflect.DeepEqual(snapshot, p.snapshot) {
			delete(out, "recordings")
		}
		snapshot = p.snapshot
		data, err := json.Marshal(out)
		p.ui.Unlock()
		if err != nil {
			return
		}
		if req == nil && bytes.Equal(last, data) {
			continue
		}
		last = data
		c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err = c.Write(append(data, '\n')); err != nil {
			return
		}
	}
}
