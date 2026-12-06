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

// The washed cover kept between frames is the one drawn afresh: the same page, to the byte, frame
// after frame, and again for a new cover and a logo, which has see-through pixels and is never kept.
func TestKeptCoverDrawsTheSame(t *testing.T) {
	at := time.Date(2026, 12, 6, 23, 40, 0, 0, time.Local)
	logo := image.NewRGBA(image.Rect(0, 0, showWide, showHigh)) // all see-through
	for _, art := range []*image.RGBA{benchArt(), benchArt(), logo} {
		s := scene{now: at, phase: "idle", nowPlaying: true, playing: true,
			radio: home.Radio{Playing: true, Now: "Music Assistant", Title: "VICODIN", Artist: "1nonly", Music: true, Art: art, Logo: art == logo}}
		kept := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
		kept.draw(s)
		for range 2 {
			kept.draw(s)
			fresh := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
			fresh.draw(s)
			if string(kept.dst.Pix) != string(fresh.dst.Pix) {
				t.Fatalf("a frame from the kept cover differs from one drawn afresh (logo %v)", art == logo)
			}
		}
		if (kept.coverBack.img != nil) == (art == logo) {
			t.Errorf("kept %v for a logo %v", kept.coverBack.img != nil, art == logo)
		}
	}
}
