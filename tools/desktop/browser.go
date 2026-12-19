//go:build gio

package main

import (
	"fmt"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
	"image"
	"strings"
)

func (p *panel) openBrowser() {
	if !p.expanded {
		p.expand()
	}
	p.focusSearch = true
	p.search.SetText("")
	p.category = ""
	p.starsOnly = false
	p.stations.Position = layout.Position{}
	p.stationCursor = 0
}

func (p *panel) stationSubtitle(id string) string {
	if a := p.ids[id]; a != nil {
		return a.Subtitle
	}
	d := p.Details[id]
	if d.City == "" {
		return d.Country
	}
	if d.Country == "" {
		return d.City
	}
	return d.City + " · " + d.Country
}

func (p *panel) matchStations(query string) []int {
	terms := strings.Fields(strings.ToLower(query))
	var favorites, others []int
	for i, s := range p.r.stations {
		favorite := p.Favorites[s.ID]
		if p.starsOnly && !favorite {
			continue
		}
		a := p.ids[s.ID]
		if p.category != "" && p.category != "All" && (a == nil || !strings.EqualFold(p.category, a.Category)) {
			continue
		}
		if len(terms) > 0 {
			text := s.Name + " " + p.stationSubtitle(s.ID)
			if a != nil {
				text += " " + a.Country + " " + countryNames[a.Country] + " " + a.Category
			} else {
				text += " " + p.Details[s.ID].Website
			}
			text = strings.ToLower(text)
			match := true
			for _, word := range terms {
				if !strings.Contains(text, word) {
					match = false
					break
				}
			}
			if !match {
				continue
			}
		}
		if favorite {
			favorites = append(favorites, i)
		} else {
			others = append(others, i)
		}
	}
	return append(favorites, others...)
}

var countryNames = map[string]string{"US": "United States USA", "GB": "United Kingdom UK England", "CA": "Canada", "IE": "Ireland"}

func (p *panel) chooseStation(index int) {
	st := p.r.stations[index]
	if p.rule != nil {
		if p.rule.label.Text() == p.rule.station.Name {
			p.rule.label.SetText(st.Name)
		}
		p.rule.station = st
		return
	}
	if p.cut != nil {
		p.status = "Finish or cancel the clip before changing station"
		return
	}
	p.selectStation(index)
}

// Down moves from the text editor into the results. Keep letter shortcuts
// scoped to the list so typing a station name never changes a favorite.
func (p *panel) browserKeys(g C) {
	tag := &p.stationCursor
	event.Op(g.Ops, tag)
	for {
		ev, ok := g.Event(key.FocusFilter{Target: tag}, key.Filter{Focus: &p.search, Name: key.NameDownArrow}, key.Filter{Focus: &p.search, Name: key.NameReturn}, key.Filter{Focus: &p.search, Name: key.NameEnter}, key.Filter{Focus: &p.search, Name: key.NameEscape}, key.Filter{Focus: tag, Name: key.NameEscape}, key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow}, key.Filter{Focus: tag, Name: key.NameEnter}, key.Filter{Focus: tag, Name: key.NameReturn}, key.Filter{Focus: tag, Name: "F"})
		if !ok {
			return
		}
		k, ok := ev.(key.Event)
		if !ok || k.State != key.Press {
			continue
		}
		if k.Name == key.NameEscape {
			g.Execute(key.FocusCmd{})
			return
		}
		matches := p.matchStations(p.search.Text())
		if len(matches) == 0 {
			continue
		}
		inList := g.Focused(tag)
		if !inList {
			p.stationCursor = 0
		}
		pos := min(p.stationCursor, len(matches)-1)
		switch k.Name {
		case key.NameDownArrow:
			if inList {
				pos = min(pos+1, len(matches)-1)
			}
			g.Execute(key.FocusCmd{Tag: tag})
		case key.NameUpArrow:
			if pos == 0 {
				g.Execute(key.FocusCmd{Tag: &p.search})
				return
			}
			pos--
		case "F":
			id := p.r.stations[matches[pos]].ID
			p.action = func() { p.toggleFavorite(id) }
			return
		default:
			index := matches[pos]
			p.action = func() { p.chooseStation(index) }
			g.Execute(key.FocusCmd{})
			return
		}
		p.stationCursor = pos
		v := p.stations.Position
		if pos <= v.First || pos >= v.First+v.Count-1 {
			p.stations.ScrollTo(max(0, pos-v.Count/2))
		}
	}
}

func (p *panel) browser(g C) {
	w := width(g)
	p.label(g, 20, 12, 145, 32, 18, p.fg, true, "Stations")
	p.browserKeys(g)
	p.field(g, &p.search, 16, 51, w-32, "Station, city or country")
	span := (w - 26) / 4
	for i, label := range []string{"All", "Sports", "News"} {
		selected := p.category == label || (i == 0 && p.category == "")
		p.chip(g, "category"+label, label, 16+i*span, 95, span-5, selected, func() {
			p.category = label
			p.stations.Position = layout.Position{}
			p.stationCursor = 0
		})
	}
	// Use the same icon as station rows. A single Unicode star can load
	// an entire fallback font when the primary UI face lacks that glyph.
	p.chipContent(g, "categoryFavorites", "Favorites", 16+3*span, 95, span-5, p.starsOnly, icons.ActionFavorite, func() {
		p.starsOnly = !p.starsOnly
		p.stations.Position = layout.Position{}
		p.stationCursor = 0
	})
	query := strings.ToLower(strings.TrimSpace(p.search.Text()))
	if query != p.query {
		p.query = query
		p.stations.Position = layout.Position{}
		p.stationCursor = 0
	}
	matches := p.matchStations(query)
	p.stationCursor = min(p.stationCursor, max(0, len(matches)-1))
	if p.focusSearch {
		g.Execute(key.FocusCmd{Tag: &p.search})
		p.focusSearch = false
	}
	p.label(g, w-51, 13, 40, 32, 14, p.sub, false, fmt.Sprint(len(matches)))
	if len(matches) == 0 {
		p.label(g, 20, 148, w-40, 30, 14, p.sub, false, "No matching stations")
		return
	}
	at(g, 10, 140, w-20, height(g)-146, func(g C) {
		material.List(p.th, &p.stations).Layout(g, len(matches), func(g C, j int) D {
			index := matches[j]
			st := p.r.stations[index]
			span := width(g) - 42
			p.hit(g, "station-"+st.ID, "Tune "+st.Name, 0, 0, span, 62, 10, func() {
				p.chooseStation(index)
			}, func(g C) {
				active := p.index == index
				if p.rule != nil {
					active = st.ID == p.rule.station.ID
				}
				if g.Focused(&p.stationCursor) && j == p.stationCursor {
					box(g, 0, 0, span, 62, 10, p.hover)
					box(g, 0, 8, 3, 46, 1, p.accent)
				}
				textWidth := span - 73
				if active {
					box(g, 0, 0, span, 62, 10, blend(p.bg, p.accent, 15))
					p.icon(g, span-29, 21, 20, p.accent, icons.AVEqualizer)
					textWidth -= 22
				}
				p.listArt(g, st.ID, 10, 10, 42)
				subtitle := p.stationSubtitle(st.ID)
				nameCut := p.label(g, 64, 9, textWidth, 22, 14, p.fg, true, st.Name)
				subCut := p.label(g, 64, 32, textWidth, 20, 12, p.sub, false, subtitle)
				b := p.buttons["station-"+st.ID]
				if (nameCut || subCut) && (b.Hovered() || g.Focused(b) || g.Focused(&p.stationCursor) && j == p.stationCursor) {
					p.sidebarTip = strings.TrimSpace(st.Name + "\n" + subtitle)
				}
			})
			star := icons.ActionFavoriteBorder
			c := p.sub
			if p.Favorites[st.ID] {
				star = icons.ActionFavorite
				c = p.accent
			}
			p.symbol(g, "favorite-"+st.ID, "Favorite "+st.Name, span, 13, 36, 18, c, star, func() { p.toggleFavorite(st.ID) })
			return D{Size: image.Pt(g.Constraints.Max.X, px(g, 66))}
		})
	})
}
