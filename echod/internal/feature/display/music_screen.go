//go:build !dot && !spot

package display

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
)

// The music panel: a custom screen (custom_screens.go) that a swipe up from the bottom edge of the clock
// brings up, the night clock's included, whether or not anything is playing. Everything for the music on
// one screen, nothing to scroll: the cover, the song and where it is, the buttons (shuffle, back, play,
// forward, repeat), a slider each for the volume and the screen's brightness, and a row of tiles that
// open what has more to it: the words (lyrics_screen.go), Music Assistant's queue and library, the sleep
// timer, and the song's star.
//
// A finger on a slider moves it as it goes (follow mode); anywhere else the finger is handed back to the
// usual gestures, so a swipe down puts the panel away and a swipe across the cover skips the song.

const musicScreenID = "music"

func init() {
	registerScreen(customScreen{
		id: musicScreenID, label: "Music", rank: 10,
		fill:    musicFill,
		draw:    musicDraw,
		gesture: musicGesture,
		next:    musicNext,
		follow:  true,
	})
}

// musicView is a frame of the panel, filled on the frame's goroutine.
type musicView struct {
	rd              home.Radio
	playing, paused bool
	pos             media.Position
	hasPos          bool
	vol             volumeTarget
	bright          int
	brightShown     float64 // the brightness slider's level, gliding to bright (glideSliders)
	gliding         bool
	shuffle         bool
	repeat          string
	modeKnown       bool
	sleepLeft       time.Duration
	faved           bool
	queue, library  bool
	lyric           home.Lyric
	hasLyric        bool
	drag            string // the slider a finger is on: "vol", "bright" or ""
	opened          time.Time
	lyrics          *lyricsView // the words' page, when it is up (lyrics_screen.go)
}

// musicUI is what the panel keeps between frames and fingers.
var musicUI struct {
	sync.Mutex
	drag       string
	level      float64     // the dragged slider's level, ahead of the device saying so
	brightAt   time.Time   // last brightness set while dragging
	opened     time.Time   // when the panel came up, for its entrance
	lastFill   time.Time   // the panel's last frame: a gap means it was away and comes up anew
	lyricsUp   bool        // the words' page is up (lyrics_screen.go)
	lyricsLook bool        // its settings are open
	lyricsAt   time.Time   // when it came up
	visiting   time.Time   // the queue or library opened from the panel: coming back is not up anew
	swipeStart image.Point // where a finger handed back to the gestures came down
	panelLook  bool        // the panel's settings sheet is open
	toggled    string      // the play button's icon as last drawn, and when it last changed (musicTogglePop)
	toggledAt  time.Time
	skipAt     time.Time // Next or Back pressed, for the song to go at once (musicSkip)
	skipTitle  string    // the song it was pressed on
	fav        string    // the heart pressed: "saving", "saved" or "failed", for the tile to say
	favAt      time.Time // when it got there
}

// How long the heart says each: saving until it is answered (or gives up saying so), saved and failed
// for a moment before the tile is itself again.
const (
	musicFavSaving = 10 * time.Second
	musicFavSaid   = 2500 * time.Millisecond
	musicFavMove   = 450 * time.Millisecond // the heart's pop, or its shake
)

// musicSkipFor is how long a skip's song waits dimmed for the next; musicSkipMove how long it takes
// to go.
const (
	musicSkipFor  = 3 * time.Second
	musicSkipMove = 160 * time.Millisecond
)

// musicSkip is how far the song on the panel has gone, 0 to 1, after a Next or Back pressed on it: at
// once, rather than when the server names the next one a second or two later. The next song comes in
// over it as any new song does.
func musicSkip(now time.Time, title string) float64 {
	musicUI.Lock()
	at, was := musicUI.skipAt, musicUI.skipTitle
	musicUI.Unlock()
	since := now.Sub(at)
	if at.IsZero() || was != title || since >= musicSkipFor || since < 0 {
		return 0
	}
	return easeOut(float64(since) / float64(musicSkipMove))
}

// musicFav is what the heart says at now: "" once it has said it.
func musicFav(now time.Time) (state string, since time.Duration) {
	musicUI.Lock()
	state, at := musicUI.fav, musicUI.favAt
	musicUI.Unlock()
	since = now.Sub(at)
	if state == "" || state == "saving" && since > musicFavSaving || state != "saving" && since > musicFavSaid {
		return "", 0
	}
	return state, since
}

// musicFavorite saves the song from the panel's heart, the tile saying so as it goes.
func (d *Display) musicFavorite() {
	musicUI.Lock()
	if musicUI.fav == "saving" && time.Since(musicUI.favAt) < musicFavSaving {
		musicUI.Unlock()
		return // a second press while the first is asked
	}
	musicUI.fav, musicUI.favAt = "saving", time.Now()
	musicUI.Unlock()
	go func() {
		state := "saved"
		if !d.favorite() {
			state = "failed"
		}
		musicUI.Lock()
		musicUI.fav, musicUI.favAt = state, time.Now()
		musicUI.Unlock()
		d.wake()
	}()
}

// musicBrightEvery is the least time between two brightness levels set while a finger slides.
const musicBrightEvery = 80 * time.Millisecond

func musicFill(d *Display, v *customView) {
	now := time.Now()
	rd := home.Get().Radio()
	var mv musicView
	mv.rd = rd
	mv.playing, mv.paused = media.Get().ScreenState()
	if rd.Followed {
		mv.playing, mv.paused = rd.Playing, rd.Paused
	}
	mv.playing, mv.paused = intendedMusic(mv.playing, mv.paused, now)
	mv.pos, mv.hasPos = home.TrackPosition(rd)
	if !mv.playing || mv.paused {
		mv.pos.Rate = 0
	}
	if musicUI.lyricsUp {
		lyricsTimeLog(rd, mv)
	}
	mv.vol = nowPlayingVolume()
	mv.bright = d.ceilingOrDefault()
	mv.shuffle, mv.repeat, mv.modeKnown = media.QueueMode()
	mv.sleepLeft = media.Get().Sleep().Left()
	mv.lyric, mv.hasLyric = home.Get().LyricNow(rd, now)
	lw := nowPlayingLibraryWord()
	mv.library = lw != ""
	mv.queue = queueShown(lw, rd)
	d.mu.Lock()
	mv.faved = d.favedKey != "" && d.favedKey == favKey(rd)
	d.mu.Unlock()

	musicUI.Lock()
	visiting := !musicUI.visiting.IsZero() && now.Sub(musicUI.visiting) < 10*time.Minute
	musicUI.visiting = time.Time{}
	if now.Sub(musicUI.lastFill) > 3*time.Second && !visiting {
		// Up anew: its entrance plays, nothing is held, and the words come up with it when that is
		// the owner's choice and there is a song to show them for.
		musicUI.opened, musicUI.drag, musicUI.lyricsLook, musicUI.panelLook = now, "", false, false
		musicUI.lyricsUp = rd.Title != "" && currentLyricsLook()["auto"] == "on"
		musicUI.lyricsAt = now
	}
	musicUI.lastFill = now
	mv.opened = musicUI.opened
	mv.drag = musicUI.drag
	switch musicUI.drag {
	case "vol":
		mv.vol.level = musicUI.level
	case "bright":
		mv.bright = int(math.Round(musicUI.level * 100))
	}
	lyricsUp := musicUI.lyricsUp
	musicUI.Unlock()
	mv.gliding = glideSliders(&mv, now)
	if mv.playing && !mv.paused {
		// A song playing is somebody listening, and the words are read, not touched: the panel stays.
		d.mu.Lock()
		d.customs.touched = now
		d.mu.Unlock()
	}
	if lyricsUp {
		mv.lyrics = lyricsFill(rd, mv.pos, mv.hasPos, now)
	}
	v.data = mv
}

// musicNext is the panel's pace: smooth while it moves (its entrance, a slider, the words), a few times
// a second while a song plays so its bar creeps on, and the clock's pace otherwise.
func musicNext(s scene) time.Duration {
	mv, _ := s.custom.data.(musicView)
	switch {
	case s.now.Sub(mv.opened) < musicEnter, s.now.Sub(musicChangedAt) < musicSongChange:
		return 33 * time.Millisecond
	case mv.lyrics != nil:
		return lyricsNext(mv, s.now)
	case mv.drag != "":
		return 50 * time.Millisecond
	case mv.gliding, sheetsMoving(s.now):
		return 33 * time.Millisecond
	case musicFavMoving(s.now), musicToggleMoving(s.now):
		return 33 * time.Millisecond
	case musicSkip(s.now, mv.rd.Title) > 0 && musicSkip(s.now, mv.rd.Title) < 1:
		return 33 * time.Millisecond
	case mv.playing && !mv.paused && mv.hasPos:
		return 250 * time.Millisecond
	}
	return time.Second
}

// musicEnter is how long the panel takes to come up.
const musicEnter = 280 * time.Millisecond

// easeOut is a curve that starts fast and settles: things arriving.
func easeOut(t float64) float64 {
	t = min(max(t, 0), 1)
	return 1 - math.Pow(1-t, 3)
}

var (
	white255 = color.RGBA{255, 255, 255, 255}
	black255 = color.RGBA{0, 0, 0, 255}
)

// musicLayout is where everything on the panel is, for drawing and for fingers alike.
type musicLayout struct {
	cover, details      image.Rectangle
	bar                 image.Rectangle // the song's progress
	shuffle, back, play image.Rectangle
	next, repeat        image.Rectangle
	look                image.Rectangle // the panel's own settings (musicSettings)
	volPill, brightPill image.Rectangle
	volTrack, brightTr  image.Rectangle
	tiles               [5]image.Rectangle
}

var musicTiles = [5]string{"lyrics", "queue", "library", "sleep", "star"}

func (r *renderer) musicLayout() musicLayout {
	var l musicLayout
	in := r.s(24)
	top := r.s(customBarH) + r.s(16)
	side := r.s(240)
	l.cover = image.Rect(in, top, in+side, top+side)
	l.details = image.Rect(l.cover.Max.X+r.s(30), top, r.w-in, l.cover.Max.Y)
	l.bar = image.Rect(l.details.Min.X, top+r.s(138), l.details.Max.X, top+r.s(144))

	// The buttons, centered under the bar: the small ones at the ends, play the largest.
	small, mid, big, gap := r.s(48), r.s(58), r.s(72), r.s(22)
	row := small*2 + mid*2 + big + gap*4
	x := l.details.Min.X + (l.details.Dx()-row)/2
	cy := l.cover.Max.Y - big/2 + r.s(2)
	sq := func(x, side int) image.Rectangle { return image.Rect(x, cy-side/2, x+side, cy+side/2) }
	l.shuffle = sq(x, small)
	x += small + gap
	l.back = sq(x, mid)
	x += mid + gap
	l.play = sq(x, big)
	x += big + gap
	l.next = sq(x, mid)
	x += mid + gap
	l.repeat = sq(x, small)
	l.look = sq(l.details.Max.X-small, small)

	// The sliders, side by side.
	y0 := l.cover.Max.Y + r.s(18)
	h := r.s(56)
	half := (r.w - 2*in - r.s(14)) / 2
	l.volPill = image.Rect(in, y0, in+half, y0+h)
	l.brightPill = image.Rect(r.w-in-half, y0, r.w-in, y0+h)
	// A track ends short of its percentage, right of it, by the widest it reads ("100%") and the knob's
	// half, so neither the knob nor the line runs under the number.
	label := r.s(76)
	if r.small != nil {
		label = r.s(18) + r.width(r.small, "100%") + r.s(24)
	}
	track := func(p image.Rectangle) image.Rectangle {
		cy := p.Min.Y + p.Dy()/2
		return image.Rect(p.Min.X+r.s(62), cy-r.s(5), p.Max.X-label, cy+r.s(5))
	}
	l.volTrack, l.brightTr = track(l.volPill), track(l.brightPill)

	// The tiles, across the foot.
	ty0 := y0 + h + r.s(12)
	ty1 := r.h - r.s(12)
	n := len(l.tiles)
	tg := r.s(12)
	tw := (r.w - 2*in - (n-1)*tg) / n
	for i := range l.tiles {
		x := in + i*(tw+tg)
		l.tiles[i] = image.Rect(x, ty0, x+tw, ty1)
	}
	return l
}

// musicPalette is the panel's colors for a song: a ground and an accent taken from its cover, so the
// page takes on the song's look, and the theme's when there is no cover.
type musicPalette struct {
	ground, accent, ink, quiet, glass color.RGBA
}

// musicArt keeps what is made from a cover once per song: the palette, the ground's gradient and the
// cover with its corners rounded.
type musicArt struct {
	key    string
	pal    musicPalette
	ground *image.RGBA
	cover  *image.RGBA

	// The song before, while the new one's look comes in over it (musicSongChange).
	was     *musicArt
	changed time.Time
	blend   *image.RGBA // the ground part way from the song before's to this one's
}

// musicSongChange is how long a new song's cover and colours take to come in over the last one's.
const musicSongChange = 450 * time.Millisecond

// musicChangedAt is when the panel's song last changed, for its pace (musicNext).
var musicChangedAt time.Time

func (r *renderer) musicArtFor(rd home.Radio, now time.Time) *musicArt {
	c := customCache(r, "music-art", func() *musicArt { return &musicArt{} })
	theme := currentLyricsLook()["colours"] == "theme"
	key := fmt.Sprintf("%s\x00%s\x00%p\x00%dx%d\x00%v%v", rd.Title, rd.Artist, rd.Thumb, r.w, r.h, theme, [4]color.RGBA{walnut, amber, cream, dim})
	if c.key == key {
		return c
	}
	if c.key != "" && c.ground != nil {
		// A new song: the last one's look is kept to fade from.
		old := *c
		old.was, old.blend = nil, nil
		c.was, c.changed = &old, now
		musicChangedAt = c.changed
	}
	c.key = key
	c.pal = musicPalette{
		ground: shift(walnut, -4), accent: amber, ink: cream, quiet: lerp(dim, cream, 0.35),
		glass: fadeTo(white255, 0.07),
	}
	c.ground = image.NewRGBA(image.Rect(0, 0, r.w, r.h))
	c.cover = nil
	if rd.Thumb == nil || theme {
		// No cover, or the screen's theme asked for: its colours, the ground a little lighter at the
		// top than the foot.
		g := c.pal.ground
		bilinear(c.ground, [4]color.RGBA{shift(g, 10), shift(g, 10), shift(g, -6), shift(g, -6)})
		if rd.Thumb != nil {
			c.cover = roundedCopy(rd.Thumb, r.s(240), float64(r.s(18)))
		}
		return c
	}
	// Four corners of colour from the cover, darkened to sit behind white words, blended across the
	// screen; the accent is the cover's liveliest colour, lifted to read on that ground.
	grid := coverGrid(rd.Thumb)
	var corners [4]color.RGBA
	for i, g := range grid {
		corners[i] = toneDown(g, 0.30)
	}
	bilinear(c.ground, corners)
	c.pal.ground = toneDown(average(grid[:]), 0.30)
	c.pal.accent = liveliest(rd.Thumb)
	c.pal.ink = color.RGBA{246, 246, 248, 255}
	c.pal.quiet = color.RGBA{200, 204, 212, 255}
	side := r.s(240)
	c.cover = roundedCopy(rd.Thumb, side, float64(r.s(18)))
	return c
}

// changing is how far the new song's look has come in over the last one's, while it is coming in.
func (a *musicArt) changing(now time.Time) (float64, bool) {
	if a.was == nil || a.was.ground == nil || a.changed.IsZero() {
		return 1, false
	}
	t := float64(now.Sub(a.changed)) / float64(musicSongChange)
	if t >= 1 || t < 0 {
		a.was, a.blend = nil, nil
		return 1, false
	}
	return easeOut(t), true
}

// coverAt lays a cover (its corners already rounded) in b at alpha a.
func (r *renderer) coverAt(cover *image.RGBA, b image.Rectangle, a float64) {
	if a >= 1 {
		draw.Draw(r.dst, b, cover, image.Point{}, draw.Over)
		return
	}
	if a <= 0 {
		return
	}
	draw.DrawMask(r.dst, b, cover, image.Point{}, image.NewUniform(color.Alpha{uint8(255 * a)}), image.Point{}, draw.Over)
}

// coverGrid is the average colour of each quarter of a picture: top left, top right, bottom left,
// bottom right.
func coverGrid(img *image.RGBA) [4]color.RGBA {
	b := img.Bounds()
	var out [4]color.RGBA
	for q := range 4 {
		x0, y0 := b.Min.X+(q%2)*b.Dx()/2, b.Min.Y+(q/2)*b.Dy()/2
		var rs, gs, bs, n int
		for y := y0; y < y0+b.Dy()/2; y += 4 {
			for x := x0; x < x0+b.Dx()/2; x += 4 {
				o := img.PixOffset(x, y)
				rs += int(img.Pix[o])
				gs += int(img.Pix[o+1])
				bs += int(img.Pix[o+2])
				n++
			}
		}
		if n > 0 {
			out[q] = color.RGBA{uint8(rs / n), uint8(gs / n), uint8(bs / n), 255}
		}
	}
	return out
}

func average(cs []color.RGBA) color.RGBA {
	var r, g, b int
	for _, c := range cs {
		r, g, b = r+int(c.R), g+int(c.G), b+int(c.B)
	}
	n := max(len(cs), 1)
	return color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 255}
}

// toneDown scales a colour to a ground: dark, keeping its hue, a little more saturated.
func toneDown(c color.RGBA, to float64) color.RGBA {
	h, s, l := rgbToHSL(c)
	return hslToRGB(h, min(s*1.2, 0.85), min(l, 0.5)*to+0.04)
}

// liveliest is the most saturated, reasonably bright colour of a picture, lifted so it reads as an
// accent on a dark ground; a grey cover's is a soft white.
func liveliest(img *image.RGBA) color.RGBA {
	b := img.Bounds()
	best, bestScore := color.RGBA{230, 230, 235, 255}, 0.0
	for y := b.Min.Y; y < b.Max.Y; y += 6 {
		for x := b.Min.X; x < b.Max.X; x += 6 {
			o := img.PixOffset(x, y)
			c := color.RGBA{img.Pix[o], img.Pix[o+1], img.Pix[o+2], 255}
			_, s, l := rgbToHSL(c)
			score := s * (1 - math.Abs(l-0.55)*1.6)
			if score > bestScore {
				best, bestScore = c, score
			}
		}
	}
	if bestScore < 0.18 {
		return color.RGBA{236, 236, 240, 255}
	}
	h, s, _ := rgbToHSL(best)
	return hslToRGB(h, min(max(s, 0.55), 0.9), 0.68)
}

func rgbToHSL(c color.RGBA) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx, mn := max(r, g, b), min(r, g, b)
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, s, l
}

func hslToRGB(h, s, l float64) color.RGBA {
	if s == 0 {
		v := uint8(math.Round(l * 255))
		return color.RGBA{v, v, v, 255}
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	f := func(t float64) uint8 {
		t -= math.Floor(t)
		var v float64
		switch {
		case t < 1.0/6:
			v = p + (q-p)*6*t
		case t < 0.5:
			v = q
		case t < 2.0/3:
			v = p + (q-p)*(2.0/3-t)*6
		default:
			v = p
		}
		return uint8(math.Round(min(max(v, 0), 1) * 255))
	}
	return color.RGBA{f(h + 1.0/3), f(h), f(h - 1.0/3), 255}
}

// bilinear fills dst with a blend of four corner colours, done once per song.
func bilinear(dst *image.RGBA, c [4]color.RGBA) {
	b := dst.Bounds()
	w, h := float64(max(b.Dx()-1, 1)), float64(max(b.Dy()-1, 1))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		fy := float64(y-b.Min.Y) / h
		for x := b.Min.X; x < b.Max.X; x++ {
			fx := float64(x-b.Min.X) / w
			o := dst.PixOffset(x, y)
			for k := range 3 {
				a := [4]float64{float64(chan8(c[0], k)), float64(chan8(c[1], k)), float64(chan8(c[2], k)), float64(chan8(c[3], k))}
				top := a[0] + (a[1]-a[0])*fx
				bot := a[2] + (a[3]-a[2])*fx
				dst.Pix[o+k] = uint8(top + (bot-top)*fy)
			}
			dst.Pix[o+3] = 255
		}
	}
}

func chan8(c color.RGBA, k int) uint8 {
	switch k {
	case 0:
		return c.R
	case 1:
		return c.G
	}
	return c.B
}

// roundedCopy is a picture side pixels square with its corners rounded by rad, transparent outside.
func roundedCopy(src *image.RGBA, side int, rad float64) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, side, side))
	sb := src.Bounds()
	for y := range side {
		for x := range side {
			a := cornerAlpha(float64(x)+0.5, float64(y)+0.5, float64(side), rad)
			if a <= 0 {
				continue
			}
			sx, sy := sb.Min.X+x*sb.Dx()/side, sb.Min.Y+y*sb.Dy()/side
			so, o := src.PixOffset(sx, sy), out.PixOffset(x, y)
			for k := range 3 {
				out.Pix[o+k] = uint8(float64(src.Pix[so+k]) * a)
			}
			out.Pix[o+3] = uint8(255 * a)
		}
	}
	return out
}

// cornerAlpha is how much of the pixel at x, y is inside a square of side with corners rounded by rad.
func cornerAlpha(x, y, side, rad float64) float64 {
	cx, cy := x, y
	switch {
	case x < rad:
		cx = rad
	case x > side-rad:
		cx = side - rad
	}
	switch {
	case y < rad:
		cy = rad
	case y > side-rad:
		cy = side - rad
	}
	if cx == x && cy == y {
		return 1
	}
	d := math.Hypot(x-cx, y-cy)
	return min(max(rad-d+0.5, 0), 1)
}

func musicDraw(r *renderer, s scene) []customZone {
	mv, _ := s.custom.data.(musicView)
	if mv.lyrics != nil {
		return r.lyricsDraw(s, mv)
	}
	art := r.musicArtFor(mv.rd, s.now)
	pal := art.pal
	l := r.musicLayout()

	// The entrance: everything rises a little and the lower rows follow the upper, settling as one.
	t := float64(s.now.Sub(mv.opened)) / float64(musicEnter)
	lift := func(order int) int {
		k := easeOut(t*1.15 - float64(order)*0.12)
		return int(float64(r.s(36)) * (1 - k))
	}

	// The page but for what moves is kept once it has come up, and drawn again only when what it shows
	// changes: the frames a playing song asks for then cost a copy and the bar.
	keep := customCache(r, "music-page", func() *musicKept { return &musicKept{} })
	key := ""
	if _, changing := art.changing(s.now); t >= 1.3 && !r.press.on && !changing {
		key = musicPageKey(s, mv)
	}
	var zones []customZone
	if key != "" && key == keep.key && keep.page != nil && keep.page.Rect == r.dst.Rect {
		draw.Draw(r.dst, r.dst.Rect, keep.page, image.Point{}, draw.Src)
		zones = append(zones, keep.zones...)
	} else {
		zones = r.musicPage(s, mv, art, l, lift)
		keep.key = key
		if key != "" {
			if keep.page == nil || keep.page.Rect != r.dst.Rect {
				keep.page = image.NewRGBA(r.dst.Rect)
			}
			copy(keep.page.Pix, r.dst.Pix)
			keep.zones = append(keep.zones[:0], zones...)
		}
	}
	// What moves, over the kept page: where the song is and the sliders' levels.
	soff := image.Pt(0, lift(3))
	r.musicSliderLevel(l.volPill.Add(soff), l.volTrack.Add(soff), mv.vol.level, mv.drag == "vol", pal)
	r.musicSliderLevel(l.brightPill.Add(soff), l.brightTr.Add(soff), mv.brightShown, mv.drag == "bright", pal)
	// Where the song is.
	bar := l.bar.Add(image.Pt(0, lift(1)))
	if mv.hasPos && mv.pos.Dur > 0 {
		el := mv.pos.Now(s.now)
		f := min(max(float64(el)/float64(mv.pos.Dur), 0), 1)
		r.fillRound(bar, float64(bar.Dy())/2, fadeTo(white255, 0.18))
		on := image.Rect(bar.Min.X, bar.Min.Y, bar.Min.X+int(float64(bar.Dx())*f), bar.Max.Y)
		if on.Dx() > 0 {
			r.fillRound(on, float64(on.Dy())/2, pal.accent)
		}
		r.disc(on.Max.X, (bar.Min.Y+bar.Max.Y)/2, r.s(7), pal.ink)
		ty := bar.Max.Y + r.s(22)
		r.text(r.micro, musicTime(el), bar.Min.X, ty, pal.quiet)
		total := musicTime(mv.pos.Dur)
		r.text(r.micro, total, bar.Max.X-r.width(r.micro, total), ty, pal.quiet)
	}

	musicUI.Lock()
	sheet := musicUI.panelLook
	musicUI.Unlock()
	if sheet {
		// The panel's settings, over its upper half: how its buttons read and whose colours it wears.
		top := r.s(customBarH) + r.s(8)
		area := image.Rect(r.s(12), top, r.w-r.s(12), top+r.s(12)+len(musicSettings)*r.s(86))
		zones = append(zones, r.settingsSheet(area, musicSettings, 1, currentLyricsLook(), "music-look", pal.accent, pal.ink, pal)...)
	}
	return zones
}

// musicKept is the panel's page as last drawn, but for what moves (musicDraw).
type musicKept struct {
	key   string
	page  *image.RGBA
	zones []customZone
}

// musicPageKey is everything the kept page shows: two frames with the same key draw the same page.
func musicPageKey(s scene, mv musicView) string {
	rd := mv.rd
	return fmt.Sprintf("%s|%s|%s|%s|%p|%v%v|%v%s%v|%s|%v%v%v|%s|%s|%s|%v", rd.Title, rd.Artist, rd.Now, rd.Chosen, rd.Thumb,
		mv.playing, mv.paused, mv.shuffle, mv.repeat, mv.modeKnown, musicSleepLeft(mv.sleepLeft), mv.faved, mv.queue, mv.library,
		musicVolIcon(mv), s.now.Format("15:04"), screenFont(), config.Get().Screen.Auto) + musicFavKey(s.now) +
		fmt.Sprintf("|skip:%.3f|%s|%v|pop:%.3f", musicSkip(s.now, rd.Title), currentLyricsLook()["buttons"], musicSheetOpen(), musicTogglePopAt(s.now)) + sheetMoveKey(s.now)
}

// musicFavKey is the heart's part of the kept page's key: its state, and while it pops, shakes or
// pulses, the frame's own time, so each of those frames is drawn.
func musicFavKey(now time.Time) string {
	state, _ := musicFav(now)
	if state == "" {
		return ""
	}
	if musicFavMoving(now) {
		return fmt.Sprintf("|fav:%s:%d", state, now.UnixMilli())
	}
	return "|fav:" + state
}

// musicFavMoving is whether the heart is moving at now: breathing while it saves, popping or shaking
// just after.
func musicFavMoving(now time.Time) bool {
	state, since := musicFav(now)
	return state == "saving" || state != "" && since < musicFavMove
}

// musicPage draws the panel but for what moves, and returns its zones.
func (r *renderer) musicPage(s scene, mv musicView, art *musicArt, l musicLayout, lift func(int) int) []customZone {
	pal := art.pal
	k, changing := art.changing(s.now)
	if changing {
		// The colours blend from the song before's to this one's, the accent with them.
		if art.blend == nil || art.blend.Rect != art.ground.Rect {
			art.blend = image.NewRGBA(art.ground.Rect)
		}
		copy(art.blend.Pix, art.ground.Pix)
		blendShifted(art.blend, art.was.ground, k, 0, 0)
		draw.Draw(r.dst, r.dst.Rect, art.blend, image.Point{}, draw.Src)
		pal.accent = lerp(art.was.pal.accent, pal.accent, k)
		pal.ground = lerp(art.was.pal.ground, pal.ground, k)
	} else {
		draw.Draw(r.dst, r.dst.Rect, art.ground, image.Point{}, draw.Src)
	}
	// The bar names what plays; with nothing, it says nothing, as the page below already does.
	summary := ""
	if mv.rd.Title != "" || mv.rd.Now != "" {
		summary = mv.rd.Now
		if summary == "" {
			summary = mv.rd.Chosen
		}
	}
	zones := r.customBar(s, summary, false, true)

	// The cover, on a soft shadow.
	cov := l.cover.Add(image.Pt(0, lift(0)))
	shadow := cov.Add(image.Pt(0, r.s(8))).Inset(-r.s(4))
	r.fillRound(shadow, float64(r.s(24)), fadeTo(black255, 0.27))
	if changing && art.was.cover != nil {
		// The last cover fades as the new one slides in over it from the right.
		r.coverAt(art.was.cover, cov, 1-k)
	}
	skip := musicSkip(s.now, mv.rd.Title)
	if art.cover != nil {
		in := cov
		if changing {
			in = cov.Add(image.Pt(int(float64(r.s(28))*(1-k)), 0))
		}
		// Skipped: the song steps back to the left and fades, waiting for the next to come in.
		in = in.Add(image.Pt(-int(float64(r.s(16))*skip), 0))
		r.coverAt(art.cover, in, k*(1-0.6*skip))
	} else {
		r.fillRound(cov, float64(r.s(18)), shift(pal.ground, 18))
		r.mdiIconIn("music-note", cov, 96, pal.quiet)
	}

	// The song.
	det := l.details.Add(image.Pt(0, lift(1)))
	x, width := det.Min.X, det.Dx()
	status := tr("now_playing")
	switch {
	case mv.rd.Title == "" && mv.rd.Now == "":
		status = tr("ui_nothing_playing")
	case mv.paused || !mv.playing:
		status = tr("drawer_paused")
	}
	r.text(r.small, r.clipTo(r.small, status, width), x, det.Min.Y+r.s(22), pal.accent)
	title := mv.rd.Title
	if title == "" {
		title = mv.rd.Now
	}
	if title == "" {
		title = tr("music")
	}
	y := det.Min.Y + r.s(66)
	// Two lines for a long title when there is no artist under it; one, cut short, when there is.
	lines := r.wrap(r.title, title, width)
	room := 2
	if mv.rd.Artist != "" {
		room = 1
	}
	if len(lines) > room {
		lines = append(lines[:room-1:room-1], r.clipTo(r.title, strings.Join(lines[room-1:], " "), width))
	}
	for _, line := range lines {
		r.text(r.title, r.clipTo(r.title, line, width), x, y, pal.ink)
		y += r.s(44)
	}
	if mv.rd.Artist != "" {
		r.text(r.body, r.clipTo(r.body, mv.rd.Artist, width), x, y-r.s(6), pal.quiet)
	}
	if skip > 0 {
		// The song's words fade with its cover: a veil of the ground over them.
		veil := image.Rect(det.Min.X-r.s(4), det.Min.Y, det.Max.X, y+r.s(4))
		draw.Draw(r.dst, veil, image.NewUniform(fadeTo(pal.ground, 0.6*skip)), image.Point{}, draw.Over)
	}

	// The buttons.
	off := image.Pt(0, lift(2))
	glass := fadeTo(white255, 0.10)
	button := func(b image.Rectangle, icon string, lit, primary bool) {
		b = b.Add(off)
		fill := glass
		ink := pal.ink
		if primary {
			fill, ink = pal.accent, pal.ground
		} else if lit {
			fill = fadeTo(pal.accent, 0.24)
			ink = pal.accent
		}
		fill = r.pressFill(b, fill, ink)
		r.fillRound(b, float64(b.Dy())/2, fill)
		size := b.Dy() * 52 / 100 * 960 / max(r.s(960), 1)
		r.mdiIconIn(icon, b, max(size, 20), ink)
	}
	shuffleIcon := "shuffle-variant"
	if mv.modeKnown && !mv.shuffle {
		shuffleIcon = "shuffle-disabled"
	}
	button(l.shuffle, shuffleIcon, mv.shuffle, false)
	button(l.back, "skip-previous", false, false)
	toggle := "play"
	if mv.playing && !mv.paused {
		toggle = "pause"
	}
	pop := musicTogglePop(toggle, s.now)
	if pop < 1 {
		// The icon just changed: it grows into place from a little smaller, the button's fill flashing
		// lighter as it does, so the tap reads as taken at once.
		k := easeOut(pop)
		b := l.play.Add(off)
		r.fillRound(b, float64(b.Dy())/2, r.pressFill(b, shift(pal.accent, int(28*(1-k))), pal.ground))
		size := b.Dy() * 52 / 100 * 960 / max(r.s(960), 1)
		r.mdiIconIn(toggle, b, max(int(float64(size)*(0.62+0.38*k)), 14), pal.ground)
	} else {
		button(l.play, toggle, false, true)
	}
	button(l.next, "skip-next", false, false)
	repeatIcon := "repeat-off"
	switch mv.repeat {
	case "all":
		repeatIcon = "repeat"
	case "one":
		repeatIcon = "repeat-once"
	}
	button(l.repeat, repeatIcon, mv.repeat == "all" || mv.repeat == "one", false)
	musicUI.Lock()
	sheetOpen := musicUI.panelLook
	musicUI.Unlock()
	button(l.look, "tune-variant", sheetOpen, false)
	iconsOnly := currentLyricsLook()["buttons"] == "icons"

	// The sliders.
	soff := image.Pt(0, lift(3))
	volIcon := musicVolIcon(mv)
	r.musicSliderPill(l.volPill.Add(soff), volIcon, pal)
	brightIcon := "brightness-6"
	if config.Get().Screen.Auto {
		brightIcon = "brightness-auto"
	}
	r.musicSliderPill(l.brightPill.Add(soff), brightIcon, pal)

	// The tiles.
	toff := image.Pt(0, lift(4))
	for i, id := range musicTiles {
		b := l.tiles[i].Add(toff)
		icon, label, lit, usable := "", "", false, true
		iconSize, warn, shake := 26, false, 0
		switch id {
		case "lyrics":
			icon, label, usable = "microphone-variant", tr("lyrics"), mv.rd.Title != ""
		case "queue":
			icon, label, usable = "playlist-music", tr("music_queue"), mv.queue
		case "library":
			icon, label, usable = "bookshelf", tr("media_library"), mv.library
		case "sleep":
			icon, label = "power-sleep", tr("sleep")
			if mv.sleepLeft > 0 {
				label, lit = musicSleepLeft(mv.sleepLeft), true
			}
		case "star":
			icon, label, lit, usable = "heart-outline", tr("music_favorite"), mv.faved, mv.rd.Title != ""
			if mv.faved {
				icon = "heart"
			}
			state, since := musicFav(s.now)
			move := float64(since) / float64(musicFavMove)
			switch state {
			case "saving":
				// Breathing while Music Assistant is asked.
				iconSize = 26 + int(math.Round(3*math.Sin(float64(since.Milliseconds())/140)))
			case "saved":
				icon, label, lit = "heart", tr("music_saved"), true
				if move < 1 {
					iconSize = 26 + int(math.Round(10*math.Sin(move*math.Pi)*(1-move*0.4))) // a pop
				}
			case "failed":
				icon, label, warn = "heart-broken", tr("music_not_saved"), true
				if move < 1 {
					shake = int(math.Round(math.Sin(move*math.Pi*6) * (1 - move) * float64(r.s(9))))
				}
			}
		}
		fill := glass
		ink := pal.ink
		if lit {
			fill, ink = fadeTo(pal.accent, 0.27), pal.accent
		}
		if warn {
			fill, ink = fadeTo(color.RGBA{230, 80, 80, 255}, 0.3), color.RGBA{255, 150, 150, 255}
		}
		b = b.Add(image.Pt(shake, 0))
		if !usable {
			ink = fadeTo(pal.ink, 0.35)
		}
		fill = r.pressFill(b, fill, ink)
		r.fillRound(b, float64(r.s(16)), fill)
		if iconsOnly {
			// Icons alone, larger; a tile with something to say (the sleep timer's minutes, the heart's
			// Saved) says it small under its icon.
			say := ""
			if (id == "sleep" && mv.sleepLeft > 0) || (id == "star" && label != tr("music_favorite")) {
				say = label
			}
			ib := b
			if say != "" {
				ib = image.Rect(b.Min.X, b.Min.Y, b.Max.X, b.Max.Y-r.s(18))
				face := r.micro
				if r.width(face, say) > b.Dx()-r.s(12) {
					face = r.fitFace(false, 20, say, b.Dx()-r.s(12))
				}
				r.text(face, say, b.Min.X+(b.Dx()-r.width(face, say))/2, b.Max.Y-r.s(9), ink)
			}
			r.mdiIconIn(icon, ib, iconSize+8, ink)
			if usable {
				zones = append(zones, customZone{r: b, kind: "music", id: id})
			}
			continue
		}
		iw := r.s(30)
		// A label too long for its tile ("Not saved", or a longer language's word) is made smaller
		// before it is cut short.
		face, room := r.small, b.Dx()-iw-r.s(24)
		if r.width(face, label) > room {
			face = r.fitFace(false, 34, label, room)
		}
		lw := r.width(face, label)
		gx := b.Min.X + (b.Dx()-iw-r.s(8)-lw)/2
		r.mdiIconIn(icon, image.Rect(gx, b.Min.Y, gx+iw, b.Max.Y), iconSize, ink)
		r.text(face, r.clipTo(face, label, room), gx+iw+r.s(8), b.Min.Y+b.Dy()/2+r.s(8), ink)
		if usable {
			zones = append(zones, customZone{r: b, kind: "music", id: id})
		}
	}
	for _, z := range []struct {
		b  image.Rectangle
		id string
	}{{l.shuffle, "shuffle"}, {l.back, "back"}, {l.play, "play"}, {l.next, "next"}, {l.repeat, "repeat"}, {l.look, "look"}} {
		zones = append(zones, customZone{r: z.b.Inset(-r.s(8)), kind: "music", id: z.id})
	}
	return zones
}

// musicVolIcon is the speaker for the level: off, low, medium or high.
func musicVolIcon(mv musicView) string {
	switch {
	case mv.vol.muted || mv.vol.level == 0:
		return "volume-off"
	case mv.vol.level < 0.34:
		return "volume-low"
	case mv.vol.level < 0.67:
		return "volume-medium"
	}
	return "volume-high"
}

// musicSliderPill is a slider's pill of glass and its icon, the part that stays put.
func (r *renderer) musicSliderPill(pill image.Rectangle, icon string, pal musicPalette) {
	r.fillRound(pill, float64(pill.Dy())/2, fadeTo(white255, 0.10))
	r.mdiIconIn(icon, image.Rect(pill.Min.X+r.s(12), pill.Min.Y, pill.Min.X+r.s(52), pill.Max.Y), 28, pal.ink)
}

// musicSliderLevel is the part of a slider that moves: the track, its knob, which grows while a finger
// is on it, and the level as a percentage.
func (r *renderer) musicSliderLevel(pill, track image.Rectangle, level float64, held bool, pal musicPalette) {
	level = min(max(level, 0), 1)
	r.fillRound(track, float64(track.Dy())/2, fadeTo(white255, 0.20))
	fill := int(float64(track.Dx()) * level)
	if fill > 0 {
		on := image.Rect(track.Min.X, track.Min.Y, track.Min.X+fill, track.Max.Y)
		r.fillRound(on, float64(on.Dy())/2, pal.accent)
	}
	knob := r.s(11)
	if held {
		knob = r.s(15)
	}
	r.disc(track.Min.X+fill, (track.Min.Y+track.Max.Y)/2, knob, pal.ink)
	pct := fmt.Sprintf("%d%%", int(math.Round(level*100)))
	r.text(r.small, pct, pill.Max.X-r.s(18)-r.width(r.small, pct), pill.Min.Y+pill.Dy()/2+r.s(8), pal.ink)
}

// fillRound fills a rounded rectangle in c, which may be see-through (premultiplied, as fadeTo makes
// it): roundFill paints solid, so a see-through fill is laid over what is there a pixel at a time.
func (r *renderer) fillRound(b image.Rectangle, rad float64, c color.RGBA) {
	if c.A == 255 {
		r.roundFill(b, rad, c, c)
		return
	}
	if c.A == 0 {
		return
	}
	a := float64(c.A) / 255
	solid := color.RGBA{uint8(float64(c.R) / a), uint8(float64(c.G) / a), uint8(float64(c.B) / a), 255}
	x0, y0, x1, y1 := rectF(b)
	b = b.Intersect(r.dst.Rect)
	if b.Empty() {
		return
	}
	// Only the rounded ends of a row need the distance worked out and a blend of their own: between
	// them every pixel is wholly covered and takes the same blend, which is a lookup per channel, made
	// once with the very sums blendAt does, so the pixels come out the same to the bit. On the Show 5
	// a caption card or a pill costs a fraction of what a distance and a blend for every pixel did.
	var lut [3][256]uint8
	for v := range 256 {
		lut[0][v] = uint8(float64(v)*(1-a) + float64(solid.R)*a + 0.5)
		lut[1][v] = uint8(float64(v)*(1-a) + float64(solid.G)*a + 0.5)
		lut[2][v] = uint8(float64(v)*(1-a) + float64(solid.B)*a + 0.5)
	}
	edge := func(x, y int) bool { // blends one pixel; reports whether it was wholly covered
		cover := clamp01(0.5 - rrDist(float64(x)+0.5, float64(y)+0.5, x0, y0, x1, y1, rad))
		if cover >= 1 {
			return true
		}
		r.blendAt(x, y, solid, cover*a)
		return false
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		lo := b.Min.X
		for lo < b.Max.X && !edge(lo, y) {
			lo++
		}
		if lo == b.Max.X {
			continue // no pixel of this row wholly covered: each had its own blend
		}
		hi := b.Max.X - 1
		for hi > lo && !edge(hi, y) {
			hi--
		}
		// lo..hi are wholly covered (the shape is convex, so everything between them is too).
		row := r.dst.Pix[r.dst.PixOffset(lo, y) : r.dst.PixOffset(hi, y)+4]
		for i := 0; i < len(row); i += 4 {
			row[i] = lut[0][row[i]]
			row[i+1] = lut[1][row[i+1]]
			row[i+2] = lut[2][row[i+2]]
			row[i+3] = 255
		}
	}
}

// musicSleepLeft is the sleep timer's tile while it runs: what is left, short.
func musicSleepLeft(d time.Duration) string {
	if d >= time.Hour {
		return fmt.Sprintf("%d:%02d", int(d/time.Hour), int(d%time.Hour/time.Minute))
	}
	return fmt.Sprintf("%d min", int(d/time.Minute)+1)
}

// musicSliderAt is the slider whose track p is on, and its level there: the track end to end and a
// knob's width past either end, the pill's height. The icon and the percentage beside it are not the
// slider's, so a tap on them sets nothing.
func (r *renderer) musicSliderAt(p image.Point) (string, float64, bool) {
	l := r.musicLayout()
	knob := r.s(18)
	reach := func(pill, track image.Rectangle) bool {
		return p.Y >= pill.Min.Y && p.Y < pill.Max.Y && p.X >= track.Min.X-knob && p.X < track.Max.X+knob
	}
	level := func(t image.Rectangle) float64 {
		f := float64(p.X-t.Min.X) / float64(max(t.Dx(), 1))
		return min(max(f, 0), 1)
	}
	switch {
	case reach(l.volPill, l.volTrack):
		return "vol", level(l.volTrack), true
	case reach(l.brightPill, l.brightTr):
		return "bright", level(l.brightTr), true
	}
	return "", 0, false
}

// musicSpeakerAt is whether p is on the speaker at the volume slider's left.
func (r *renderer) musicSpeakerAt(p image.Point) bool {
	l := r.musicLayout()
	return p.In(image.Rect(l.volPill.Min.X, l.volPill.Min.Y, l.volTrack.Min.X-r.s(18), l.volPill.Max.Y))
}

// musicSet moves a slider: the volume as the volume slider does, the brightness at most every
// musicBrightEvery while a finger slides, and saved only where it lifts.
func (d *Display) musicSet(which string, level float64, final bool) {
	switch which {
	case "vol":
		d.slideVolume(level, final)
	case "bright":
		pct := max(int(math.Round(level*100)), 5)
		musicUI.Lock()
		due := final || time.Since(musicUI.brightAt) >= musicBrightEvery
		if due {
			musicUI.brightAt = time.Now()
		}
		musicUI.Unlock()
		if due {
			d.apply(true, pct, final)
		}
	}
}

func musicGesture(d *Display, g touch.Gesture, at image.Point) {
	if d.r == nil {
		return
	}
	musicUI.Lock()
	lyricsUp := musicUI.lyricsUp
	musicUI.Unlock()
	if lyricsUp {
		lyricsGesture(d, g, at)
		return
	}
	switch g.Kind {
	case touch.Hold:
		if which, level, ok := d.r.musicSliderAt(at); ok {
			musicUI.Lock()
			musicUI.drag, musicUI.level = which, level
			musicUI.Unlock()
			d.musicSet(which, level, false)
			d.wake()
			return
		}
		// Not a slider: the finger is a swipe after all (down to put the panel away, across the cover
		// to skip), so it goes back to the usual gestures.
		musicUI.Lock()
		musicUI.swipeStart = at
		musicUI.Unlock()
		touch.Get().Unfollow()
	case touch.Drag, touch.Release:
		musicUI.Lock()
		which := musicUI.drag
		musicUI.Unlock()
		if which == "" {
			return
		}
		level := d.r.musicDragLevel(which, at.X)
		final := g.Kind == touch.Release
		musicUI.Lock()
		musicUI.level = level
		if final {
			musicUI.drag = ""
		}
		musicUI.Unlock()
		d.musicSet(which, level, final)
		d.wake()
	case touch.Tap:
		if musicSheetOpen() {
			// The settings sheet takes the tap: a choice is saved, anywhere else puts the sheet away.
			z, ok := customZoneAt(at)
			switch {
			case ok && z.kind == "music-look" && strings.HasPrefix(z.id, "set:"):
				parts := strings.SplitN(z.id, ":", 3)
				setLyricsLook(parts[1], parts[2])
			case ok && z.kind == "music-look":
				// The sheet itself, between its choices.
			default:
				musicUI.Lock()
				musicUI.panelLook = false
				musicUI.Unlock()
			}
			d.wake()
			return
		}
		if which, level, ok := d.r.musicSliderAt(at); ok {
			d.musicSet(which, level, true)
			d.wake()
			return
		}
		if d.r.musicSpeakerAt(at) && !nowPlayingVolume().followed {
			// The speaker beside the volume mutes this device and brings it back, at the level it had.
			media.Get().Mute(!media.Get().Muted())
			d.wake()
			return
		}
		if z, ok := customZoneAt(at); ok && z.kind == "music" {
			d.musicTap(z.id)
		}
	case touch.SwipeDown:
		if musicSheetOpen() {
			musicUI.Lock()
			musicUI.panelLook = false
			musicUI.Unlock()
			d.wake()
			return
		}
		d.closeCustom()
	case touch.SwipeLeft, touch.SwipeRight:
		musicUI.Lock()
		from := musicUI.swipeStart
		musicUI.Unlock()
		l := d.r.musicLayout()
		if from.In(l.cover.Inset(-d.r.s(20))) || at.In(l.cover.Inset(-d.r.s(20))) {
			if g.Kind == touch.SwipeLeft {
				d.musicTap("next")
			} else {
				d.musicTap("back")
			}
		}
	}
}

// musicDragLevel is a held slider's level for a finger at x: wherever the finger has gone, above, below
// or past either end, the slider keeps it, at its nearer end past the track.
func (r *renderer) musicDragLevel(which string, x int) float64 {
	l := r.musicLayout()
	t := l.volTrack
	if which == "bright" {
		t = l.brightTr
	}
	return min(max(float64(x-t.Min.X)/float64(max(t.Dx(), 1)), 0), 1)
}

// musicTap is a button or a tile.
func (d *Display) musicTap(id string) {
	shuffle, repeat, _ := media.QueueMode()
	switch id {
	case "play":
		d.toggleMusic()
	case "look":
		musicUI.Lock()
		musicUI.panelLook = !musicUI.panelLook
		musicUI.Unlock()
	case "back", "next":
		musicUI.Lock()
		musicUI.skipAt, musicUI.skipTitle = time.Now(), home.Get().Radio().Title
		musicUI.Unlock()
		if id == "back" {
			transport(media.TransportPrevious)
		} else {
			transport(media.TransportNext)
		}
	case "shuffle":
		if shuffle {
			transport(media.TransportUnshuffle)
		} else {
			transport(media.TransportShuffle)
		}
	case "repeat":
		switch repeat {
		case "all":
			transport(media.TransportRepeatOne)
		case "one":
			transport(media.TransportRepeatOff)
		default:
			transport(media.TransportRepeatAll)
		}
	case "lyrics":
		musicUI.Lock()
		musicUI.lyricsUp = true
		musicUI.Unlock()
		lyricsOpened()
	case "queue", "library":
		musicUI.Lock()
		musicUI.visiting = time.Now()
		musicUI.Unlock()
		d.reopenLibrary(id == "queue")
	case "sleep":
		chooseSleep((sleepIndex() + 1) % len(sleepChoices))
	case "star":
		d.musicFavorite()
	}
	d.wake()
}

// lyricsTimeLog says in the log what the words' page keeps time with, once each time that changes: the
// song, whether it has a place in it, and whether it plays. A page that stands still while the music
// plays can be told from the log afterwards: no place for the song, or a place that does not move.
func lyricsTimeLog(rd home.Radio, mv musicView) {
	key := fmt.Sprintf("%s|%v|%v|%v|%v", rd.Title, mv.hasPos, mv.playing, mv.paused, mv.pos.Rate)
	if key == lyricsLogged {
		return
	}
	lyricsLogged = key
	held, ok := media.PositionOf()
	slog.Info("lyrics: keeping time", "title", rd.Title, "has_pos", mv.hasPos, "playing", mv.playing,
		"paused", mv.paused, "rate", mv.pos.Rate, "followed", rd.Followed, "position_for", held.Title, "position_set", ok)
}

// lyricsLogged is the last lyricsTimeLog said, kept by the frame's goroutine.
var lyricsLogged string

// musicSheetOpen is whether the panel's settings sheet is open.
func musicSheetOpen() bool {
	musicUI.Lock()
	defer musicUI.Unlock()
	return musicUI.panelLook
}

// musicToggleMove is how long the play button's icon takes to grow into place after it changes.
const musicToggleMove = 180 * time.Millisecond

// musicTogglePop is how far the play button's icon has come since it last changed, 0 to 1, recording
// icon as the one now drawn.
func musicTogglePop(icon string, now time.Time) float64 {
	musicUI.Lock()
	defer musicUI.Unlock()
	if musicUI.toggled != icon {
		first := musicUI.toggled == ""
		musicUI.toggled, musicUI.toggledAt = icon, now
		if first {
			musicUI.toggledAt = time.Time{} // the panel opening is not a change
		}
	}
	return min(float64(now.Sub(musicUI.toggledAt))/float64(musicToggleMove), 1)
}

// musicTogglePopAt is the same without recording: for the kept page's key.
func musicTogglePopAt(now time.Time) float64 {
	musicUI.Lock()
	defer musicUI.Unlock()
	return min(float64(now.Sub(musicUI.toggledAt))/float64(musicToggleMove), 1)
}

func musicToggleMoving(now time.Time) bool { return musicTogglePopAt(now) < 1 }
