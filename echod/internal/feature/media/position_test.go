package media

import (
	"testing"
	"time"
)

// A track played again after a pause, with no new position said, moves on from where it stood; a pause
// with none said stops it where it is.
func TestThePositionMovesWithTheRoom(t *testing.T) {
	t0 := time.Unix(1000, 0)
	SetPosition(Position{Title: "Song", At: t0, Pos: 30 * time.Second, Dur: 3 * time.Minute, Rate: 0})
	defer ClearPosition()
	PositionPlaying(true, t0.Add(10*time.Second))
	p, _ := TrackPosition("Song")
	if got := p.Now(t0.Add(15 * time.Second)); got != 35*time.Second {
		t.Errorf("5 s after playing again: %v, want 35s", got)
	}
	PositionPlaying(false, t0.Add(20*time.Second))
	p, _ = TrackPosition("Song")
	if got := p.Now(t0.Add(60 * time.Second)); got != 40*time.Second {
		t.Errorf("paused at 40 s, a while later: %v, want 40s", got)
	}
	// A position already moving is left as its source said.
	SetPosition(Position{Title: "Song", At: t0, Pos: 0, Rate: 1})
	PositionPlaying(true, t0.Add(time.Hour))
	if p, _ := TrackPosition("Song"); p.At != t0 {
		t.Errorf("a moving position was re-anchored: %+v", p)
	}
}
