//go:build fyne

package main

import (
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"time"
)

func runUI(s *session) {
	a := app.NewWithID("io.yakker.prototype")
	a.Settings().SetTheme(theme.DarkTheme())
	w := a.NewWindow("Yakker · Fyne")
	title := widget.NewLabel("")
	title.TextStyle.Bold = true
	title.SizeName = theme.SizeNameHeadingText
	detail := widget.NewLabel("")
	detail.Truncation = fyne.TextTruncateEllipsis
	title.Truncation = fyne.TextTruncateEllipsis
	var update func()
	action := func(fn func() error) func() { return func() { s.check(fn()); update() } }
	step := func(d int) func() {
		return action(func() error { return s.tune((s.index + d + len(s.r.stations)) % len(s.r.stations)) })
	}
	play := widget.NewButton("Play", action(s.toggle))
	play.Importance = widget.HighImportance
	record := widget.NewButton("Record 1h", action(s.record))
	mute := widget.NewButton("Mute", func() { s.mute(); update() })
	volume := widget.NewSlider(0, 100)
	volume.SetValue(float64(s.volume))
	level := widget.NewLabel("75%")
	volume.OnChanged = func(v float64) { s.gain(int(v)); level.SetText(fmt.Sprintf("%d%%", s.volume)) }
	timeline := widget.NewSlider(0, 1)
	timeline.Step = .001
	syncing, dragging := false, false
	timeline.OnChanged = func(float64) {
		if !syncing {
			dragging = true
		}
	}
	timeline.OnChangeEnded = func(v float64) {
		if !syncing {
			dragging = false
			s.check(s.seek(v))
		}
	}
	buttons := container.NewGridWithColumns(5, widget.NewButton("Prev", step(-1)), play, widget.NewButton("Next", step(1)), widget.NewButton("Live", action(s.live)), record)
	field := func(v string) *widget.Entry { e := widget.NewEntry(); e.SetText(v); return e }
	date, start, end := field(time.Now().AddDate(0, 0, 1).Format(time.DateOnly)), field("09:00"), field("10:00")
	add := widget.NewButton("Schedule", action(func() error { return s.schedule(date.Text, start.Text, end.Text) }))
	form := container.NewVBox(widget.NewSeparator(), widget.NewLabel("Schedule once   ·   "+s.snapshot.LocalTimezone+"   ·   Date / start / end"), container.NewGridWithColumns(4, date, start, end, add), widget.NewLabel("Upcoming & recordings"))
	rows := container.NewVBox()
	library := container.NewBorder(form, nil, nil, nil, container.NewVScroll(rows))
	library.Hide()
	mode := widget.NewButton("Expand", nil)
	mode.OnTapped = func() {
		if library.Visible() {
			library.Hide()
			mode.SetText("Expand")
			w.Resize(fyne.NewSize(480, 310))
		} else {
			library.Show()
			mode.SetText("Compact")
			w.Resize(fyne.NewSize(720, 640))
		}
	}
	light := false
	colors := widget.NewButton("Theme", func() {
		light = !light
		if light {
			a.Settings().SetTheme(theme.LightTheme())
		} else {
			a.Settings().SetTheme(theme.DarkTheme())
		}
	})
	bar := container.NewHBox(widget.NewLabelWithStyle("Y A K K E R", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), layout.NewSpacer(), colors, mode)
	top := container.NewVBox(bar, title, detail, timeline, buttons, container.NewBorder(nil, nil, mute, level, volume))
	w.SetContent(container.NewPadded(container.NewBorder(top, nil, nil, nil, library)))
	// Let GLFW receive the Wayland output scale before committing the final
	// compact size. Fyne 2.8.5 can otherwise clip its initial framebuffer.
	initial := fyne.NewSize(479, 310)
	w.Resize(initial)
	var last view
	var loaded time.Time
	update = func() {
		v := s.read()
		if last.title != v.title {
			title.SetText(v.title)
		}
		if last.detail != v.detail {
			detail.SetText(v.detail)
		}
		if last.play != v.play {
			play.SetText(v.play)
		}
		if last.rec != v.rec {
			record.SetText(v.rec)
		}
		if last.mute != v.mute {
			mute.SetText(v.mute)
		}
		if !dragging {
			syncing = true
			timeline.SetValue(v.fraction)
			syncing = false
		}
		last = v
		if !library.Visible() || loaded == s.lastRead {
			return
		}
		loaded = s.lastRead
		rows.RemoveAll()
		for _, r := range s.snapshot.Schedules {
			rows.Add(container.NewBorder(nil, nil, nil, widget.NewButton("Cancel", action(func() error { return s.change("unschedule", r.ID) })), widget.NewLabel(r.Label+"   "+r.Date+"   "+r.StartTime)))
		}
		for _, r := range s.snapshot.Recordings {
			var button fyne.CanvasObject
			if r.Playable {
				button = widget.NewButton("Listen", action(func() error { return s.play(r.ID) }))
			} else if r.Status == "recording" {
				button = widget.NewButton("Stop", action(func() error { return s.change("stop", r.ID) }))
			}
			rows.Add(container.NewBorder(nil, nil, nil, button, widget.NewLabel(r.Label+"   "+r.Status+"   "+clock(frames(r.DurationSeconds)))))
		}
		if len(rows.Objects) == 0 {
			rows.Add(widget.NewLabel("No schedules or recordings yet"))
		}
	}
	for k, fn := range map[fyne.KeyName]func(){fyne.KeyP: play.OnTapped, fyne.KeyM: mute.OnTapped, fyne.KeyE: mode.OnTapped} {
		w.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: k, Modifier: fyne.KeyModifierControl}, func(fyne.Shortcut) { fn() })
	}
	update()
	done := make(chan struct{})
	var b exercise
	first := true
	go func() {
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				fyne.Do(func() {
					if first {
						first = false
						if !library.Visible() && w.Canvas().Size() == initial {
							w.Resize(fyne.NewSize(480, 310))
						}
					}
					b.tick(s, mode.OnTapped, w.Close)
					update()
				})
			}
		}
	}()
	w.ShowAndRun()
	close(done)
	s.close()
}
