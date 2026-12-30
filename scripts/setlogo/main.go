// Command setlogo puts the UPCA logo everywhere the app uses it: the app's
// screens, exported PDFs and the app icon. Run it from the project root, then
// build as usual (the build makes the Windows .ico from build/appicon.png).
//
//	go run ./scripts/setlogo                 # the logo on upca.tv
//	go run ./scripts/setlogo path/to/logo.png
package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // a JPEG logo works too
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const logoURL = "https://www.upca.tv/wp-content/uploads/2019/11/upca-logo-2.png"

func main() {
	src := logoURL
	if len(os.Args) > 1 {
		src = os.Args[1]
	}
	if err := run(src, "."); err != nil {
		fmt.Fprintln(os.Stderr, "setlogo:", err)
		os.Exit(1)
	}
}

func run(src, root string) error {
	if _, err := os.Stat(filepath.Join(root, "build", "config.yml")); err != nil {
		return errors.New("run this from the project root")
	}
	b, err := read(src)
	if err != nil {
		return err
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("%s is not a PNG or JPEG image: %w", src, err)
	}
	logo := trim(img)
	if logo.Bounds().Empty() {
		return errors.New("the image is empty")
	}
	small := fit(logo, 512)
	const side = 1024
	inner := fit(logo, side*15/16)
	icon := image.NewRGBA(image.Rect(0, 0, side, side))
	at := image.Pt((side-inner.Bounds().Dx())/2, (side-inner.Bounds().Dy())/2)
	draw.Draw(icon, inner.Bounds().Add(at), inner, image.Point{}, draw.Src)
	for _, f := range []struct {
		path string
		img  image.Image
	}{
		{"frontend/src/assets/upca-logo.png", small},
		{"internal/pdf/assets/upca-logo.png", small},
		{"build/appicon.png", icon},
	} {
		var out bytes.Buffer
		if err := png.Encode(&out, f.img); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(f.path)), out.Bytes(), 0o644); err != nil {
			return err
		}
		fmt.Println("wrote", f.path)
	}
	fmt.Println("Done. Build the app to see it: wails3 task build")
	return nil
}

func read(src string) ([]byte, error) {
	if !strings.HasPrefix(src, "https://") {
		return os.ReadFile(src)
	}
	c := &http.Client{Timeout: 30 * time.Second}
	res, err := c.Get(src)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s; save the logo yourself and pass its path", src, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 20<<20))
}

// trim copies the image without its fully transparent border.
func trim(img image.Image) *image.RGBA {
	b := img.Bounds()
	box := image.Rectangle{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0x0800 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	draw.Draw(out, out.Bounds(), img, box.Min, draw.Src)
	return out
}

// fit scales the image so its longer side is n pixels, averaging the source
// pixels each new pixel covers (alpha is premultiplied, so edges stay clean).
func fit(src *image.RGBA, n int) *image.RGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	k := float64(max(sw, sh)) / float64(n)
	w, h := max(1, int(math.Round(float64(sw)/k))), max(1, int(math.Round(float64(sh)/k)))
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	r := math.Max(k, 1) / 2 // half the sampled width; at least one pixel, so enlarging blends
	for y := range h {
		for x := range w {
			cx, cy := (float64(x)+.5)*k, (float64(y)+.5)*k
			var sum [4]float64
			total := 0.0
			for j := int(math.Floor(cy - r)); float64(j) < cy+r; j++ {
				for i := int(math.Floor(cx - r)); float64(i) < cx+r; i++ {
					wt := cover(float64(i), cx-r, cx+r) * cover(float64(j), cy-r, cy+r)
					if wt <= 0 {
						continue
					}
					c := src.RGBAAt(min(max(i, 0), sw-1), min(max(j, 0), sh-1))
					for q, v := range [4]uint8{c.R, c.G, c.B, c.A} {
						sum[q] += wt * float64(v)
					}
					total += wt
				}
			}
			p := func(q int) uint8 { return uint8(math.Round(sum[q] / total)) }
			out.SetRGBA(x, y, color.RGBA{R: p(0), G: p(1), B: p(2), A: p(3)})
		}
	}
	return out
}

// cover is how much of the pixel starting at i lies between lo and hi.
func cover(i, lo, hi float64) float64 { return math.Min(i+1, hi) - math.Max(i, lo) }
