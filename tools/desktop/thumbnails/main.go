// Command thumbnails stages station art at a little over twice the largest
// logical display size. Avoid decoding and uploading poster-sized images on
// every expanded-player launch. Keep the originals for the Omarchy app.
package main

import (
	"encoding/json"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("expected repository root")
	}
	cwd, err := os.Getwd()
	if err != nil || (cwd != filepath.Join(os.Args[1], "build", "desktop") && cwd != filepath.Join(os.Args[1], "build", "windows") && cwd != filepath.Join(os.Args[1], "build", "native-desktop")) {
		log.Fatal("run via tools/desktop/build.sh")
	}
	var stations []struct{ Artwork string }
	catalog, err := os.ReadFile("stations.json")
	if err != nil {
		log.Fatal(err)
	}
	if err = json.Unmarshal(catalog, &stations); err != nil {
		log.Fatal(err)
	}
	out, err := os.MkdirTemp(".", "thumbnails-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(out)
	for _, s := range stations {
		if !filepath.IsLocal(s.Artwork) || filepath.Dir(s.Artwork) != "assets" {
			log.Fatal("invalid artwork path: ", s.Artwork)
		}
		if err := stage(filepath.Join(os.Args[1], s.Artwork), filepath.Join(out, filepath.Base(s.Artwork)+".png")); err != nil {
			log.Fatal(err)
		}
	}
	if err = os.RemoveAll("station-art"); err != nil {
		log.Fatal(err)
	}
	if err = os.Rename(out, "station-art"); err != nil {
		log.Fatal(err)
	}
}

func stage(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return err
	}
	size := img.Bounds().Size()
	if longest := max(size.X, size.Y); longest > 256 {
		scaled := image.NewRGBA(image.Rect(0, 0, max(1, size.X*256/longest), max(1, size.Y*256/longest)))
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = scaled
	}
	file, err := os.Create(dst)
	if err != nil {
		return err
	}
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err = encoder.Encode(file, img); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
