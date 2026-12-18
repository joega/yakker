//go:build gio

package main

import (
	"context"
	"fmt"
	"time"

	"gioui.org/widget"
)

// Only the Gio loop mutates editors. Ignore late responses after navigation.
func (p *panel) browse(kind, title string, field *widget.Editor) {
	if p.choosing {
		return
	}
	p.choosing = true
	settings, cut, id, original := p.settings, p.cut, p.locate, field.Text()
	page := ""
	backup := settings != nil && field == &settings.backup
	if settings != nil {
		page = settings.page
	}
	go func() {
		ctx, cancel := context.WithTimeout(p.ctx, 5*time.Minute)
		defer cancel()
		path, err := choose(ctx, kind, title, original, backup)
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
		if err := showInFolder(ctx, path); err != nil {
			p.post(func() { p.status = fmt.Sprintf("File manager unavailable · %s", path) })
		}
	}()
}
