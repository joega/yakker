package main

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestWaveform(t *testing.T) {
	root := t.TempDir()
	mac := filepath.Join(root, "Yakker.iconset")
	linux := filepath.Join(root, "linux")
	if err := generate("../yakker.svg", mac, false); err != nil {
		t.Fatal(err)
	}
	if err := generate("../yakker.svg", linux, true); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(linux)
	if err != nil || len(files) != 1 || files[0].Name() != "yakker-notice.png" {
		t.Fatalf("unexpected notification files: %v %v", files, err)
	}
	notice, err := os.ReadFile(filepath.Join(linux, "yakker-notice.png"))
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]int{
		"icon_16x16.png": 16, "icon_16x16@2x.png": 32,
		"icon_32x32.png": 32, "icon_32x32@2x.png": 64,
		"icon_128x128.png": 128, "icon_128x128@2x.png": 256,
		"icon_256x256.png": 256, "icon_256x256@2x.png": 512,
		"icon_512x512.png": 512, "icon_512x512@2x.png": 1024,
	}
	for name, size := range sizes {
		data, err := os.ReadFile(filepath.Join(mac, name))
		if err != nil {
			t.Fatal(err)
		}
		if size == 128 && !bytes.Equal(data, notice) {
			t.Error("notification and app artwork differ")
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds().Dx() != size || img.Bounds().Dy() != size {
			t.Fatalf("invalid %s: %v", name, err)
		}
		// The corners must be clear and all six bars distinct at every scale.
		if _, _, _, a := img.At(size/32, size/32).RGBA(); a != 0 {
			t.Errorf("%s lost rounded corners", name)
		}
		bars, inside := 0, false
		for x := range size {
			_, green, _, _ := img.At(x, size/2).RGBA()
			if green > 100*257 {
				if !inside {
					bars++
				}
				inside = true
			} else {
				inside = false
			}
		}
		if bars != 6 {
			t.Errorf("%s has %d bars", name, bars)
		}
		if size == 256 {
			// Middle stroke starts at (112,60), with an 8.5-unit round cap.
			for _, tc := range []struct {
				x, y int
				want color.RGBA
			}{
				{112, 53, color.RGBA{124, 228, 197, 255}},
				{105, 53, color.RGBA{16, 20, 30, 255}},
			} {
				if got := color.RGBAModel.Convert(img.At(tc.x, tc.y)); got != tc.want {
					t.Errorf("%s round cap at %d,%d: %v", name, tc.x, tc.y, got)
				}
			}
		}
	}
}
