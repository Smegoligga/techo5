//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
)

func solidCanvas(c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, showWide, showHigh))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	return img
}

// At the start of a move the screen is the page before; at its end the new page, where it belongs.
func TestAPageMovesFromTheOldToTheNew(t *testing.T) {
	from := solidCanvas(color.RGBA{0, 0, 0, 255})
	for _, c := range []struct {
		k      float64
		dx, dy int
		want   uint8
	}{{0, 0, 0, 0}, {1, 0, 0, 200}, {0.5, 0, 0, 100}, {1, 0, 12, 200}, {1, 18, 0, 200}, {0, 0, -14, 0}} {
		dst := solidCanvas(color.RGBA{200, 200, 200, 255})
		blendShifted(dst, from, c.k, c.dx, c.dy)
		if got := int(dst.RGBAAt(showWide/2, showHigh/2).R); got < int(c.want)-1 || got > int(c.want)+1 {
			t.Errorf("k=%.1f shift %d,%d: %d, want %d", c.k, c.dx, c.dy, got, c.want)
		}
	}
}

// A page moving up from below is drawn lower than it belongs while it moves: its rows come from above.
func TestAMovingPageIsShifted(t *testing.T) {
	from := solidCanvas(color.RGBA{0, 0, 0, 255})
	dst := solidCanvas(color.RGBA{0, 0, 0, 255})
	dst.SetRGBA(100, 100, color.RGBA{255, 255, 255, 255})
	blendShifted(dst, from, 1, 0, 10)
	if dst.RGBAAt(100, 110).R != 255 || dst.RGBAAt(100, 100).R != 0 {
		t.Errorf("moved down by 10: at 110 %d, at 100 %d", dst.RGBAAt(100, 110).R, dst.RGBAAt(100, 100).R)
	}
	dst = solidCanvas(color.RGBA{0, 0, 0, 255})
	dst.SetRGBA(100, 100, color.RGBA{255, 255, 255, 255})
	blendShifted(dst, from, 1, 10, 0)
	if dst.RGBAAt(110, 100).R != 255 {
		t.Errorf("moved right by 10: at 110 %d", dst.RGBAAt(110, 100).R)
	}
	dst = solidCanvas(color.RGBA{0, 0, 0, 255})
	dst.SetRGBA(100, 100, color.RGBA{255, 255, 255, 255})
	blendShifted(dst, from, 1, 0, -10)
	if dst.RGBAAt(100, 90).R != 255 {
		t.Errorf("moved up by 10: at 90 %d", dst.RGBAAt(100, 90).R)
	}
}

// Where speed is the point nothing moves: a voice turn, a ring, a call, a video, the red clock.
func TestNothingMovesWhereSpeedMatters(t *testing.T) {
	for name, c := range map[string]struct {
		s                scene
		ringing, calling bool
	}{
		"listening": {s: scene{phase: "listening"}},
		"ringing":   {s: scene{phase: "idle"}, ringing: true},
		"calling":   {s: scene{phase: "idle"}, calling: true},
		"video":     {s: scene{phase: "idle", showVideo: true}},
		"red clock": {s: scene{phase: "idle", redClock: true}},
	} {
		if p := movingPage(c.s, c.ringing, c.calling); p != "" {
			t.Errorf("%s: moves as %q", name, p)
		}
	}
	if !strings.HasPrefix(movingPage(scene{phase: "idle", showSheet: true}, false, false), "sheet:") {
		t.Error("the settings do not move in")
	}
	words := scene{phase: "idle", custom: customView{name: musicScreenID, data: musicView{lyrics: &lyricsView{}}}}
	if movingPage(words, false, false) != "custom:music:words" {
		t.Error("the words' page is not a page of its own")
	}
}

// A frame of a move costs a blend of the screen: on a Pi 5 about a millisecond, some four to six on
// the Show, for seven frames.
func BenchmarkPageMove(b *testing.B) {
	from := solidCanvas(color.RGBA{10, 20, 30, 255})
	dst := solidCanvas(color.RGBA{200, 200, 200, 255})
	for b.Loop() {
		blendShifted(dst, from, 0.5, 0, 6)
	}
}

// With SHOW_PREVIEW set, the music panel coming up over a plain screen is written there, a frame
// every 40 ms.
func TestThePageMovePreviews(t *testing.T) {
	dir := os.Getenv("SHOW_PREVIEW")
	if dir == "" {
		t.Skip("SHOW_PREVIEW is not set")
	}
	start := time.Date(2026, 12, 6, 23, 40, 0, 0, time.Local)
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	clock := solidCanvas(color.RGBA{20, 16, 14, 255})
	mv := testMusicView(start)
	mv.rd = home.Radio{Title: mv.rd.Title, Artist: mv.rd.Artist, Thumb: mv.rd.Thumb, Playing: true}
	pageMove.from, pageMove.at, pageMove.dx, pageMove.dy = clock, start, 0, r.s(12)
	strip := image.NewRGBA(image.Rect(0, 0, showWide, showHigh*4))
	for i := range 4 {
		now := start.Add(time.Duration(i) * 70 * time.Millisecond)
		mv.opened = start
		musicDraw(r, musicScene(now, mv))
		r.pageMoveBlend(now)
		copy(strip.Pix[i*showHigh*strip.Stride:], r.dst.Pix)
	}
	savePreview(t, dir, "page-move", strip)
}
