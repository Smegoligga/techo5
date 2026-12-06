//go:build !dot && !spot

package display

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/fonts"
	"github.com/HuskerMinion/techo5/echod/internal/lib/lyrics"
)

// The words' own page, karaoke style: the music panel's Lyrics tile (music_screen.go). The whole song's
// timed words scroll by, the line being sung held a little above the middle and filled word by word as
// it is sung: from the words' own times where the song has them (enhanced LRC), and spread over the
// line by the words' lengths where it has only the line's. Between lines a long gap shows three dots
// that fill as it passes.
//
// How it looks is the owner's: the fill (word by word, the whole line, or a glow), the size, left or
// centered, the motion, the colour, the ground, how much the other lines show, the timing nudged
// earlier or later, how smooth it moves, and whether the panel opens on the words. Chosen on the page
// itself (the tune button) and kept in lyrics-look.json in the state directory.
//
// Drawing stays light on a two-core Show: each word is drawn once into a mask, and a frame only lays
// those masks down in their colours (lyricsLayout), so scrolling and filling cost a copy, not a font.

// lyricsView is a frame of the words' page.
type lyricsView struct {
	on, known  bool
	lines      []lyrics.Line
	pos        media.Position
	hasPos     bool
	look       lyricsLook
	settings   bool
	key        string // the song: title and artist
	title, art string
	opened     time.Time
	rd         home.Radio
}

// lyricsLook is how the words look, by setting id; lyricsDefaults fills in what is not set.
type lyricsLook map[string]string

var lyricsDefaults = lyricsLook{
	"style": "word", "size": "l", "align": "left", "motion": "smooth", "color": "cover",
	"ground": "cover", "others": "dim", "offset": "0", "pace": "balanced", "auto": "off",
	// The music panel's own (musicSettings), kept with the words' look.
	"buttons": "text", "colours": "cover",
}

// musicSettings are the music panel's settings rows, on its own sheet (the tune button by repeat).
var musicSettings = []lyricsSetting{
	{"buttons", "music_buttons", [][2]string{{"text", "music_icons_text"}, {"icons", "music_icons_only"}}},
	{"colours", "music_colours", [][2]string{{"cover", "lyrics_cover"}, {"theme", "music_theme"}}},
}

// lyricsSetting is one row of the page's settings: its choices, value and word.
type lyricsSetting struct {
	id, label string
	opts      [][2]string
}

// lyricsSettings are the settings' rows: their words are translation keys, read as the page is drawn
// (lyricsWord); a size's letters are themselves.
var lyricsSettings = []lyricsSetting{
	{"style", "lyrics_fill", [][2]string{{"word", "lyrics_word"}, {"line", "lyrics_line"}, {"glow", "lyrics_glow"}}},
	{"size", "lyrics_size", [][2]string{{"s", "S"}, {"m", "M"}, {"l", "L"}, {"xl", "XL"}}},
	{"align", "lyrics_align", [][2]string{{"left", "lyrics_left"}, {"center", "lyrics_center"}}},
	{"motion", "lyrics_motion", [][2]string{{"smooth", "lyrics_smooth"}, {"bounce", "lyrics_bounce"}, {"off", "ui_off"}}},
	{"offset", "lyrics_timing", nil},
	{"color", "lyrics_colour", [][2]string{{"cover", "lyrics_cover"}, {"amber", ""}, {"white", ""}, {"pink", ""}, {"cyan", ""}}},
	{"ground", "lyrics_background", [][2]string{{"cover", "lyrics_cover"}, {"dark", "lyrics_dark"}, {"black", "lyrics_black"}}},
	{"others", "lyrics_other_lines", [][2]string{{"dim", "lyrics_dim"}, {"faint", "lyrics_faint"}, {"off", "lyrics_hidden"}}},
	{"pace", "lyrics_frame_rate", [][2]string{{"smooth", "lyrics_smooth"}, {"balanced", "lyrics_normal"}, {"saver", "lyrics_saver"}}},
	{"auto", "lyrics_with_panel", [][2]string{{"on", "ui_on"}, {"off", "ui_off"}}},
}

// lyricsWord is a setting's word in the screen's language: a key translated, a size's letters as
// they are.
func lyricsWord(k string) string {
	switch k {
	case "lyrics_align":
		return tr("lyrics_align")
	case "lyrics_background":
		return tr("lyrics_background")
	case "lyrics_black":
		return tr("lyrics_black")
	case "lyrics_bounce":
		return tr("lyrics_bounce")
	case "lyrics_center":
		return tr("lyrics_center")
	case "lyrics_colour":
		return tr("lyrics_colour")
	case "lyrics_cover":
		return tr("lyrics_cover")
	case "lyrics_dark":
		return tr("lyrics_dark")
	case "lyrics_dim":
		return tr("lyrics_dim")
	case "lyrics_faint":
		return tr("lyrics_faint")
	case "lyrics_fill":
		return tr("lyrics_fill")
	case "lyrics_frame_rate":
		return tr("lyrics_frame_rate")
	case "lyrics_glow":
		return tr("lyrics_glow")
	case "lyrics_hidden":
		return tr("lyrics_hidden")
	case "lyrics_left":
		return tr("lyrics_left")
	case "lyrics_line":
		return tr("lyrics_line")
	case "lyrics_motion":
		return tr("lyrics_motion")
	case "lyrics_normal":
		return tr("lyrics_normal")
	case "lyrics_other_lines":
		return tr("lyrics_other_lines")
	case "lyrics_saver":
		return tr("lyrics_saver")
	case "lyrics_size":
		return tr("lyrics_size")
	case "lyrics_smooth":
		return tr("lyrics_smooth")
	case "lyrics_timing":
		return tr("lyrics_timing")
	case "lyrics_with_panel":
		return tr("lyrics_with_panel")
	case "lyrics_word":
		return tr("lyrics_word")
	case "music_buttons":
		return tr("music_buttons")
	case "music_icons_text":
		return tr("music_icons_text")
	case "music_icons_only":
		return tr("music_icons_only")
	case "music_colours":
		return tr("music_colours")
	case "music_theme":
		return tr("music_theme")
	case "ui_off":
		return tr("ui_off")
	case "ui_on":
		return tr("ui_on")
	}
	return k
}

// lyricsOffsetStep is what a tap on the timing's minus or plus moves the words by; lyricsOffsetMax
// is as far as they go either way.
const (
	lyricsOffsetStep = 100
	lyricsOffsetMax  = 3000
)

var lyricsStore struct {
	sync.Mutex
	look   lyricsLook
	loaded bool
}

// lyricsLookPath is where the look is kept; a test keeps it elsewhere.
var lyricsLookPath = func() string { return layout.StateDir + "/lyrics-look.json" }

// currentLyricsLook is the look as saved, the defaults under it.
func currentLyricsLook() lyricsLook {
	lyricsStore.Lock()
	defer lyricsStore.Unlock()
	if !lyricsStore.loaded {
		lyricsStore.loaded = true
		lyricsStore.look = lyricsLook{}
		if b, err := os.ReadFile(lyricsLookPath()); err == nil {
			if err := json.Unmarshal(b, &lyricsStore.look); err != nil {
				slog.Warn("lyrics look: unreadable, the defaults are used", "err", err)
				lyricsStore.look = lyricsLook{}
			}
		}
		if lyricsStore.look == nil { // a file holding null
			lyricsStore.look = lyricsLook{}
		}
	}
	out := lyricsLook{}
	for k, v := range lyricsDefaults {
		out[k] = v
	}
	for k, v := range lyricsStore.look {
		if lyricsValid(k, v) {
			out[k] = v
		}
	}
	return out
}

// lyricsValid is whether v is one of setting id's own choices: a file from another version, or edited
// by hand, keeps only what this one can show.
func lyricsValid(id, v string) bool {
	if id == "offset" {
		ms, err := strconv.Atoi(v)
		return err == nil && ms >= -3000 && ms <= 3000
	}
	for _, st := range append(lyricsSettings[:len(lyricsSettings):len(lyricsSettings)], musicSettings...) {
		if st.id == id {
			for _, o := range st.opts {
				if o[0] == v {
					return true
				}
			}
		}
	}
	return false
}

// setLyricsLook saves one setting.
func setLyricsLook(id, v string) {
	if !lyricsValid(id, v) {
		return
	}
	currentLyricsLook()
	lyricsStore.Lock()
	lyricsStore.look[id] = v
	b, _ := json.Marshal(lyricsStore.look)
	lyricsStore.Unlock()
	if err := os.WriteFile(lyricsLookPath(), b, 0o644); err != nil {
		slog.Warn("lyrics look: saving failed", "err", err)
	}
}

func (l lyricsLook) offset() time.Duration {
	ms, _ := strconv.Atoi(l["offset"])
	return time.Duration(min(max(ms, -lyricsOffsetMax), lyricsOffsetMax)) * time.Millisecond
}

func lyricsFill(rd home.Radio, pos media.Position, hasPos bool, now time.Time) *lyricsView {
	v := &lyricsView{rd: rd, pos: pos, hasPos: hasPos, look: currentLyricsLook()}
	v.on = home.LyricsOn()
	v.lines, v.known = home.Get().LyricLines(rd)
	v.key = rd.Title + "\x00" + rd.Artist
	v.title, v.art = rd.Title, rd.Artist
	musicUI.Lock()
	v.settings, v.opened = musicUI.lyricsLook, musicUI.lyricsAt
	musicUI.Unlock()
	return v
}

// lyricsOpened is the words' page coming up: its entrance starts now.
func lyricsOpened() {
	musicUI.Lock()
	musicUI.lyricsAt = time.Now()
	musicUI.lyricsLook = false
	musicUI.Unlock()
}

// lyricsNext is the words' pace: the owner's frame rate while they move, slow when they cannot.
func lyricsNext(mv musicView, now time.Time) time.Duration {
	v := mv.lyrics
	if now.Sub(v.opened) < musicEnter {
		return 33 * time.Millisecond
	}
	if sheetsMoving(now) {
		return 33 * time.Millisecond
	}
	if v.settings || !v.hasPos || len(v.lines) == 0 || mv.paused || !mv.playing {
		return time.Second
	}
	switch v.look["pace"] {
	case "smooth":
		return 33 * time.Millisecond
	case "saver":
		return 100 * time.Millisecond
	}
	return 50 * time.Millisecond
}

// lyWord is one word laid out: where it sits in its line, when it is sung, and its mask.
type lyWord struct {
	text       string
	x, w, row  int
	start, end time.Duration
	mask, glow *image.Alpha
}

// lyLine is one line of the words laid out, in as many rows as it wraps to.
type lyLine struct {
	words    []lyWord
	rows     int
	top, h   int // from the top of the song, in pixels
	at, end  time.Duration
	gap      bool // a line with no words: a pause in the singing
	nextAt   time.Duration
	rowWidth []int
}

type lyLayout struct {
	key        string
	face       font.Face
	rowH, asc  int
	pad        int
	lines      []lyLine
	width      int
	scroll     float64 // where the page is scrolled to now
	from, to   float64 // the scroll moving from and to, since moved
	moved      time.Time
	active     int
	activeAt   time.Time
	at         time.Duration // where the song is, the timing's nudge in
	base       int           // the top of the song on the screen now
	maskBudget int
}

var lyricsSizes = map[string]float64{"s": 30, "m": 38, "l": 48, "xl": 60}

// lyricsLayout lays the song's words out for the look, once per song and look.
func (r *renderer) lyricsLayout(v *lyricsView) *lyLayout {
	c := customCache(r, "lyrics-layout", func() *lyLayout { return &lyLayout{} })
	in := r.s(40)
	width := r.w - 2*in
	key := fmt.Sprintf("%s|%s|%s|%d|%d|%s", v.key, v.look["size"], v.look["align"], width, len(v.lines), screenFont())
	if c.key == key {
		return c
	}
	*c = lyLayout{key: key, width: width, active: -1}
	px := lyricsSizes[v.look["size"]]
	if px == 0 {
		px = 48
	}
	c.face = fontFace(screenFont(), true, float64(r.s(int(px))))
	if c.face == nil {
		return c
	}
	m := c.face.Metrics()
	c.asc = m.Ascent.Ceil()
	c.rowH = int(float64(m.Height.Ceil()) * 1.12)
	c.pad = r.s(10)
	space := r.width(c.face, " ")
	y := 0
	for i, l := range v.lines {
		ll := lyLine{at: l.At, nextAt: l.At + 6*time.Second}
		if i+1 < len(v.lines) {
			ll.nextAt = v.lines[i+1].At
		}
		texts := strings.Fields(l.Text)
		if len(l.Words) > 0 {
			texts = texts[:0]
			for _, w := range l.Words {
				texts = append(texts, w.Text)
			}
		}
		if len(texts) == 0 {
			ll.gap = true
			ll.end = ll.nextAt
			ll.rows = 1
			ll.top, ll.h = y, c.rowH*2/3
			y += ll.h + c.rowH/3
			c.lines = append(c.lines, ll)
			continue
		}
		// When each word is sung: its own time where the song has them, spread by length otherwise over
		// the time the line is likely sung for (not the whole gap to the next line, which may hold a
		// pause): about 85ms a letter and a little more, never past the next line.
		chars := 0
		for _, t := range texts {
			chars += utf8.RuneCountInString(t) + 1
		}
		gap := ll.nextAt - l.At
		sung := min(time.Duration(float64(gap)*0.92), time.Duration(chars)*85*time.Millisecond+400*time.Millisecond)
		sung = max(sung, min(gap, 600*time.Millisecond))
		ll.end = l.At + sung
		at := l.At
		row, x := 0, 0
		for wi, t := range texts {
			w := r.width(c.face, t)
			if x > 0 && x+w > width {
				ll.rowWidth = append(ll.rowWidth, x-space)
				row, x = row+1, 0
			}
			word := lyWord{text: t, x: x, w: w, row: row}
			if len(l.Words) > 0 {
				word.start = l.Words[wi].At
				if wi+1 < len(l.Words) {
					word.end = l.Words[wi+1].At
				} else {
					word.end = min(word.start+time.Duration(utf8.RuneCountInString(t)+2)*90*time.Millisecond, ll.nextAt)
					ll.end = word.end
				}
			} else {
				share := time.Duration(float64(sung) * float64(utf8.RuneCountInString(t)+1) / float64(chars))
				word.start, word.end = at, at+share
				at += share
			}
			ll.words = append(ll.words, word)
			x += w + space
		}
		ll.rowWidth = append(ll.rowWidth, x-space)
		ll.rows = row + 1
		if v.look["align"] == "center" {
			for wi := range ll.words {
				ll.words[wi].x += (width - ll.rowWidth[ll.words[wi].row]) / 2
			}
		}
		ll.top, ll.h = y, ll.rows*c.rowH
		y += ll.h + c.rowH/3
		c.lines = append(c.lines, ll)
	}
	return c
}

// wordMask is the word drawn once, white on nothing, with room round it for the glow.
func (c *lyLayout) wordMask(w *lyWord) *image.Alpha {
	if w.mask == nil {
		m := image.NewAlpha(image.Rect(0, 0, w.w+2*c.pad, c.rowH+2*c.pad))
		fonts.DrawString(m, image.Opaque, c.face, fixed.P(c.pad, c.pad+c.asc), w.text)
		w.mask = m
	}
	return w.mask
}

// glowMask is the word's mask blurred, drawn under the word being sung in the glow style.
func (c *lyLayout) glowMask(w *lyWord) *image.Alpha {
	if w.glow == nil {
		w.glow = lyBlur(lyBlur(c.wordMask(w), c.pad/2), c.pad/2)
	}
	return w.glow
}

// lyBlur is a mask blurred by a box rad pixels each way, across and then down.
func lyBlur(src *image.Alpha, rad int) *image.Alpha {
	if rad < 1 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	tmp := make([]int, w*h)
	n := 2*rad + 1
	for y := range h {
		sum := 0
		for x := -rad; x <= rad; x++ {
			if x >= 0 && x < w {
				sum += int(src.Pix[y*src.Stride+x])
			}
		}
		for x := range w {
			tmp[y*w+x] = sum / n
			if o := x - rad; o >= 0 {
				sum -= int(src.Pix[y*src.Stride+o])
			}
			if o := x + rad + 1; o < w {
				sum += int(src.Pix[y*src.Stride+o])
			}
		}
	}
	out := image.NewAlpha(b)
	for x := range w {
		sum := 0
		for y := -rad; y <= rad; y++ {
			if y >= 0 && y < h {
				sum += tmp[y*w+x]
			}
		}
		for y := range h {
			out.Pix[y*out.Stride+x] = uint8(min(sum/n*2, 255))
			if o := y - rad; o >= 0 {
				sum -= tmp[o*w+x]
			}
			if o := y + rad + 1; o < h {
				sum += tmp[o*w+x]
			}
		}
	}
	return out
}

// lyricsAccent is the fill's colour for the look.
func lyricsAccent(look lyricsLook, pal musicPalette) color.RGBA {
	switch look["color"] {
	case "amber":
		return shift(amber, 20)
	case "white":
		return fadeTo(white255, 1.00)
	case "pink":
		return color.RGBA{255, 128, 200, 255}
	case "cyan":
		return color.RGBA{112, 222, 255, 255}
	}
	return pal.accent
}

// fadeTo is c at a, premultiplied as image/draw wants.
func fadeTo(c color.RGBA, a float64) color.RGBA {
	a = min(max(a, 0), 1)
	return color.RGBA{uint8(float64(c.R) * a), uint8(float64(c.G) * a), uint8(float64(c.B) * a), uint8(255 * a)}
}

// paintMask lays a mask down at x, y in c; only its part from x to clipX when clipX is above zero.
func (r *renderer) paintMask(m *image.Alpha, x, y int, c color.RGBA, clipX int) {
	if c.A == 0 {
		return
	}
	b := m.Bounds().Add(image.Pt(x, y))
	if clipX > 0 {
		b.Max.X = min(b.Max.X, clipX)
	}
	b = b.Intersect(r.dst.Rect)
	if b.Empty() {
		return
	}
	draw.DrawMask(r.dst, b, image.NewUniform(c), image.Point{}, m, image.Pt(b.Min.X-x, b.Min.Y-y), draw.Over)
}

// paintMaskSoft is paintMask with its right edge a ramp: whole up to edge-feather/2, nothing past
// edge+feather/2, fading between, a column at a time.
func (r *renderer) paintMaskSoft(m *image.Alpha, x, y int, c color.RGBA, edge, feather int) {
	if feather < 2 {
		r.paintMask(m, x, y, c, max(edge, 1))
		return
	}
	from := edge - feather/2
	if from > x {
		r.paintMask(m, x, y, c, from)
	}
	b := m.Bounds().Add(image.Pt(x, y))
	for col := max(from, b.Min.X); col < min(from+feather, b.Max.X); col++ {
		k := 1 - (float64(col-from)+0.5)/float64(feather)
		cc := fadeTo(c, k)
		if cc.A == 0 {
			continue
		}
		strip := image.Rect(col, b.Min.Y, col+1, b.Max.Y).Intersect(r.dst.Rect)
		if strip.Empty() {
			continue
		}
		draw.DrawMask(r.dst, strip, image.NewUniform(cc), image.Point{}, m, image.Pt(strip.Min.X-x, strip.Min.Y-y), draw.Over)
	}
}

// lyricsAfter is how long a word stays lit once it has been sung, letting go.
const lyricsAfter = 320 * time.Millisecond

// lyricsLive is how lit a word is at: rising quickly as it is begun, whole while it is sung, letting go
// over lyricsAfter once it is over; 0 before and after.
func lyricsLive(at, start, end time.Duration) float64 {
	switch {
	case at < start:
		return 0
	case at < end:
		return easeOut(float64(at-start) / float64(90*time.Millisecond))
	case at < end+lyricsAfter:
		return 1 - easeOut(float64(at-end)/float64(lyricsAfter))
	}
	return 0
}

// lyricsLift is how far up the word being sung has moved, 0 to 1: smooth rises as it is begun and
// settles once it is over; bounce rises and falls with the word itself.
func lyricsLift(at, start, end time.Duration, motion string) float64 {
	if motion == "bounce" {
		if at <= start || at >= end {
			return 0
		}
		return math.Sin(float64(at-start) / float64(end-start) * math.Pi)
	}
	return lyricsLive(at, start, end)
}

// lyricsHeader is the words' page's own top bar: back to the panel, the song, the look's button.
const lyricsHeader = 64

func (r *renderer) lyricsDraw(s scene, mv musicView) []customZone {
	v := mv.lyrics
	art := r.musicArtFor(mv.rd, s.now)
	pal := art.pal
	switch v.look["ground"] {
	case "dark":
		draw.Draw(r.dst, r.dst.Rect, image.NewUniform(color.RGBA{16, 16, 20, 255}), image.Point{}, draw.Src)
	case "black":
		draw.Draw(r.dst, r.dst.Rect, image.NewUniform(fadeTo(black255, 1.00)), image.Point{}, draw.Src)
	default:
		draw.Draw(r.dst, r.dst.Rect, art.ground, image.Point{}, draw.Src)
	}
	accent := lyricsAccent(v.look, pal)
	ink := pal.ink
	var zones []customZone

	enter := easeOut(float64(s.now.Sub(v.opened)) / float64(musicEnter))
	top := r.s(lyricsHeader)
	note := ""
	switch {
	case !v.on:
		note = tr("lyrics_are_off")
		zones = append(zones, customZone{r: image.Rect(0, top, r.w, r.h), kind: "lyrics", id: "enable"})
	case mv.rd.Title == "":
		note = tr("ui_nothing_playing")
	case !v.known:
		note = tr("lyrics_finding")
	case len(v.lines) == 0:
		note = tr("lyrics_none")
	}
	// Once the page has settled on a line, all of it but that line is kept, and until the next line a
	// frame is a copy and the one line: the words fill several times a second on a busy two-core Show.
	var c *lyLayout
	settled := false
	if note == "" {
		c, settled = r.lyricsAdvance(s, v, enter)
	}
	keep := customCache(r, "lyrics-page", func() *musicKept { return &musicKept{} })
	key := ""
	if settled && !v.settings && !r.press.on {
		key = fmt.Sprintf("%s|%d|%v|%s|%p|%dx%d", c.key, c.active, v.look, art.key, art.ground, r.w, r.h)
	}
	if key != "" && key == keep.key && keep.page != nil && keep.page.Rect == r.dst.Rect {
		draw.Draw(r.dst, r.dst.Rect, keep.page, image.Point{}, draw.Src)
		r.lyricsWords(s, v, c, accent, ink, enter, lyActive)
		return append(zones, keep.zones...)
	}
	part := lyAll
	if key != "" {
		part = lyRest
	}
	if note != "" {
		y := r.h/2 - r.s(20)
		for _, line := range r.wrap(r.title, note, r.w-r.s(120)) {
			r.text(r.title, line, (r.w-r.width(r.title, line))/2, y, fadeTo(ink, 0.8*enter))
			y += r.s(46)
		}
	} else {
		r.lyricsWords(s, v, c, accent, ink, enter, part)
	}

	// The header over the words, the ground under it again, with a soft edge below it and at the foot.
	edges := r.lyricsEdges(v, art)
	head := r.s(lyricsHeader)
	solid := image.Rect(0, 0, r.w, head)
	draw.Draw(r.dst, solid, edges.top, solid.Min, draw.Src) // solid under the header: a copy, not a blend
	fading := image.Rect(0, head, r.w, edges.top.Rect.Max.Y)
	draw.Draw(r.dst, fading, edges.top, fading.Min, draw.Over)
	draw.Draw(r.dst, edges.foot.Rect, edges.foot, edges.foot.Rect.Min, draw.Over)

	side := r.s(48)
	back := image.Rect(r.s(14), r.s(8), r.s(14)+side, r.s(8)+side)
	glass := fadeTo(white255, 0.12)
	r.fillRound(back, float64(side)/2, r.pressFill(back, glass, ink))
	r.mdiIconIn("arrow-left", back, 28, ink)
	zones = append(zones, customZone{r: back.Inset(-r.s(8)), kind: "lyrics", id: "back"})
	look := image.Rect(r.w-r.s(14)-side, r.s(8), r.w-r.s(14), r.s(8)+side)
	lf := glass
	if v.settings {
		lf = fadeTo(accent, 0.5)
	}
	r.fillRound(look, float64(side)/2, r.pressFill(look, lf, ink))
	r.mdiIconIn("tune-variant", look, 28, ink)
	zones = append(zones, customZone{r: look.Inset(-r.s(8)), kind: "lyrics", id: "look"})
	words := v.title
	if v.art != "" {
		words += "  ·  " + v.art
	}
	x0 := back.Max.X + r.s(16)
	r.text(r.small, r.clipTo(r.small, words, look.Min.X-x0-r.s(16)), x0, r.s(40), pal.quiet)

	if v.settings {
		zones = append(zones, r.lyricsSettingsDraw(v, accent, ink, pal)...)
	}
	keep.key = key
	if key != "" {
		if keep.page == nil || keep.page.Rect != r.dst.Rect {
			keep.page = image.NewRGBA(r.dst.Rect)
		}
		copy(keep.page.Pix, r.dst.Pix)
		keep.zones = append(keep.zones[:0], zones...)
		r.lyricsWords(s, v, c, accent, ink, enter, lyActive)
	}
	return zones
}

// lyricsEdge is the ground over the top and the foot of the words' page, solid under the header and
// fading out below it and above the foot, made once per song and ground: laid over the words as a
// picture, which costs a copy, where a mask over the ground each frame cost several milliseconds.
type lyricsEdge struct {
	key       string
	top, foot *image.RGBA
}

func (r *renderer) lyricsEdges(v *lyricsView, art *musicArt) *lyricsEdge {
	e := customCache(r, "lyrics-edges", func() *lyricsEdge { return &lyricsEdge{} })
	key := fmt.Sprintf("%s|%s|%p|%dx%d", v.look["ground"], art.key, art.ground, r.w, r.h)
	if e.key == key {
		return e
	}
	e.key = key
	head, fade := r.s(lyricsHeader), r.s(36)
	ground := func(x, y int) color.RGBA {
		switch v.look["ground"] {
		case "dark":
			return color.RGBA{16, 16, 20, 255}
		case "black":
			return color.RGBA{0, 0, 0, 255}
		}
		return art.ground.RGBAAt(x, y)
	}
	band := func(y0, y1 int, alpha func(y int) float64) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, y0, r.w, y1))
		for y := y0; y < y1; y++ {
			a := alpha(y)
			for x := 0; x < r.w; x++ {
				img.SetRGBA(x, y, fadeTo(ground(x, y), a))
			}
		}
		return img
	}
	e.top = band(0, head+fade, func(y int) float64 {
		if y < head {
			return 1
		}
		f := 1 - float64(y-head)/float64(fade)
		return f * f
	})
	e.foot = band(r.h-fade, r.h, func(y int) float64 {
		f := float64(y-(r.h-fade)) / float64(fade)
		return f * f
	})
	return e
}

// lyricsWords draws the song's words, scrolled to the line being sung.
// lyricsAdvance moves the words' page on to s.now: the line being sung, and the page's scroll towards
// it. It reports whether the page has settled: scrolled to the line, the line lit and the page up, so
// that until the next line only the line being sung changes.
func (r *renderer) lyricsAdvance(s scene, v *lyricsView, enter float64) (*lyLayout, bool) {
	c := r.lyricsLayout(v)
	if c.face == nil || len(c.lines) == 0 {
		return c, false
	}
	at := time.Duration(-1)
	if v.hasPos {
		at = v.pos.Now(s.now) + v.look.offset()
	}
	// The line being sung: the last to have started.
	active := -1
	for i, l := range c.lines {
		if at >= l.at {
			active = i
		}
	}
	top := r.s(lyricsHeader)
	anchor := top + (r.h-top)*36/100

	// Where the page is scrolled to: the line being sung on the anchor, moving there smoothly.
	target := 0.0
	if active >= 0 {
		l := c.lines[active]
		target = float64(l.top + l.h/2 - anchor + top)
	}
	smooth := v.look["motion"] != "off"
	if active != c.active {
		lit := s.now
		if c.active < 0 || !smooth {
			// The page coming up on a line already being sung shows it lit, not lighting.
			c.scroll, c.from, c.to = target, target, target
			if c.active < 0 {
				lit = s.now.Add(-time.Second)
			}
		} else {
			c.from, c.to = c.scroll, target
		}
		c.active, c.activeAt, c.moved = active, lit, s.now
	}
	if c.to != target { // the look or the song moved under it
		c.from, c.to, c.moved = c.scroll, target, s.now
	}
	k := easeOut(float64(s.now.Sub(c.moved)) / float64(lyricsScroll))
	c.scroll = c.from + (c.to-c.from)*k
	c.at, c.base = at, top-int(math.Round(c.scroll))+int(float64(r.s(30))*(1-enter))
	settled := k >= 1 && s.now.Sub(c.activeAt) >= lyricsLight && enter >= 1
	return c, settled
}

// lyricsScroll is how long the page takes to scroll to the next line; lyricsLight how long a line
// takes to light as it comes up.
const (
	lyricsScroll = 420 * time.Millisecond
	lyricsLight  = 260 * time.Millisecond
)

// Which of the words lyricsWords draws.
const (
	lyAll    = iota
	lyRest   // all but the line being sung: the page kept while it is sung
	lyActive // only the line being sung
)

// lyricsWords draws the song's words, scrolled to the line being sung (lyricsAdvance).
func (r *renderer) lyricsWords(s scene, v *lyricsView, c *lyLayout, accent, ink color.RGBA, enter float64, part int) {
	if c.face == nil || len(c.lines) == 0 {
		return
	}
	at, active, base := c.at, c.active, c.base
	in := r.s(40)
	top := r.s(lyricsHeader)

	others := 0.42
	switch v.look["others"] {
	case "faint":
		others = 0.2
	case "off":
		others = 0
	}
	style := v.look["style"]
	motion := v.look["motion"]
	lit := easeOut(float64(s.now.Sub(c.activeAt)) / float64(lyricsLight))

	for i := range c.lines {
		if (part == lyRest && i == active) || (part == lyActive && i != active) {
			continue
		}
		l := &c.lines[i]
		y0 := base + l.top
		if y0+l.h <= top || y0 >= r.h { // under the header or below the screen
			continue
		}
		dist := math.Abs(float64(i - active))
		if active < 0 {
			dist = float64(i + 1)
		}
		alpha := others * max(1-0.14*(dist-1), 0.35) * enter
		if l.gap {
			if i == active && at < l.nextAt {
				r.lyricsDots(l, in, y0, at, accent, ink, s.now, enter)
			}
			continue
		}
		sung := i == active && at < l.end+400*time.Millisecond
		past := i < active
		for wi := range l.words {
			w := &l.words[wi]
			m := c.wordMask(w)
			x, y := in+w.x-c.pad, y0+w.row*c.rowH-c.pad
			if i != active {
				a := alpha
				if past && dist <= 1 {
					a = max(a, others*0.9) * (1 - 0.4*lit) // the line just sung lets go as the next lights
				}
				r.paintMask(m, x, y, fadeTo(ink, a), 0)
				continue
			}
			// The line being sung: unsung words softly, sung ones in the fill, the word being sung
			// filled as far as it has got, its edge a soft gradient moving through it.
			f := 0.0
			switch {
			case at >= w.end:
				f = 1
			case at > w.start:
				f = float64(at-w.start) / float64(max(w.end-w.start, time.Millisecond))
			}
			if style == "line" {
				f = lit
			}
			if !sung && style != "line" {
				f = 1
			}
			// The word being sung, and for a moment after it, is lit: it glows and moves.
			live := 0.0
			if sung && style != "line" {
				live = lyricsLive(at, w.start, w.end)
			}
			if live > 0 && motion != "off" {
				lift := lyricsLift(at, w.start, w.end, motion)
				y -= int(math.Round(lift * float64(r.s(6))))
			}
			r.paintMask(m, x, y, fadeTo(ink, 0.55*enter), 0)
			if f <= 0 {
				continue
			}
			if style == "glow" || live > 0 {
				g := c.glowMask(w)
				a := 0.55 * min(f*3, 1)
				if live > 0 {
					// Brighter while it is sung, breathing a little, and letting go after.
					breathe := 1.0
					if motion != "off" {
						breathe = 0.85 + 0.15*math.Sin(float64(s.now.UnixMilli())/110)
					}
					a = max(a, 0.5*live*breathe)
				}
				r.paintMask(g, x, y, fadeTo(accent, min(a, 1)*enter), 0)
			}
			if f >= 1 || style == "line" {
				r.paintMask(m, x, y, fadeTo(accent, f*enter), 0)
				continue
			}
			// The fill's edge: a ramp feather wide, swept from before the word's start to past its end,
			// so the first and last letters fill as softly as the middle ones.
			feather := max(r.s(16), w.w/3)
			edge := x + c.pad - feather/2 + int(math.Round(float64(w.w+feather)*f))
			r.paintMaskSoft(m, x, y, fadeTo(accent, enter), edge, feather)
		}
	}
}

// lyricsDots is a pause in the singing: three dots that light one by one as it passes, breathing.
func (r *renderer) lyricsDots(l *lyLine, in, y0 int, at time.Duration, accent, ink color.RGBA, now time.Time, enter float64) {
	f := min(max(float64(at-l.at)/float64(max(l.nextAt-l.at, time.Second)), 0), 1)
	breathe := 1 + 0.12*math.Sin(float64(now.UnixMilli())/260)
	rad := int(float64(r.s(9)) * breathe)
	gap := r.s(34)
	x := in + r.s(10)
	cy := y0 + l.h/2
	for d := range 3 {
		part := min(max(f*3-float64(d), 0), 1)
		r.disc(x+d*gap, cy, rad, fadeTo(ink, 0.3*enter))
		if part > 0 {
			r.disc(x+d*gap, cy, rad, fadeTo(accent, part*enter))
		}
	}
}

// lyricsSettingsDraw is the look's settings over the words: two columns of rows, each a word over its
// choices, all on one screen.
func (r *renderer) lyricsSettingsDraw(v *lyricsView, accent, ink color.RGBA, pal musicPalette) []customZone {
	top := r.s(lyricsHeader) + r.s(4)
	area := image.Rect(r.s(12), top, r.w-r.s(12), r.h-r.s(10))
	return r.settingsSheet(area, lyricsSettings, 2, v.look, "lyrics", accent, ink, pal)
}

// settingsSheet draws rows of settings on a dark sheet over area, in cols columns, each a word over its
// choices: the words' look and the music panel's alike. Its zones are kind's: "panel" for the sheet,
// "set:<id>:<choice>" for a choice.
func (r *renderer) settingsSheet(area image.Rectangle, rows []lyricsSetting, cols int, look lyricsLook, kind string, accent, ink color.RGBA, pal musicPalette) []customZone {
	var zones []customZone
	r.appearIn(area, sheetShow(kind, time.Now()), r.s(sheetDrop), func() {
		zones = r.settingsSheetBody(area, rows, cols, look, kind, accent, ink, pal)
	})
	return zones
}

// settingsSheetBody draws the sheet whole, in place.
func (r *renderer) settingsSheetBody(area image.Rectangle, rows []lyricsSetting, cols int, look lyricsLook, kind string, accent, ink color.RGBA, pal musicPalette) []customZone {
	var zones []customZone
	r.fillRound(area, float64(r.s(22)), fadeTo(black255, 0.9))
	// Taps on the sheet that miss a choice are the sheet's, not the page's under it.
	zones = append(zones, customZone{r: area, kind: kind, id: "panel"})
	per := (len(rows) + cols - 1) / cols
	colW := (area.Dx() - r.s(20)*(cols+1)) / cols
	rowH := (area.Dy() - r.s(12)) / per
	chipH := r.s(42)
	v := struct{ look lyricsLook }{look}
	for i, st := range rows {
		col, row := i/per, i%per
		x := area.Min.X + r.s(20) + col*(colW+r.s(20))
		y := area.Min.Y + r.s(8) + row*rowH
		r.text(r.micro, lyricsWord(st.label), x+r.s(4), y+r.s(20), pal.quiet)
		cy := y + r.s(28)
		if st.id == "offset" {
			ms, _ := strconv.Atoi(v.look["offset"])
			label := fmt.Sprintf("%+.1f s", float64(ms)/1000)
			if ms == 0 {
				label = tr("lyrics_in_time")
			}
			bw := r.s(64)
			minus := image.Rect(x, cy, x+bw, cy+chipH)
			plus := image.Rect(x+colW-bw, cy, x+colW, cy+chipH)
			mid := image.Rect(minus.Max.X+r.s(8), cy, plus.Min.X-r.s(8), cy+chipH)
			for _, b := range []image.Rectangle{minus, plus} {
				f := r.pressFill(b, fadeTo(white255, 0.13), ink)
				r.fillRound(b, float64(chipH)/2, f)
			}
			r.mdiIconIn("minus", minus, 24, ink)
			r.mdiIconIn("plus", plus, 24, ink)
			mf := r.pressFill(mid, fadeTo(white255, 0.05), ink)
			r.fillRound(mid, float64(chipH)/2, mf)
			r.text(r.small, label, mid.Min.X+(mid.Dx()-r.width(r.small, label))/2, cy+chipH/2+r.s(8), ink)
			zones = append(zones,
				customZone{r: minus, kind: kind, id: "set:offset:-"},
				customZone{r: plus, kind: kind, id: "set:offset:+"},
				customZone{r: mid, kind: kind, id: "set:offset:0"})
			continue
		}
		n := len(st.opts)
		gap := r.s(8)
		cw := (colW - gap*(n-1)) / n
		for j, o := range st.opts {
			b := image.Rect(x+j*(cw+gap), cy, x+j*(cw+gap)+cw, cy+chipH)
			on := v.look[st.id] == o[0]
			fill, fg := fadeTo(white255, 0.10), ink
			if on {
				fill, fg = accent, color.RGBA{18, 18, 22, 255}
			}
			fill = r.pressFill(b, fill, fg)
			r.fillRound(b, float64(chipH)/2, fill)
			if st.id == "color" {
				// A swatch is the choice: the cover's own colour for Cover.
				sw := lyricsAccent(lyricsLook{"color": o[0]}, pal)
				cx, cy := b.Min.X+cw/2, b.Min.Y+chipH/2
				if on {
					r.disc(cx, cy, r.s(13), fg)
				}
				r.disc(cx, cy, r.s(10), sw)
				if o[0] == "cover" {
					r.mdiIconIn("image", image.Rect(cx-r.s(9), cy-r.s(9), cx+r.s(9), cy+r.s(9)), 14, color.RGBA{18, 18, 22, 255})
				}
			} else {
				word := lyricsWord(o[1])
				face := r.small
				if r.width(face, word) > cw-r.s(12) {
					face = r.micro
				}
				word = r.clipTo(face, word, cw-r.s(10))
				r.text(face, word, b.Min.X+(cw-r.width(face, word))/2, b.Min.Y+chipH/2+r.s(8), fg)
			}
			zones = append(zones, customZone{r: b, kind: kind, id: "set:" + st.id + ":" + o[0]})
		}
	}
	return zones
}

func lyricsGesture(d *Display, g touch.Gesture, at image.Point) {
	musicUI.Lock()
	settings := musicUI.lyricsLook
	musicUI.Unlock()
	back := func() {
		musicUI.Lock()
		if musicUI.lyricsLook {
			musicUI.lyricsLook = false
		} else {
			musicUI.lyricsUp = false
			musicUI.opened = time.Now() // the panel comes back with its entrance
		}
		musicUI.Unlock()
		d.wake()
	}
	switch g.Kind {
	case touch.Hold:
		touch.Get().Unfollow() // nothing here is dragged: the finger is a swipe
	case touch.SwipeDown, touch.SwipeRight:
		back()
	case touch.Tap:
		// The zones are tried from the last drawn, so a choice wins over the panel under it.
		z, ok := customZoneAt(at)
		if !ok || z.kind != "lyrics" {
			if settings {
				back()
			}
			return
		}
		switch {
		case z.id == "back":
			back()
		case z.id == "look":
			musicUI.Lock()
			musicUI.lyricsLook = !musicUI.lyricsLook
			musicUI.Unlock()
		case z.id == "enable":
			home.Get().SetLyricsOn(true)
		case strings.HasPrefix(z.id, "set:"):
			parts := strings.SplitN(z.id, ":", 3)
			id, val := parts[1], parts[2]
			if id == "offset" {
				ms, _ := strconv.Atoi(currentLyricsLook()["offset"])
				switch val {
				case "-":
					ms -= lyricsOffsetStep
				case "+":
					ms += lyricsOffsetStep
				default:
					ms = 0
				}
				val = strconv.Itoa(min(max(ms, -lyricsOffsetMax), lyricsOffsetMax))
			}
			setLyricsLook(id, val)
		}
		d.wake()
	}
}
