//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
)

// Over a white cover the now-playing page's words keep a dark edge, as the slideshow's do: the time
// was pale on pale grey.
func TestNowPlayingWordsStandOutOnAWhiteCover(t *testing.T) {
	white := image.NewRGBA(image.Rect(0, 0, showWide, showHigh))
	draw.Draw(white, white.Rect, image.NewUniform(color.RGBA{255, 255, 255, 255}), image.Point{}, draw.Src)
	at := time.Date(2026, 12, 6, 23, 40, 0, 0, time.Local)
	s := scene{now: at, phase: "idle", nowPlaying: true, playing: true, weather: home.Weather{Condition: "partlycloudy", Temp: "7°"},
		radio: home.Radio{Playing: true, Now: "Music Assistant", Title: "VICODIN", Artist: "1nonly", Music: true, Art: white}}
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	r.draw(s)
	// Without help every pixel there is the washed white or the pale letters; with it the letters have
	// a dark edge round them.
	dark := 0
	for y := r.s(25); y < r.s(75); y++ {
		for x := showWide - r.s(200); x < showWide-r.s(30); x++ {
			c := r.dst.RGBAAt(x, y)
			if 0.3*float64(c.R)+0.59*float64(c.G)+0.11*float64(c.B) < 80 {
				dark++
			}
		}
	}
	if dark < 200 {
		t.Errorf("%d dark pixels round the time: it has no edge to stand on", dark)
	}
}
