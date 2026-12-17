//go:build gio

package main

import (
	"embed"
	"encoding/json"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"gioui.org/op/paint"
	"github.com/BurntSushi/toml"
)

//go:embed station-art/*.png
var artwork embed.FS

type identity struct {
	ID, Subtitle, Artwork, ArtworkBackground, Country, Category string
	logo                                                        paint.ImageOp
}

func identities() map[string]*identity {
	var rows []identity
	if err := json.Unmarshal(catalog, &rows); err != nil {
		panic(err)
	}
	result := make(map[string]*identity, len(rows))
	for i := range rows {
		result[rows[i].ID] = &rows[i]
	}
	return result
}
func (a *identity) image() paint.ImageOp {
	if a.logo.Size().X == 0 {
		f, err := artwork.Open("station-art/" + filepath.Base(a.Artwork) + ".png")
		if err == nil {
			defer f.Close()
			if img, _, err := image.Decode(f); err == nil {
				a.logo = paint.NewImageOp(img)
			}
		}
	}
	return a.logo
}

type ink = color.NRGBA

func hex(s string) ink {
	if len(s) != 7 || s[0] != '#' {
		return ink{}
	}
	n, err := strconv.ParseUint(s[1:], 16, 24)
	if err != nil {
		return ink{}
	}
	return ink{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}
}
func blend(a, b ink, amount int) ink {
	mix := func(x, y uint8) uint8 { return uint8((int(x)*(100-amount) + int(y)*amount) / 100) }
	return ink{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}
func on(c ink) ink {
	if int(c.R)*299+int(c.G)*587+int(c.B)*114 > 138000 {
		return hex("#0c1014")
	}
	return hex("#ffffff")
}

type palette struct{ bg, fg, accent, red ink }

var night = palette{hex("#10141e"), hex("#f3f5ff"), hex("#7ce4c5"), hex("#ff7a83")}
var day = palette{hex("#f5f6f9"), hex("#202333"), hex("#006758"), hex("#ba2639")}

func readPalette(path string) (palette, bool) {
	var t struct{ Background, Foreground, Accent, Red string }
	if _, err := toml.DecodeFile(path, &t); err != nil {
		return palette{}, false
	}
	v := palette{hex(t.Background), hex(t.Foreground), hex(t.Accent), hex(t.Red)}
	if v.red.A == 0 {
		v.red = v.accent
	}
	return v, v.bg.A != 0 && v.fg.A != 0 && v.accent.A != 0 && v.bg != v.fg
}
func themePaths() []string {
	home, _ := os.UserHomeDir()
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		state = filepath.Join(home, ".local", "state")
	}
	config, _ := os.UserConfigDir()
	return []string{filepath.Join(state, "omarchy/current/theme/colors.toml"), filepath.Join(config, "omarchy/current/theme/colors.toml")}
}

type skin struct {
	palette
	mode      int
	next      time.Time
	automatic palette
	loaded    os.FileInfo
}

func (t *skin) update(now time.Time, paths []string) {
	if !now.Before(t.next) {
		t.next = now.Add(time.Second)
		for _, path := range paths {
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			if t.loaded != nil && os.SameFile(t.loaded, info) && info.Size() == t.loaded.Size() && info.ModTime() == t.loaded.ModTime() {
				break
			}
			if v, ok := readPalette(path); ok {
				t.loaded = info
				t.automatic = v
				break
			}
		}
	}
	t.palette = night
	if t.mode == 0 && t.automatic.bg.A != 0 {
		t.palette = t.automatic
	}
	if t.mode == 2 {
		t.palette = day
	}
}
func (t *skin) cycle() {
	t.mode = (t.mode + 1) % 3
	if t.mode == 1 && t.automatic.bg.A == 0 {
		t.mode = 2
	}
}
func (t *skin) name() string {
	if t.mode == 0 && t.automatic.bg.A != 0 {
		return "Omarchy"
	}
	if t.mode == 2 {
		return "Light"
	}
	return "Dark"
}
