//go:build !dot && !spot

package display

import (
	"image"
	"sync"
	"time"
)

// A settings sheet used to appear and vanish in one frame. It now drops a little way into place as it
// fades in over the page.

// sheetEnter is how long a sheet takes to come in. A variable so tests draw it whole at once.
var sheetEnter = 200 * time.Millisecond

// sheetDrop is how far above its place a sheet starts, unscaled.
const sheetDrop = 18

var sheetAnim struct {
	sync.Mutex
	drawn  map[string]time.Time // when each kind of sheet was last drawn
	opened map[string]time.Time // and when it came up
}

// sheetShow is how far in the sheet of this kind is, 0 to 1, as it is drawn at now: a sheet not drawn
// in the last few frames is coming up afresh.
func sheetShow(kind string, now time.Time) float64 {
	if sheetEnter <= 0 {
		return 1
	}
	sheetAnim.Lock()
	defer sheetAnim.Unlock()
	if sheetAnim.drawn == nil {
		sheetAnim.drawn, sheetAnim.opened = map[string]time.Time{}, map[string]time.Time{}
	}
	if last, ok := sheetAnim.drawn[kind]; !ok || now.Sub(last) > 1200*time.Millisecond || now.Before(last) {
		sheetAnim.opened[kind] = now
	}
	sheetAnim.drawn[kind] = now
	return easeOut(float64(now.Sub(sheetAnim.opened[kind])) / float64(sheetEnter))
}

// sheetsMoving is whether a sheet drawn lately is still coming in, so the page keeps a quick pace.
func sheetsMoving(now time.Time) bool {
	if sheetEnter <= 0 {
		return false
	}
	sheetAnim.Lock()
	defer sheetAnim.Unlock()
	for kind, at := range sheetAnim.opened {
		if now.Sub(sheetAnim.drawn[kind]) < 1200*time.Millisecond && now.Sub(at) < sheetEnter {
			return true
		}
	}
	return false
}

// sheetMoveKey is the sheets' part of a kept page's key: the frame's own time while one comes in.
func sheetMoveKey(now time.Time) string {
	if sheetsMoving(now) {
		return now.Format("|sheet:.000")
	}
	return ""
}

// appearIn draws with draw, then lays what it drew in area over what was there at k, dropped by dy:
// the sheet as far in as it has got.
func (r *renderer) appearIn(area image.Rectangle, k float64, dy int, draw func()) {
	area = area.Intersect(r.dst.Rect)
	if k >= 1 || area.Empty() {
		draw()
		return
	}
	k = max(k, 0)
	w, h := area.Dx(), area.Dy()
	before := make([]uint8, 4*w*h)
	row := func(buf []uint8, y int) []uint8 { return buf[4*w*(y-area.Min.Y) : 4*w*(y-area.Min.Y+1)] }
	at := func(y int) []uint8 { o := r.dst.PixOffset(area.Min.X, y); return r.dst.Pix[o : o+4*w] }
	for y := area.Min.Y; y < area.Max.Y; y++ {
		copy(row(before, y), at(y))
	}
	draw()
	after := make([]uint8, 4*w*h)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		copy(row(after, y), at(y))
	}
	a := uint32(k*256 + 0.5)
	b := 256 - a
	shift := int(float64(dy) * (1 - k))
	for y := area.Min.Y; y < area.Max.Y; y++ {
		d, was := at(y), row(before, y)
		sy := y + shift
		if sy < area.Min.Y || sy >= area.Max.Y {
			copy(d, was) // above where the dropped sheet has reached: still the page
			continue
		}
		s := row(after, sy)
		for i := 0; i < len(d); i += 4 {
			d[i] = uint8((uint32(s[i])*a + uint32(was[i])*b) >> 8)
			d[i+1] = uint8((uint32(s[i+1])*a + uint32(was[i+1])*b) >> 8)
			d[i+2] = uint8((uint32(s[i+2])*a + uint32(was[i+2])*b) >> 8)
			d[i+3] = 255
		}
	}
}
