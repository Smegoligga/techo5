//go:build !dot && !spot

package display

import (
	"bytes"
	"image"
	"image/color"
	"math"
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

// roundShadowEveryPixel is roundShadowIn as it was, with no mask: a shade and a blend for every pixel
// outside the card's covered middle.
func (r *paint) roundShadowEveryPixel(b image.Rectangle, rad, blur float64, dy int, alpha float64, clip image.Rectangle) {
	x0, y0, x1, y1 := rectF(b.Add(image.Pt(0, dy)))
	pad := int(blur) + 1
	black := color.RGBA{0, 0, 0, 255}
	covered := b.Inset(int(rad) + 2)
	area := image.Rect(b.Min.X-pad, b.Min.Y+dy-pad, b.Max.X+pad, b.Max.Y+dy+pad).Intersect(clip)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if y >= covered.Min.Y && y < covered.Max.Y && x == covered.Min.X {
				x = covered.Max.X
			}
			d := rrDist(float64(x)+0.5, float64(y)+0.5, x0, y0, x1, y1, rad)
			f := 1 - clamp01((d+blur*0.3)/(blur*1.3))
			r.blendAt(x, y, black, alpha*f*f)
		}
	}
}

func TestRoundShadowMatchesEveryPixelBlending(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for i := range 2000 {
		bg := image.NewRGBA(image.Rect(0, 0, 320, 200))
		rng.Read(bg.Pix)
		w, h := 1+rng.Intn(300), 1+rng.Intn(180)
		x, y := rng.Intn(360)-40, rng.Intn(240)-40
		b := image.Rect(x, y, x+w, y+h)
		rad := rng.Float64() * float64(min(w, h)) / 2
		blur := 1 + rng.Float64()*30
		dy := rng.Intn(12)
		alpha := 0.05 + 0.9*rng.Float64()
		clip := bg.Rect
		if rng.Intn(3) == 0 {
			clip = image.Rect(rng.Intn(100), rng.Intn(60), 200+rng.Intn(200), 120+rng.Intn(120))
		}
		fast, slow := newRenderer(image.NewRGBA(bg.Rect)), newRenderer(image.NewRGBA(bg.Rect))
		copy(fast.dst.Pix, bg.Pix)
		copy(slow.dst.Pix, bg.Pix)
		fast.roundShadowIn(b, rad, blur, dy, alpha, clip, nil)
		slow.roundShadowEveryPixel(b, rad, blur, dy, alpha, clip)
		if !bytes.Equal(fast.dst.Pix, slow.dst.Pix) {
			t.Fatalf("case %d: %v radius %.1f blur %.1f differs", i, b, rad, blur)
		}
	}
}

// clamp01 and rrDist, with min and max written out for 32-bit ARM, give what the builtins gave, to
// the bit.
func TestClampAndDistanceMatchTheBuiltins(t *testing.T) {
	clampWas := func(v float64) float64 { return max(0, min(1, v)) }
	distWas := func(px, py, x0, y0, x1, y1, rad float64) float64 {
		qx := math.Abs(px-(x0+x1)/2) - ((x1-x0)/2 - rad)
		qy := math.Abs(py-(y0+y1)/2) - ((y1-y0)/2 - rad)
		ox, oy := max(qx, 0), max(qy, 0)
		return math.Sqrt(ox*ox+oy*oy) + min(max(qx, qy), 0) - rad
	}
	same := func(a, b float64) bool {
		return math.Float64bits(a) == math.Float64bits(b) || (math.IsNaN(a) && math.IsNaN(b))
	}
	for _, v := range []float64{0, math.Copysign(0, -1), 1, -1, 0.5, 2, math.NaN(), math.Inf(1), math.Inf(-1), 1e-300} {
		if !same(clamp01(v), clampWas(v)) {
			t.Errorf("clamp01(%v) = %v, want %v", v, clamp01(v), clampWas(v))
		}
	}
	rng := rand.New(rand.NewSource(3))
	for i := range 200000 {
		v := rng.NormFloat64()
		if !same(clamp01(v), clampWas(v)) {
			t.Fatalf("clamp01(%v)", v)
		}
		x0, y0 := float64(rng.Intn(400)), float64(rng.Intn(300))
		x1, y1 := x0+float64(1+rng.Intn(300)), y0+float64(1+rng.Intn(200))
		rad := float64(rng.Intn(int(min(x1-x0, y1-y0))/2 + 1))
		if i%3 == 0 {
			rad = rng.Float64() * min(x1-x0, y1-y0) / 2
		}
		px, py := float64(rng.Intn(800)-100)+0.5, float64(rng.Intn(600)-100)+0.5
		if a, b := rrDist(px, py, x0, y0, x1, y1, rad), distWas(px, py, x0, y0, x1, y1, rad); !same(a, b) {
			t.Fatalf("rrDist(%v,%v in %v,%v,%v,%v r%v) = %v, want %v", px, py, x0, y0, x1, y1, rad, a, b)
		}
	}
}

// dimAll, two channels to a multiply, darkens each as the one-at-a-time sums did, alpha untouched.
func TestDimAllMatchesChannelByChannel(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	for _, by := range []float64{0, 0.001, 0.25, 0.5, 0.62, 0.9, 0.999, 1, -0.5} {
		img := image.NewRGBA(image.Rect(0, 0, 61, 7))
		rng.Read(img.Pix)
		want := append([]uint8(nil), img.Pix...)
		k := uint32((1 - by) * 256)
		for i := 0; i+3 < len(want); i += 4 {
			want[i] = uint8(uint32(want[i]) * k >> 8)
			want[i+1] = uint8(uint32(want[i+1]) * k >> 8)
			want[i+2] = uint8(uint32(want[i+2]) * k >> 8)
		}
		r := newRenderer(img)
		r.dimAll(by)
		if !bytes.Equal(img.Pix, want) {
			t.Errorf("dimAll(%v) differs", by)
		}
	}
}
