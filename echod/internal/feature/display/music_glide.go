//go:build !dot && !spot

package display

import (
	"math"
	"sync"
	"time"
)

// A level set from elsewhere (the device's buttons, Home Assistant, a voice "volume up") used to jump
// the panel's slider straight there. The slider glides to it instead; under a finger it follows the
// finger exactly.

// glideTau is how quickly a slider closes on its level: two thirds of the way in this long.
const glideTau = 60 * time.Millisecond

// glide is one slider's shown level.
type glide struct {
	shown float64
	at    time.Time
}

// toward moves the shown level toward target as of now and reports it, and whether it is still
// moving. held is a finger on the slider: the level is the finger's, shown at once.
func (g *glide) toward(target float64, held bool, now time.Time) (float64, bool) {
	if held || g.at.IsZero() || now.Sub(g.at) > time.Second {
		// Held, or the first sight of it, or the panel was away: no glide from a stale value.
		g.shown, g.at = target, now
		return target, false
	}
	dt := now.Sub(g.at)
	g.at = now
	g.shown = target + (g.shown-target)*math.Exp(-float64(dt)/float64(glideTau))
	if math.Abs(g.shown-target) < 0.004 {
		g.shown = target
		return target, false
	}
	return g.shown, true
}

var musicGlides struct {
	sync.Mutex
	vol, bright glide
}

// glideSliders eases the view's volume and brightness toward what they are, and says whether either
// is still on its way.
func glideSliders(mv *musicView, now time.Time) bool {
	musicGlides.Lock()
	defer musicGlides.Unlock()
	vol, a := musicGlides.vol.toward(mv.vol.level, mv.drag == "vol", now)
	bright, b := musicGlides.bright.toward(float64(mv.bright)/100, mv.drag == "bright", now)
	mv.vol.level = vol
	mv.brightShown = bright
	return a || b
}
