//go:build !dot && !spot

package display

import (
	"image"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/lib/fonts"
	"golang.org/x/image/font"
)

// unkeyable is a face no map can take as a key: a slice in it.
type unkeyable struct {
	font.Face
	_ []int
}

// Kept widths are the measured ones, and a face that cannot be a key is still measured, every time.
func TestWidthsKeptAreMeasured(t *testing.T) {
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, 960, 480)))
	face := r.small
	if face == nil {
		t.Skip("no fonts")
	}
	for _, s := range []string{"Theme", "Brightness", "Not for me", "Theme", ""} {
		if got, want := r.width(face, s), fonts.MeasureString(face, s).Ceil(); got != want {
			t.Errorf("width(%q) = %d, want %d", s, got, want)
		}
	}
	odd := unkeyable{Face: face}
	for range 2 {
		if got, want := r.width(odd, "Theme"), fonts.MeasureString(face, "Theme").Ceil(); got != want {
			t.Errorf("unkeyable face: width = %d, want %d", got, want)
		}
	}
}
