//go:build gio

package main

import (
	"embed"
	"encoding/json"
	"image"
	"image/color"
	_ "image/png"
	"path/filepath"
	"strconv"
	"time"

	"gioui.org/op/paint"
	"golang.org/x/image/draw"
)

//go:embed station-art/*.png
var artwork embed.FS

type identity struct {
	ID, Subtitle, Artwork, ArtworkBackground, Country, Category, City string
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

// List artwork is at most 42dp. Allow some headroom at 2x, and keep the
// original staged image for denser displays and the larger player artwork.
const listArtPixels = 96

type artCache struct {
	active  *identity
	player  paint.ImageOp
	list    map[*identity]paint.ImageOp
	highDPI bool
}

func (c *artCache) playerImage(a *identity) paint.ImageOp {
	if a == c.active {
		return c.player
	}
	c.active = a
	c.player = paint.ImageOp{}
	if c.highDPI {
		c.player = c.list[a]
	}
	if a != nil && c.player.Size().X == 0 {
		c.player = a.image(0)
	}
	return c.player
}

func (c *artCache) listImage(a *identity, highDPI bool) paint.ImageOp {
	if c.highDPI != highDPI {
		c.highDPI = highDPI
		c.list = nil
	}
	if a == nil {
		return paint.ImageOp{}
	}
	if a == c.active {
		return c.player
	}
	if logo, ok := c.list[a]; ok {
		return logo
	}
	if c.list == nil {
		c.list = make(map[*identity]paint.ImageOp)
	}
	limit := listArtPixels
	if highDPI {
		limit = 0
	}
	logo := a.image(limit)
	c.list[a] = logo
	return logo
}

func (a *identity) image(limit int) paint.ImageOp {
	f, err := artwork.Open("station-art/" + filepath.Base(a.Artwork) + ".png")
	if err != nil {
		return paint.ImageOp{}
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return paint.ImageOp{}
	}
	size := img.Bounds().Size()
	if longest := max(size.X, size.Y); limit > 0 && longest > limit {
		scaled := image.NewRGBA(image.Rect(0, 0, max(1, size.X*limit/longest), max(1, size.Y*limit/longest)))
		draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = scaled
	}
	return paint.NewImageOp(img)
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

var night = palette{hex("#0d111a"), hex("#f6f5f2"), hex("#73e5c1"), hex("#ff7a83")}
var day = palette{hex("#f5f6f9"), hex("#202333"), hex("#006758"), hex("#ba2639")}

type skin struct {
	artCache
	palette
	mode      int
	automatic palette
	source    themeSource
}

func (t *skin) update(now time.Time) {
	t.source.refresh(now, &t.automatic)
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
		return t.source.name()
	}
	if t.mode == 2 {
		return "Light"
	}
	return "Dark"
}
