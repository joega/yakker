//go:build gio

package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"gioui.org/widget"
	"github.com/godbus/dbus/v5"
)

const portalName = "org.freedesktop.portal.Desktop"

func localFile(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || u.User != nil || (u.Host != "" && u.Host != "localhost") || !filepath.IsAbs(u.Path) || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("choose a local file or folder")
	}
	return u.Path, nil
}

func choose(ctx context.Context, kind, title, path string) (string, error) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return "", errors.New("desktop portal unavailable")
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return "", err
	}
	defer bus.Close()
	// Subscribe before calling the portal. A fast backend may respond before
	// the OpenFile reply arrives. Each dialog owns its subscription.
	const iface = "org.freedesktop.portal.Request"
	signals := make(chan *dbus.Signal, 8)
	bus.Signal(signals)
	if err = bus.AddMatchSignal(dbus.WithMatchSender(portalName), dbus.WithMatchInterface(iface), dbus.WithMatchMember("Response")); err != nil {
		return "", err
	}
	opts := map[string]dbus.Variant{"directory": dbus.MakeVariant(kind == "folder")}
	method := "OpenFile"
	if kind == "save" {
		method = "SaveFile"
		delete(opts, "directory")
		if path != "" {
			opts["current_name"] = dbus.MakeVariant(filepath.Base(path))
		}
	}
	if filepath.IsAbs(path) {
		dir := filepath.Dir(path)
		if kind == "folder" {
			dir = path
		}
		opts["current_folder"] = dbus.MakeVariant(append([]byte(dir), 0))
	}
	var request dbus.ObjectPath
	obj := bus.Object(portalName, "/org/freedesktop/portal/desktop")
	if err = obj.CallWithContext(ctx, "org.freedesktop.portal.FileChooser."+method, 0, "", title, opts).Store(&request); err != nil {
		return "", err
	}
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case sig := <-signals:
			if sig == nil {
				return "", errors.New("desktop disconnected")
			}
			if sig.Path != request || sig.Name != iface+".Response" {
				continue
			}
			var code uint32
			var result map[string]dbus.Variant
			if err = dbus.Store(sig.Body, &code, &result); err != nil {
				return "", err
			}
			if code == 1 {
				return "", nil
			}
			uris, _ := result["uris"].Value().([]string)
			if code != 0 || len(uris) != 1 {
				return "", errors.New("file chooser failed")
			}
			return localFile(uris[0])
		}
	}
}

// Only the Gio loop mutates editors. Ignore late responses after navigation.
func (p *panel) browse(kind, title string, field *widget.Editor) {
	if p.choosing {
		return
	}
	p.choosing = true
	settings, cut, id, original := p.settings, p.cut, p.locate, field.Text()
	page := ""
	if settings != nil {
		page = settings.page
	}
	go func() {
		ctx, cancel := context.WithTimeout(p.ctx, 5*time.Minute)
		defer cancel()
		path, err := choose(ctx, kind, title, original)
		p.post(func() {
			p.choosing = false
			if settings != p.settings || cut != p.cut || id != p.locate || field.Text() != original || settings != nil && settings.page != page {
				return
			}
			if err != nil {
				p.status = "Picker unavailable. Enter a local path. " + err.Error()
				return
			}
			if path != "" {
				field.SetText(path)
				p.status = ""
				if settings != nil {
					settings.preview = nil
				}
			}
		})
	}()
}

func (p *panel) reveal(path string) {
	go func() {
		ctx, cancel := context.WithTimeout(p.ctx, 4*time.Second)
		defer cancel()
		bus, err := dbus.SessionBus()
		if err == nil {
			uri := (&url.URL{Scheme: "file", Path: path}).String()
			err = bus.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1").CallWithContext(ctx, "org.freedesktop.FileManager1.ShowItems", 0, []string{uri}, "").Err
		}
		if err != nil {
			p.post(func() { p.status = fmt.Sprintf("File manager unavailable · %s", path) })
		}
	}()
}
