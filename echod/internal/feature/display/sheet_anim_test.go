//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"testing"
	"time"
)

// Previews and tests draw sheets whole; TestSheetComesIn puts the animation back for itself.
func init() { sheetEnter = 0 }

func TestSheetComesIn(t *testing.T) {
	sheetEnter = 200 * time.Millisecond
	defer func() { sheetEnter = 0 }()
	t0 := time.Now()
	if k := sheetShow("t", t0); k != 0 {
		t.Fatalf("first frame: %v, want 0", k)
	}
	if !sheetsMoving(t0.Add(50 * time.Millisecond)) {
		t.Fatal("not moving 50 ms in")
	}
	if k := sheetShow("t", t0.Add(100*time.Millisecond)); k <= 0.5 || k >= 1 {
		t.Fatalf("100 ms in: %v", k)
	}
	if k := sheetShow("t", t0.Add(250*time.Millisecond)); k != 1 {
		t.Fatalf("250 ms in: %v, want 1", k)
	}
	// Closed for a while and open again: it comes in again.
	if k := sheetShow("t", t0.Add(5*time.Second)); k != 0 {
		t.Fatalf("reopened: %v, want 0", k)
	}
}

func TestAppearInBlendsOverThePage(t *testing.T) {
	r := &renderer{dst: image.NewRGBA(image.Rect(0, 0, 40, 40))}
	for i := range r.dst.Pix {
		r.dst.Pix[i] = 0
	}
	area := image.Rect(10, 10, 30, 30)
	paint := func() {
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				r.dst.SetRGBA(x, y, color.RGBA{200, 200, 200, 255})
			}
		}
	}
	r.appearIn(area, 0.5, 0, paint)
	if got := r.dst.RGBAAt(20, 20).R; got < 95 || got > 105 {
		t.Fatalf("half in: %d, want about 100", got)
	}
	r.appearIn(area, 1, 0, paint)
	if got := r.dst.RGBAAt(20, 20).R; got != 200 {
		t.Fatalf("all in: %d, want 200", got)
	}
}
