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

// Captions fade from the page once the turn is over, rather than vanishing in one frame.
func TestCaptionsFadeOut(t *testing.T) {
	sheetEnter = 200 * time.Millisecond
	defer func() { sheetEnter = 0 }()
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	white := func() { draw.Draw(r.dst, r.dst.Rect, image.NewUniform(white255), image.Point{}, draw.Src) }
	at := image.Pt(r.w/2, r.h-r.s(10))
	t0 := time.Now()
	white()
	r.captionsHad = true
	r.captionsFrom = t0.Add(-time.Second)
	r.captions(scene{now: t0}, "hello", cream)

	// The next frame has none.
	white()
	r.captionsHad = true
	r.setCaptionsAt(image.Rectangle{})
	if !r.captionsLeave(t0.Add(40 * time.Millisecond)) {
		t.Fatal("not fading the frame after")
	}
	if got := r.dst.RGBAAt(at.X, at.Y).R; got < 40 || got > 230 {
		t.Fatalf("fading: %d, want between the card and the page", got)
	}
	white()
	r.captionsHad = false
	if r.captionsLeave(t0.Add(time.Second)) {
		t.Fatal("still fading a second on")
	}
	if got := r.dst.RGBAAt(at.X, at.Y).R; got != 255 {
		t.Fatalf("gone: %d, want the page", got)
	}
}
