//go:build !dot && !spot

package display

import (
	"image"
	"testing"
	"time"
)

// Frames of the pages most often up, as the Echo draws them: what each costs.
func BenchmarkPagesOnTheEcho(b *testing.B) {
	at := time.Date(2026, 10, 20, 9, 30, 0, 0, time.Local)
	for _, c := range []struct {
		name string
		s    scene
	}{
		{"clock", scene{now: at, phase: "idle"}},
		{"clock-listening", scene{now: at, phase: "idle", cue: "listening", since: at}},
		{"clock-captions", scene{now: at, phase: "idle", cue: "replying", since: at, reply: "It is sunny and 72 degrees."}},
		{"sun", scene{now: at, phase: "idle", style: styleFacts{kind: styleSun, chosen: true, sunOK: true,
			rise: time.Date(2026, 10, 20, 7, 25, 0, 0, time.Local), set: time.Date(2026, 10, 20, 18, 5, 0, 0, time.Local)}}},
		{"sun-captions", scene{now: at, phase: "idle", cue: "replying", since: at, reply: "It is sunny and 72 degrees.",
			style: styleFacts{kind: styleSun, chosen: true, sunOK: true,
				rise: time.Date(2026, 10, 20, 7, 25, 0, 0, time.Local), set: time.Date(2026, 10, 20, 18, 5, 0, 0, time.Local)}}},
		{"clock-pill", scene{now: at, phase: "idle", voicePlay: &voicePlayView{line: "Starting VICODIN · 1nonly", show: 1, since: time.Second}}},
	} {
		b.Run(c.name, func(b *testing.B) {
			r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
			r.draw(c.s)
			b.ResetTimer()
			for range b.N {
				c.s.now = c.s.now.Add(33 * time.Millisecond)
				r.draw(c.s)
			}
		})
	}
}
