//go:build !dot && !spot

package display

import (
	"testing"
	"time"
)

func TestSliderGlidesToALevelSetElsewhere(t *testing.T) {
	var g glide
	t0 := time.Now()
	if v, moving := g.toward(0.2, false, t0); v != 0.2 || moving {
		t.Fatalf("first sight: %v %v, want 0.2 at once", v, moving)
	}
	// The level jumps to 0.8: one frame later the slider is on its way, not there.
	v, moving := g.toward(0.8, false, t0.Add(33*time.Millisecond))
	if !moving || v <= 0.2 || v >= 0.8 {
		t.Fatalf("a frame on: %v %v, want between 0.2 and 0.8, moving", v, moving)
	}
	// And there within a third of a second.
	at := t0.Add(33 * time.Millisecond)
	for range 10 {
		at = at.Add(33 * time.Millisecond)
		v, moving = g.toward(0.8, false, at)
	}
	if v != 0.8 || moving {
		t.Fatalf("after 360 ms: %v %v, want 0.8 and still", v, moving)
	}
}

func TestSliderUnderAFingerFollowsItExactly(t *testing.T) {
	var g glide
	t0 := time.Now()
	g.toward(0.2, false, t0)
	if v, moving := g.toward(0.9, true, t0.Add(10*time.Millisecond)); v != 0.9 || moving {
		t.Fatalf("held: %v %v, want 0.9 at once", v, moving)
	}
}

func TestSliderDoesNotGlideFromAStaleLevel(t *testing.T) {
	var g glide
	t0 := time.Now()
	g.toward(0.2, false, t0)
	if v, _ := g.toward(0.7, false, t0.Add(5*time.Second)); v != 0.7 {
		t.Fatalf("back after the panel was away: %v, want 0.7 at once", v)
	}
}
