//go:build !dot && !spot

package display

import (
	"image"
	"image/draw"
	"testing"
	"time"
)

// Fresh captions come in over a moment; captions already up stay put while their words change.
func TestCaptionsRiseIntoPlace(t *testing.T) {
	sheetEnter = 200 * time.Millisecond
	defer func() { sheetEnter = 0 }()
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	white := func() { draw.Draw(r.dst, r.dst.Rect, image.NewUniform(white255), image.Point{}, draw.Src) }
	at := image.Pt(r.w/2, r.h-r.s(10))
	t0 := time.Now()

	white()
	r.captions(scene{now: t0}, "hello", cream)
	if got := r.dst.RGBAAt(at.X, at.Y).R; got < 200 {
		t.Fatalf("first frame: the card is already there (%d)", got)
	}
	if !r.captionsEntering(t0.Add(50 * time.Millisecond)) {
		t.Fatal("not entering 50 ms in")
	}

	white()
	r.captionsHad = true // as the frame before had them
	r.captions(scene{now: t0.Add(time.Second)}, "hello there", cream)
	if got := r.dst.RGBAAt(at.X, at.Y).R; got > 60 {
		t.Fatalf("a second on: the card is not in (%d)", got)
	}
	if r.captionsEntering(t0.Add(time.Second)) {
		t.Fatal("still entering a second on")
	}
}
