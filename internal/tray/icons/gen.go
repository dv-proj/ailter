//go:build ignore

// gen draws the tray icons: a shield with the letter A, in three colours.
// Run it with `go generate ./internal/tray/icons`.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
)

type variant struct {
	name string
	fill color.NRGBA
}

var variants = []variant{
	{"running", color.NRGBA{0x1F, 0x8A, 0x5B, 0xFF}},
	{"stopped", color.NRGBA{0x8A, 0x8F, 0x98, 0xFF}},
	{"dry_run", color.NRGBA{0xE0, 0x9A, 0x12, 0xFF}},
}

const (
	pngSize = 64
	ss      = 4 // supersampling per axis
)

var icoSizes = []int{16, 32, 48}

var white = color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}

// inShield reports whether the point (x, y in 0..1) is inside the shield.
func inShield(x, y float64) bool {
	const top, left, right, shoulder, tip = 0.06, 0.12, 0.88, 0.62, 0.95
	if y < top || y > tip || x < left || x > right {
		return false
	}
	if y <= shoulder {
		return true
	}
	// Lower part narrows to the tip along a curve.
	t := (y - shoulder) / (tip - shoulder)
	half := (right - left) / 2 * math.Sqrt(1-t*t)
	return math.Abs(x-0.5) <= half
}

// segDist is the distance from p to the segment a-b.
func segDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// inA reports whether the point is on the letter A: two legs and a crossbar.
func inA(x, y float64) bool {
	const w = 0.065
	return segDist(x, y, 0.5, 0.24, 0.30, 0.72) < w ||
		segDist(x, y, 0.5, 0.24, 0.70, 0.72) < w ||
		segDist(x, y, 0.37, 0.57, 0.63, 0.57) < w*0.8
}

func render(size int, fill color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) / float64(size)
					y := (float64(py) + (float64(sy)+0.5)/ss) / float64(size)
					if !inShield(x, y) {
						continue
					}
					c := fill
					if inA(x, y) {
						c = white
					}
					r += float64(c.R)
					g += float64(c.G)
					b += float64(c.B)
					a++
				}
			}
			if a == 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / (ss * ss) * 255)})
		}
	}
	return img
}

// dib encodes an image as an ICO bitmap entry: 32-bit BGRA bottom-up plus an
// all-zero AND mask (the alpha channel carries the shape).
func dib(img *image.NRGBA) []byte {
	n := img.Bounds().Dx()
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	w(uint32(40))
	w(int32(n))
	w(int32(2 * n))
	w(uint16(1))
	w(uint16(32))
	w(uint32(0))
	w(uint32(0))
	w(int32(0))
	w(int32(0))
	w(uint32(0))
	w(uint32(0))
	for y := n - 1; y >= 0; y-- {
		for x := 0; x < n; x++ {
			c := img.NRGBAAt(x, y)
			// Premultiplied alpha is not required for ICO; store straight.
			b.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	mask := make([]byte, (n+31)/32*4*n)
	b.Write(mask)
	return b.Bytes()
}

func ico(fill color.NRGBA) []byte {
	var imgs [][]byte
	for _, s := range icoSizes {
		imgs = append(imgs, dib(render(s, fill)))
	}
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	w(uint16(0))
	w(uint16(1))
	w(uint16(len(icoSizes)))
	off := 6 + 16*len(icoSizes)
	for i, s := range icoSizes {
		b.Write([]byte{byte(s), byte(s), 0, 0})
		w(uint16(1))
		w(uint16(32))
		w(uint32(len(imgs[i])))
		w(uint32(off))
		off += len(imgs[i])
	}
	for _, d := range imgs {
		b.Write(d)
	}
	return b.Bytes()
}

func main() {
	for _, v := range variants {
		var pb bytes.Buffer
		if err := png.Encode(&pb, render(pngSize, v.fill)); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(v.name+".png", pb.Bytes(), 0o644); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(v.name+".ico", ico(v.fill), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
