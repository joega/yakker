//go:build gio

package main

import (
	"image"
	"math"
	"math/rand/v2"

	"gioui.org/op/paint"
	"gioui.org/widget"
)

// Keep only the current skyline. A station change within a city, a resize
// or switching between full and compact reuses the same GPU image.
type cityCache struct {
	city string
	tint ink
	src  paint.ImageOp
}

func (p *panel) cityscape(g C, stationID string, x, y, w, h int) {
	a := p.ids[stationID]
	if a == nil || a.City == "" || w <= 0 || h <= 0 {
		return
	}
	src := p.skyline.image(a.City, blend(p.fg, p.accent, 21))
	at(g, x, y, w, h, func(g C) { widget.Image{Src: src, Fit: widget.Fill}.Layout(g) })
}

func (c *cityCache) image(city string, tint ink) paint.ImageOp {
	if c.city != city || c.tint != tint {
		*c = cityCache{city, tint, paint.NewImageOp(renderCity(city, tint))}
	}
	return c.src
}

// A small monochrome engraving. All dimensions are in artwork pixels,
// independent of screen density. Higher values pick up more theme ink.
const cityW, cityH = 600, 232

type engraving struct {
	*image.Alpha
	rng *rand.Rand
}

func (s engraving) rect(x, y, w, h int, v uint8) {
	r := image.Rect(x, y, x+w, y+h).Intersect(s.Rect)
	for j := r.Min.Y; j < r.Max.Y; j++ {
		for i := r.Min.X; i < r.Max.X; i++ {
			s.Pix[j*cityW+i] = v
		}
	}
}

func (s engraving) line(x, y, u, v int, shade uint8) {
	n := max(1, u-x, x-u, v-y, y-v)
	for i := 0; i <= n; i++ {
		s.rect(x+(u-x)*i/n, y+(v-y)*i/n, 1, 1, shade)
	}
}

// A glass face, a narrower shadow face and uneven rows of lit windows.
func (s engraving) block(x, top, w, depth int) {
	const ground = 176
	left := x - w/2
	side := left + w*2/3
	s.rect(left, top, w, ground-top, 6)
	s.rect(left, top, side-left, ground-top, uint8(depth/4))
	s.rect(left, top, w, 1, uint8(depth))
	s.rect(side, top, 1, ground-top, uint8(depth*2/3))
	s.rect(left, top, 1, ground-top, uint8(depth/2))
	for y := top + 3; y < ground; y += 4 {
		row := s.rng.IntN(5)
		for i := left + 2; i < left+w-1; i += 3 {
			if i == side || s.rng.IntN(7) < row+1 {
				continue
			}
			light := depth * (s.rng.IntN(9) + 2) / 7
			if i > side {
				light /= 2
			}
			s.rect(i, y, 2, 1, uint8(light))
		}
	}
}

func (s engraving) ellipse(x, y, rx, ry int, shade uint8) {
	for j := -ry; j <= ry; j++ {
		d := int(math.Sqrt(float64(ry*ry-j*j)) * float64(rx) / float64(ry))
		s.rect(x-d, y+j, 2*d+1, 1, shade)
	}
}

func (s engraving) spire(x, top, w int) {
	s.block(x, top+28, w, 118)
	s.block(x, top+16, w*2/3, 122)
	s.block(x, top+10, w/3, 145)
	s.rect(x, top-6, 1, 17, 185)
}

func (s engraving) landmarks(city string) {
	switch city {
	case "Boston":
		// Prudential Tower and the sloping glass crown of 200 Clarendon.
		s.block(405, 53, 35, 137)
		s.rect(389, 49, 32, 6, 55)
		s.rect(389, 49, 31, 2, 194)
		s.rect(390, 55, 33, 2, 177)
		s.rect(404, 11, 1, 39, 172)
		s.rect(402, 33, 5, 16, 76)
		s.block(490, 71, 44, 92)
		for x := 468; x < 512; x++ {
			y := 62 + (x-468)/5
			s.rect(x, y, 1, 72-y, 25)
			s.rect(x, y, 1, 1, 145)
		}
		s.rect(493, 67, 1, 93, 139)
		s.spire(316, 84, 27)
	case "New York":
		s.spire(418, 25, 43)
		s.spire(512, 60, 28)
		s.block(305, 57, 25, 100)
		s.rect(305, 23, 1, 34, 145)
	case "Seattle", "Toronto":
		x := 338
		for i := 0; i < 3; i++ {
			s.line(x-14+i*14, 164, x-4+i*4, 73, 140)
		}
		s.rect(x, 16, 1, 55, 186)
		s.rect(x-1, 36, 3, 28, 115)
		r := 27
		if city == "Toronto" {
			r = 16
			s.ellipse(x, 45, 4, 5, 130)
		}
		s.ellipse(x, 67, r-6, 10, 65)
		s.ellipse(x, 65, r, 4, 168)
		s.ellipse(x, 67, r-3, 2, 44)
		s.block(474, 66, 35, 120)
		s.block(524, 88, 32, 98)
	case "Chicago":
		s.block(392, 42, 34, 119)
		s.block(410, 70, 24, 89)
		s.block(379, 90, 21, 92)
		for _, x := range []int{382, 402} {
			s.rect(x, 16, 1, 26, 182)
			s.rect(x+120, 46, 1, 26, 182)
		}
		s.block(512, 72, 34, 111)
		s.spire(327, 81, 23)
	case "London":
		for j := 0; j < 120; j++ {
			w := j / 7
			s.rect(471-w, 28+j, 2*w+1, 1, 32)
			s.rect(471-w, 28+j, 1, 1, 159)
			if j%4 == 0 {
				s.rect(471-w, 28+j, w, 1, 128)
			}
		}
		s.spire(310, 66, 19)
		s.ellipse(310, 109, 6, 6, 185)
		s.line(310, 105, 310, 109, 12)
		s.line(310, 109, 313, 110, 12)
		s.ellipse(379, 117, 39, 39, 135)
		s.ellipse(379, 117, 37, 37, 13)
		for i := 0; i < 24; i++ {
			sin, cos := math.Sincos(float64(i) * math.Pi / 12)
			x, y := 379+int(39*cos), 117+int(39*sin)
			s.line(379, 117, x, y, 46)
			s.rect(x-1, y-1, 3, 3, 177)
		}
	case "Dublin":
		for _, x := range []int{437, 458} {
			for i := 0; i < 107; i++ {
				s.rect(x-i/35, 50+i, 5+2*(i/35), 1, 56)
				if i%15 < 6 {
					s.rect(x-i/35, 50+i, 4+2*(i/35), 1, 140)
				}
			}
		}
		s.spire(291, 76, 22)
	case "Dallas–Fort Worth":
		s.rect(332, 73, 6, 95, 77)
		s.ellipse(335, 68, 20, 20, 62)
		for y := -16; y <= 16; y += 4 {
			r := int(math.Sqrt(float64(360 - y*y)))
			for x := -r; x <= r; x += 4 {
				s.rect(335+x, 68+y, 2, 2, 180)
			}
		}
		s.block(455, 47, 36, 136)
	case "Detroit":
		for _, x := range []int{390, 456, 423, 402, 444} {
			top := 84
			if x == 423 {
				top = 49
			}
			s.block(x, top, 20, 127)
			s.ellipse(x, top, 10, 2, 162)
		}
	case "Los Angeles", "Denver", "San Diego":
		s.block(399, 60, 30, 118)
		s.block(399, 49, 20, 129)
		s.block(464, 76, 37, 98)
		if city == "Denver" {
			s.ellipse(464, 76, 18, 14, 77)
			s.rect(446, 75, 37, 15, 17)
			for y := 76; y < 90; y += 4 {
				s.rect(449, y, 30, 1, 77)
			}
		}
	case "Philadelphia", "Atlanta", "Cleveland", "Minneapolis":
		s.spire(412, 32, 39)
		s.spire(462, 63, 32)
		s.block(327, 85, 27, 110)
	default:
		s.block(404, 54, 42, 128)
		s.block(497, 76, 30, 113)
		s.spire(343, 75, 24)
	}
}

func (s engraving) foothills() {
	// Two ridgelines with narrow, irregular snow caps.
	for _, base := range []int{56, 82} {
		y := base
		for x := 0; x < cityW; {
			n := 10 + s.rng.IntN(50)
			peak := base + s.rng.IntN(40) - 12
			for i := 0; i < n; i++ {
				j := y + (peak-y)*i/n + s.rng.IntN(4)
				s.rect(x+i, j, 1, 156-j, 10)
				s.rect(x+i, j, 1, 1+s.rng.IntN(3), 34)
			}
			x += n
			y = peak
		}
	}
}

func (s engraving) waterfront(city string) {
	// Shore and low stone bridge. Broader spans in the foreground.
	for x := 0; x < cityW; x += 4 {
		s.ellipse(x, 163, 8, 4+s.rng.IntN(8), 9)
	}
	s.rect(0, 167, cityW, 24, 5)
	for i := 0; i < 260; i++ {
		s.rect(s.rng.IntN(cityW), 163+s.rng.IntN(7), 1+s.rng.IntN(4), 1, uint8(20+s.rng.IntN(175)))
	}
	s.rect(0, 172, cityW, 2, 116)
	switch city {
	case "Boston", "London", "Minneapolis", "Philadelphia", "Columbus":
		for x := 12; x < cityW; x += 86 {
			s.ellipse(x, 190, 40, 15, 105)
			s.ellipse(x, 191, 39, 14, 11)
			s.rect(x+39, 183, 8, 7, 67)
			s.rect(x+40, 161, 1, 11, 123)
			s.rect(x+39, 160, 3, 2, 211)
		}
	case "Pittsburgh", "Dublin", "New York", "Montreal":
		for x := 310; x <= 500; x += 190 {
			s.rect(x, 103, 3, 69, 118)
			for i := -56; i <= 56; i += 14 {
				s.line(x, 105, x+i, 172, 123)
			}
		}
	}
	// Ripples break up the reflected lights, becoming sparse in the distance.
	for y := 191; y < cityH; y++ {
		for x := 0; x < cityW; {
			n := 1 + s.rng.IntN(6)
			if s.rng.IntN(4) > 0 {
				u := min(cityW-1, max(0, x+s.rng.IntN(13)-6))
				s.rect(x, y, n, 1, s.Pix[(171-(y-191)*3)*cityW+u])
			}
			x += n
		}
	}
}

func renderCity(city string, tint ink) *image.RGBA {
	var seed uint64
	for _, r := range city {
		seed = seed*31 + uint64(r)
	}
	r := rand.New(rand.NewPCG(seed, 1))
	bounds := image.Rect(0, 0, cityW, cityH)
	s := engraving{image.NewAlpha(bounds), r}
	switch city {
	case "Denver", "Seattle", "Los Angeles", "San Diego":
		s.foothills()
	}
	for _, depth := range []int{30, 59, 88} {
		for x := 0; x < cityW; {
			w := 8 + r.IntN(24)
			top := 74 + depth/3 + r.IntN(64-depth/3) + max(0, 270-x)/6
			s.block(x, top, w, depth)
			x += w + r.IntN(12)
		}
	}
	s.landmarks(city)
	for x := 0; x < cityW; x += 10 + r.IntN(13) {
		s.block(x, 137+r.IntN(23), 9+r.IntN(24), 92)
	}
	s.waterfront(city)
	img := image.NewRGBA(bounds)
	for x := 0; x < cityW; x++ {
		f := min(1., float64(x)/290)
		f = f * f * (3 - 2*f) * min(1., float64(cityW-x-1)/72)
		for y := 0; y < cityH; y++ {
			a := float64(s.Pix[y*cityW+x])
			if y > 190 {
				a *= 0.73 * float64(cityH-y-1) / 41
			}
			a *= f * min(1., float64(y)/35)
			i := (y*cityW + x) * 4
			img.Pix[i] = uint8(a * float64(tint.R) / 255)
			img.Pix[i+1] = uint8(a * float64(tint.G) / 255)
			img.Pix[i+2] = uint8(a * float64(tint.B) / 255)
			img.Pix[i+3] = uint8(a)
		}
	}
	return img
}
