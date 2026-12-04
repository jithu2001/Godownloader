// mkicon draws the app icon (blue rounded square, white download arrow) as assets/icon.png and assets/icon.ico.
// Run from the repo root: go run ./tools/mkicon
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	const n = 256
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	blue, white := color.NRGBA{0x25, 0x63, 0xeb, 0xff}, color.NRGBA{0xff, 0xff, 0xff, 0xff}
	// distance from a line segment, for the stroked arrow
	seg := func(px, py, ax, ay, bx, by float64) float64 {
		dx, dy := bx-ax, by-ay
		t := math.Max(0, math.Min(1, ((px-ax)*dx+(py-ay)*dy)/(dx*dx+dy*dy)))
		return math.Hypot(px-ax-t*dx, py-ay-t*dy)
	}
	const r, w = 56.0, 13.0 // corner radius, half stroke width
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			px, py := float64(x)+.5, float64(y)+.5
			cx, cy := math.Max(r, math.Min(n-r, px)), math.Max(r, math.Min(n-r, py))
			if math.Hypot(px-cx, py-cy) > r {
				continue // outside rounded square
			}
			c := blue
			d := math.Min(seg(px, py, 128, 56, 128, 168), math.Min(seg(px, py, 128, 168, 84, 124), seg(px, py, 128, 168, 172, 124)))
			if d <= w || seg(px, py, 70, 200, 186, 200) <= w {
				c = white
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var pngBuf bytes.Buffer
	must(png.Encode(&pngBuf, img))
	must(os.WriteFile("assets/icon.png", pngBuf.Bytes(), 0o644))

	// ICO wrapping the PNG (supported since Windows Vista): header, one directory entry, image data.
	var ico bytes.Buffer
	le := func(v any) { must(binary.Write(&ico, binary.LittleEndian, v)) }
	le([]uint16{0, 1, 1})
	le([]uint8{0, 0, 0, 0}) // 0 = 256 px wide/high, no palette
	le([]uint16{1, 32})
	le([]uint32{uint32(pngBuf.Len()), 22})
	ico.Write(pngBuf.Bytes())
	must(os.WriteFile("assets/icon.ico", ico.Bytes(), 0o644))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
