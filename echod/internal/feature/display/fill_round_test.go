//go:build !dot && !spot

package display

import (
	"bytes"
	"image"
	"image/color"
	"math/rand"
	"testing"
)

// fillRoundEveryPixel is fillRound as it was, a distance and a blend for every pixel: what the faster
// one has to match to the bit.
func (r *renderer) fillRoundEveryPixel(b image.Rectangle, rad float64, c color.RGBA) {
	a := float64(c.A) / 255
	solid := color.RGBA{uint8(float64(c.R) / a), uint8(float64(c.G) / a), uint8(float64(c.B) / a), 255}
	x0, y0, x1, y1 := rectF(b)
	b = b.Intersect(r.dst.Rect)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			cover := clamp01(0.5 - rrDist(float64(x)+0.5, float64(y)+0.5, x0, y0, x1, y1, rad))
			r.blendAt(x, y, solid, cover*a)
		}
	}
}

func TestFillRoundMatchesEveryPixelBlending(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for i := range 300 {
		bg := image.NewRGBA(image.Rect(0, 0, 200, 120))
		rng.Read(bg.Pix)
		w, h := 1+rng.Intn(230), 1+rng.Intn(140)
		x, y := rng.Intn(240)-40, rng.Intn(160)-40
		b := image.Rect(x, y, x+w, y+h)
		rad := rng.Float64() * float64(min(w, h)) / 2
		c := fadeTo(color.RGBA{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), 255}, 0.05+0.9*rng.Float64())
		fast, slow := newRenderer(image.NewRGBA(bg.Rect)), newRenderer(image.NewRGBA(bg.Rect))
		copy(fast.dst.Pix, bg.Pix)
		copy(slow.dst.Pix, bg.Pix)
		fast.fillRound(b, rad, c)
		slow.fillRoundEveryPixel(b, rad, c)
		if !bytes.Equal(fast.dst.Pix, slow.dst.Pix) {
			t.Fatalf("case %d: %v radius %.1f in %v differs", i, b, rad, c)
		}
	}
}
