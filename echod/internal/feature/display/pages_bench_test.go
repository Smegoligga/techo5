//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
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
		{"nowplaying-art", scene{now: at, phase: "idle", nowPlaying: true, playing: true, weather: home.Weather{Condition: "partlycloudy", Temp: "7°"},
			radio: home.Radio{Playing: true, Now: "Music Assistant", Title: "VICODIN", Artist: "1nonly", Music: true, Art: benchArt()}}},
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

// benchArt is a cover as the page has it, the screen's size, light and dark across it.
func benchArt() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, showWide, showHigh))
	for y := range showHigh {
		for x := range showWide {
			img.SetRGBA(x, y, color.RGBA{uint8(x / 4), uint8(255 - y/2), uint8((x + y) / 6), 255})
		}
	}
	return img
}
