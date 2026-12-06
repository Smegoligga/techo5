//go:build !dot && !spot

package display

import (
	"fmt"
	"image"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/layout"
)

// Pages move rather than jump: when the page on the screen changes (the clock to the settings, the
// music panel coming up, a drawer tab to the next), the new page eases in over the one it replaces for
// pageMoveFor, fading in and settling a few pixels from the side it came from: down from the top for
// the settings, up from the bottom for the music panel and the deck, from the right for the drawer,
// and back to the clock by fading alone. Where speed is the point it does not: a voice turn, a ring, a
// call, a video or a camera's picture, the night's red clock.
//
// It costs a copy of the screen when the page changes and a blend a frame while it moves, some seven
// frames: the pages themselves are drawn as they always are.

const (
	pageMoveFor   = 240 * time.Millisecond
	pageMoveFrame = 33 * time.Millisecond
)

// pageMove is the move in progress, kept by the frame's goroutine.
var pageMove struct {
	last string      // the page drawn in the frame before
	from *image.RGBA // the screen as it was when the page changed
	at   time.Time   // when it changed; zero when nothing moves
	dx   int         // where the new page starts, settling to nothing
	dy   int
}

// movingPage is which page a frame shows, for telling when it changes; "" for a frame that never moves in
// (pageMove's exceptions).
func movingPage(s scene, ringing, calling bool) string {
	switch {
	case ringing || calling || s.showVideo || s.showCamera || s.showCast || s.redClock || s.updateActive || s.setupAsking:
		return ""
	case s.phase == "listening" || s.phase == "thinking" || s.phase == "replying":
		return ""
	case s.showSheet:
		return fmt.Sprintf("sheet:%v", s.sheet.cat)
	case s.showWifi:
		return "wifi"
	case s.showDrawer:
		return fmt.Sprintf("drawer:%v", s.drawerTab)
	case s.custom.name != "":
		return "custom:" + s.custom.name + customSubpage(s)
	case s.showDeck:
		return "deck"
	case s.addonPage != nil:
		return "addon"
	case s.showDash:
		return "dash"
	case s.showCalendar:
		return "calendar"
	case s.showRadar:
		return "radar"
	case s.showWeather:
		return "weather"
	case s.nowPlaying:
		return "playing"
	}
	return "clock"
}

// customSubpage is a custom screen's own page within it: the music panel's words.
func customSubpage(s scene) string {
	if mv, ok := s.custom.data.(musicView); ok && mv.lyrics != nil {
		return ":words"
	}
	return ""
}

// pageMoveFrom is where a page coming up after was starts: the side it comes from.
func (r *renderer) pageMoveFrom(was, now string) (dx, dy int) {
	sheet, drawer := strings.HasPrefix(now, "sheet:"), strings.HasPrefix(now, "drawer:")
	switch {
	case sheet && strings.HasPrefix(was, "sheet:"), drawer && strings.HasPrefix(was, "drawer:"):
		return r.s(10), 0 // a category or tab to the next: across, a little
	case sheet:
		return 0, -r.s(14)
	case drawer:
		return r.s(18), 0
	case now == "clock" || now == "playing" && was != "clock":
		return 0, 0 // going back: a fade
	case was == "custom:music:words" && now == "custom:music":
		return 0, 0
	}
	return 0, r.s(12)
}

// pageMoveStart is called with the frame's scene before it is drawn: a change of page keeps the screen
// as it is, for the new page to move in over.
func (d *Display) pageMoveStart(s scene, ringing, calling bool, now time.Time) {
	page := movingPage(s, ringing, calling)
	if page == "" || d.r == nil || !pageMovesOn() {
		pageMove.last, pageMove.at = page, time.Time{}
		return
	}
	if pageMove.last != "" && page != pageMove.last {
		if pageMove.from == nil || pageMove.from.Rect != d.r.dst.Rect {
			pageMove.from = image.NewRGBA(d.r.dst.Rect)
		}
		copy(pageMove.from.Pix, d.r.dst.Pix)
		pageMove.at = now
		pageMove.dx, pageMove.dy = d.r.pageMoveFrom(pageMove.last, page)
	}
	pageMove.last = page
}

// pageMoving is whether a page is moving in at now.
func pageMoving(now time.Time) bool {
	return !pageMove.at.IsZero() && now.Sub(pageMove.at) < pageMoveFor
}

// pageMoveBlend lays the frame just drawn over the screen it replaces, as far as the move has got, and
// reports whether it is still moving.
func (r *renderer) pageMoveBlend(now time.Time) bool {
	if !pageMoving(now) || pageMove.from == nil || pageMove.from.Rect != r.dst.Rect {
		pageMove.at = time.Time{}
		return false
	}
	k := easeOut(float64(now.Sub(pageMove.at)) / float64(pageMoveFor))
	blendShifted(r.dst, pageMove.from, k, int(float64(pageMove.dx)*(1-k)), int(float64(pageMove.dy)*(1-k)))
	return true
}

// blendShifted makes dst the page in it, moved by dx, dy and at k, over from at 1-k. The page's own
// pixels past its edge, where it moved away from, are its edge's.
func blendShifted(dst, from *image.RGBA, k float64, dx, dy int) {
	a := uint32(min(max(k, 0), 1)*256 + 0.5)
	b := 256 - a
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	row := func(y int) {
		sy := min(max(y-dy, 0), h-1)
		do, so, fo := y*dst.Stride, sy*dst.Stride, y*from.Stride
		if dx == 0 {
			d, s, f := dst.Pix[do:do+4*w], dst.Pix[so:so+4*w], from.Pix[fo:fo+4*w]
			for i := 0; i < len(d); i += 4 {
				d[i] = uint8((uint32(s[i])*a + uint32(f[i])*b) >> 8)
				d[i+1] = uint8((uint32(s[i+1])*a + uint32(f[i+1])*b) >> 8)
				d[i+2] = uint8((uint32(s[i+2])*a + uint32(f[i+2])*b) >> 8)
				d[i+3] = 255
			}
			return
		}
		// Across: read the row whole first, as its own pixels are written over.
		src := append(rowBuf[:0], dst.Pix[so:so+4*w]...)
		rowBuf = src
		for x := range w {
			sx := min(max(x-dx, 0), w-1)
			i, j, f := do+4*x, 4*sx, fo+4*x
			dst.Pix[i] = uint8((uint32(src[j])*a + uint32(from.Pix[f])*b) >> 8)
			dst.Pix[i+1] = uint8((uint32(src[j+1])*a + uint32(from.Pix[f+1])*b) >> 8)
			dst.Pix[i+2] = uint8((uint32(src[j+2])*a + uint32(from.Pix[f+2])*b) >> 8)
			dst.Pix[i+3] = 255
		}
	}
	// A page moved down reads rows above the one written: from the bottom up, each row is read before
	// it is written over; moved up, from the top down.
	if dy > 0 {
		for y := h - 1; y >= 0; y-- {
			row(y)
		}
		return
	}
	for y := range h {
		row(y)
	}
}

var rowBuf []byte

// pageMovesOn is whether pages move: off with a file named reduce-motion in the state directory, for
// a screen that should only ever jump.
func pageMovesOn() bool {
	reduceMotion.once.Do(func() {
		_, err := os.Stat(layout.StateDir + "/reduce-motion")
		reduceMotion.on = err == nil
	})
	return !reduceMotion.on
}

var reduceMotion struct {
	once sync.Once
	on   bool
}
