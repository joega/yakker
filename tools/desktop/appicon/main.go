// Command appicon renders the shared Yakker waveform at build time. Neither
// the player nor the background recorder needs an SVG renderer at runtime.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

func main() {
	linux := flag.Bool("linux", false, "generate the Linux notification PNG instead of a macOS iconset")
	flag.Parse()
	if flag.NArg() != 2 {
		log.Fatal("usage: appicon [-linux] yakker.svg output-directory")
	}
	if err := generate(flag.Arg(0), flag.Arg(1), *linux); err != nil {
		log.Fatal(err)
	}
}

func generate(source, dir string, linux bool) error {
	icon, err := oksvg.ReadIcon(source, oksvg.StrictErrorMode)
	if err != nil {
		return err
	}
	if icon.ViewBox.W <= 0 || icon.ViewBox.W != icon.ViewBox.H || len(icon.SVGPaths) == 0 {
		return fmt.Errorf("expected square artwork in %s", source)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if linux {
		return render(icon, filepath.Join(dir, "yakker-notice.png"), 128)
	}
	for _, points := range []int{16, 32, 128, 256, 512} {
		for i, suffix := range []string{"", "@2x"} {
			name := fmt.Sprintf("icon_%dx%d%s.png", points, points, suffix)
			if err := render(icon, filepath.Join(dir, name), points*(i+1)); err != nil {
				return err
			}
		}
	}
	return nil
}

func render(icon *oksvg.SvgIcon, path string, size int) error {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	scan := rasterx.NewScannerGV(size, size, img, img.Bounds())
	pen := rasterx.NewDasher(size, size, scan)
	icon.SetTarget(0, 0, float64(size), float64(size))
	for _, stroke := range icon.SVGPaths {
		// SetTarget scales coordinates but leaves stroke widths in source units.
		stroke.LineWidth *= float64(size) / icon.ViewBox.W
		transform := icon.Transform
		// At 16px the one-pixel bars straddle pixel boundaries and blend
		// into a single block. Snap their centers without moving the tile.
		if size == 16 && stroke.LineWidth >= 1 {
			transform.E += 0.5
		}
		stroke.DrawTransformed(pen, 1, transform)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
