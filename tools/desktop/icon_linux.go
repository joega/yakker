//go:build gio && !yakker_portable

package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"

	"golang.org/x/image/draw"
)

// The build rasterizes the launcher SVG. No runtime SVG library, icon theme,
// launcher installation or path inside a mounted AppImage is required.
//
//go:embed yakker-notice.png
var waveformPNG []byte

// Both the notification server and the tray expect unassociated alpha.
// Decode on demand so a headless recorder retains only the compressed source.
func waveformPixels(size int) *image.NRGBA {
	src, err := png.Decode(bytes.NewReader(waveformPNG))
	if err != nil {
		return nil
	}
	if img, ok := src.(*image.NRGBA); ok && img.Rect == image.Rect(0, 0, size, size) {
		return img
	}
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	if src.Bounds() == dst.Bounds() {
		draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	} else {
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	}
	return dst
}

// StatusNotifierItem uses ARGB network byte order, unlike notification RGBA.
func trayIcon() []trayPixmap {
	const size = 64
	img := waveformPixels(size)
	if img == nil {
		return nil
	}
	p := img.Pix
	for i := 0; i < len(p); i += 4 {
		p[i], p[i+1], p[i+2], p[i+3] = p[i+3], p[i], p[i+1], p[i+2]
	}
	return []trayPixmap{{size, size, p}}
}
