//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
	"github.com/HuskerMinion/techo5/echod/internal/lib/lyrics"
)

// testCover is a made-up cover: a warm sunset over a deep blue.
func testCover() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 240, 240))
	for y := range 240 {
		for x := range 240 {
			t := float64(y) / 240
			c := color.RGBA{uint8(40 + 200*(1-t)), uint8(30 + 90*(1-t)), uint8(90 + 100*t), 255}
			if (x-160)*(x-160)+(y-90)*(y-90) < 40*40 {
				c = color.RGBA{255, 200, 60, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func testSong(now time.Time) (home.Radio, media.Position, []lyrics.Line) {
	rd := home.Radio{Title: "Neon Rivers", Artist: "The Made-Up Band", Album: "Harbour Lights", Thumb: testCover(), Playing: true}
	pos := media.Position{Title: rd.Title, At: now, Pos: 64 * time.Second, Dur: 3*time.Minute + 57*time.Second, Rate: 1}
	lines := []lyrics.Line{
		{At: 50 * time.Second, Text: "Paper lanterns drifting over the harbour wall"},
		{At: 54 * time.Second, Text: "Counting every window till the evening falls"},
		{At: 58 * time.Second, Text: ""},
		{At: 62 * time.Second, Text: "Neon rivers, rivers, neon rivers running all the way back home tonight"},
		{At: 67 * time.Second, Text: "Glowing like a lighthouse"},
		{At: 71 * time.Second, Text: "Every little signal that the city sends"},
		{At: 75 * time.Second, Text: "Brings me to the corner where the music ends"},
	}
	return rd, pos, lines
}

func musicScene(now time.Time, mv musicView) scene {
	return scene{now: now, phase: "idle", custom: customView{name: musicScreenID, data: mv}}
}

func testMusicView(now time.Time) musicView {
	rd, pos, _ := testSong(now)
	return musicView{rd: rd, playing: true, pos: pos, hasPos: true, vol: volumeTarget{level: 0.42}, bright: 70,
		shuffle: true, repeat: "all", modeKnown: true, sleepLeft: 25 * time.Minute, queue: true, library: true,
		opened: now.Add(-time.Second)}
}

func testLyricsView(now time.Time, look lyricsLook) *lyricsView {
	rd, pos, lines := testSong(now)
	full := lyricsLook{}
	for k, v := range lyricsDefaults {
		full[k] = v
	}
	for k, v := range look {
		full[k] = v
	}
	return &lyricsView{on: true, known: true, lines: lines, pos: pos, hasPos: true, look: full,
		key: rd.Title + "\x00" + rd.Artist, title: rd.Title, art: rd.Artist, opened: now.Add(-time.Second), rd: rd}
}

func savePreview(t *testing.T, dir, name string, img image.Image) {
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// With SHOW_PREVIEW set, the music panel, the words' page in a few looks and its settings are
// written there.
func TestTheMusicPanelPreviews(t *testing.T) {
	dir := os.Getenv("SHOW_PREVIEW")
	if dir == "" {
		t.Skip("SHOW_PREVIEW is not set")
	}
	path := filepath.Join(t.TempDir(), "look.json")
	lyricsLookPath = func() string { return path }
	now := time.Date(2026, 12, 6, 23, 40, 0, 0, time.Local)
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	mv := testMusicView(now)
	musicDraw(r, musicScene(now, mv))
	savePreview(t, dir, "music-panel", r.dst)

	idle := mv
	idle.rd, idle.playing, idle.hasPos, idle.shuffle, idle.repeat, idle.sleepLeft = home.Radio{}, false, false, false, "off", 0
	r2 := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	musicDraw(r2, musicScene(now, idle))
	savePreview(t, dir, "music-panel-idle", r2.dst)

	// The heart saying saved, mid-pop, and not saved, mid-shake.
	for _, c := range []struct {
		state string
		after time.Duration
	}{{"saved", musicFavMove / 2}, {"failed", musicFavMove / 4}} {
		musicUI.Lock()
		musicUI.fav, musicUI.favAt = c.state, now.Add(-c.after)
		musicUI.Unlock()
		rf := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
		musicDraw(rf, musicScene(now, mv))
		savePreview(t, dir, "music-heart-"+c.state, rf.dst)
	}
	musicUI.Lock()
	musicUI.fav = ""
	musicUI.Unlock()

	// The panel's settings: its sheet open, then icons only, then in the theme's colours.
	for _, c := range []struct {
		name  string
		sheet bool
		look  map[string]string
	}{{"music-settings", true, nil}, {"music-icons", false, map[string]string{"buttons": "icons"}},
		{"music-theme", false, map[string]string{"colours": "theme"}}} {
		for k, v := range c.look {
			setLyricsLook(k, v)
		}
		musicUI.Lock()
		musicUI.panelLook = c.sheet
		musicUI.Unlock()
		rp := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
		musicDraw(rp, musicScene(now, mv))
		savePreview(t, dir, c.name, rp.dst)
		for k := range c.look {
			setLyricsLook(k, lyricsDefaults[k])
		}
	}
	// The sheet halfway in.
	sheetEnter = 200 * time.Millisecond
	musicUI.Lock()
	musicUI.panelLook = true
	musicUI.Unlock()
	sheetShow("music-look", time.Now().Add(-time.Hour))
	sheetAnim.Lock()
	sheetAnim.opened["music-look"] = time.Now().Add(-70 * time.Millisecond)
	sheetAnim.drawn["music-look"] = time.Now()
	sheetAnim.Unlock()
	rh := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	musicDraw(rh, musicScene(now, mv))
	savePreview(t, dir, "music-settings-coming", rh.dst)
	sheetEnter = 0
	musicUI.Lock()
	musicUI.panelLook = false
	musicUI.Unlock()

	for name, look := range map[string]lyricsLook{
		"lyrics-word":   {},
		"lyrics-glow":   {"style": "glow", "align": "center", "color": "pink", "ground": "dark"},
		"lyrics-line":   {"style": "line", "size": "m", "color": "white", "ground": "black", "others": "faint"},
		"lyrics-gap":    {"offset": "-5000"},
		"lyrics-look":   {},
		"lyrics-xl":     {"size": "xl", "color": "cyan"},
		"lyrics-bounce": {"motion": "bounce", "color": "amber"},
	} {
		rr := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
		lm := mv
		lm.lyrics = testLyricsView(now, look)
		if name == "lyrics-look" {
			lm.lyrics.settings = true
		}
		if name == "lyrics-gap" {
			lm.lyrics.pos.Pos = 59500 * time.Millisecond
		}
		musicDraw(rr, musicScene(now, lm))
		savePreview(t, dir, name, rr.dst)
	}
}

// A line with only its own time is filled word by word over the time it is likely sung for: the words
// in order, none overlapping, none past the next line, longer words longer.
func TestTheWordsAreSpreadOverTheLine(t *testing.T) {
	now := time.Now()
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	v := testLyricsView(now, nil)
	c := r.lyricsLayout(v)
	if len(c.lines) != len(v.lines) {
		t.Fatalf("%d lines laid out, want %d", len(c.lines), len(v.lines))
	}
	for i, l := range c.lines {
		if l.gap != (v.lines[i].Text == "") {
			t.Errorf("line %d: gap %v", i, l.gap)
		}
		prev := l.at
		for _, w := range l.words {
			if w.start < prev || w.end <= w.start || w.end > l.nextAt {
				t.Errorf("line %d word %q: %v to %v (line %v, next %v)", i, w.text, w.start, w.end, l.at, l.nextAt)
			}
			prev = w.end
			if w.x < 0 || w.x+w.w > c.width+1 {
				t.Errorf("line %d word %q is off the page at %d", i, w.text, w.x)
			}
		}
	}
	long := c.lines[3]
	if long.rows < 2 {
		t.Errorf("the long line is in %d row, want it wrapped", long.rows)
	}
}

// Where the song has each word's time, those are the times.
func TestTimedWordsKeepTheirTimes(t *testing.T) {
	now := time.Now()
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	v := testLyricsView(now, nil)
	v.lines = lyrics.Parse("[00:10.00]<00:10.00> one <00:10.50> two <00:12.00> three\n[00:20.00]next")
	c := r.lyricsLayout(v)
	w := c.lines[0].words
	if len(w) != 3 || w[1].start != 10500*time.Millisecond || w[1].end != 12*time.Second {
		t.Fatalf("words = %+v", w)
	}
}

// A finger on a slider sets it from where it is along the track, both ends included.
func TestTheSlidersFollowTheFinger(t *testing.T) {
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	l := r.musicLayout()
	cy := (l.volTrack.Min.Y + l.volTrack.Max.Y) / 2
	for _, c := range []struct {
		x    int
		want float64
	}{{l.volTrack.Min.X, 0}, {l.volTrack.Max.X, 1}, {(l.volTrack.Min.X + l.volTrack.Max.X) / 2, 0.5}, {l.volTrack.Min.X - 10, 0}} {
		which, level, ok := r.musicSliderAt(image.Pt(c.x, cy))
		if !ok || which != "vol" || level < c.want-0.01 || level > c.want+0.01 {
			t.Errorf("at x=%d: %q %.2f %v, want vol %.2f", c.x, which, level, ok, c.want)
		}
	}
	if which, _, ok := r.musicSliderAt(image.Pt((l.brightTr.Min.X+l.brightTr.Max.X)/2, cy)); !ok || which != "bright" {
		t.Errorf("the brightness slider is not under its track: %q", which)
	}
	if !r.musicSpeakerAt(image.Pt(l.volPill.Min.X+30, cy)) || r.musicSpeakerAt(image.Pt(l.volTrack.Min.X+5, cy)) {
		t.Error("the speaker's place is not where it is drawn")
	}
	// The percentage and the icon beside a track are not the slider's: a tap there sets nothing.
	for name, p := range map[string]image.Point{"percent": {l.volPill.Max.X - 30, cy}, "icon": {l.volPill.Min.X + 30, cy},
		"below": {(l.volTrack.Min.X + l.volTrack.Max.X) / 2, l.volPill.Max.Y + 2}} {
		if which, level, ok := r.musicSliderAt(p); ok {
			t.Errorf("a tap on the %s sets %s to %.2f", name, which, level)
		}
	}
	if _, _, ok := r.musicSliderAt(l.play.Min.Add(image.Pt(5, 5))); ok {
		t.Error("the play button is taken for a slider")
	}
	// Everything is on the screen, nothing overlapping the row below it.
	if l.tiles[0].Max.Y > showHigh || l.volPill.Min.Y < l.cover.Max.Y || l.tiles[0].Min.Y < l.volPill.Max.Y {
		t.Errorf("the rows overlap or run off: cover %v sliders %v tiles %v", l.cover, l.volPill, l.tiles[0])
	}
}

// The look is kept and read back, and a setting it does not know is not taken.
func TestTheLyricsLookIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "look.json")
	lyricsLookPath = func() string { return path }
	lyricsStore.Lock()
	lyricsStore.loaded, lyricsStore.look = false, nil
	lyricsStore.Unlock()
	setLyricsLook("style", "glow")
	setLyricsLook("bogus", "x")
	lyricsStore.Lock()
	lyricsStore.loaded = false
	lyricsStore.Unlock()
	l := currentLyricsLook()
	if l["style"] != "glow" || l["size"] != "l" || l["bogus"] != "" {
		t.Errorf("look read back = %v", l)
	}
}

// A swipe that opens or puts away the panel does not go on to change the volume with the rest of its
// travel.
func TestASwipeThatMovesAScreenLeavesTheVolume(t *testing.T) {
	quietSwipes()
	if !swipesQuiet() {
		t.Fatal("the swipe's later notches are not quiet")
	}
	swipeQuiet.Store(time.Now().Add(-time.Millisecond).UnixNano())
	if swipesQuiet() {
		t.Fatal("swipes stay quiet after their time")
	}
}

// How long a frame of the panel and of the words' page takes to draw: the Echo's cores are some
// four to six times slower than a Pi 5's.
func BenchmarkMusicPanel(b *testing.B) {
	now := time.Now()
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	mv := testMusicView(now)
	for i := 0; b.Loop(); i++ {
		musicDraw(r, musicScene(now.Add(time.Duration(i)*50*time.Millisecond), mv))
	}
}

func BenchmarkLyricsPage(b *testing.B) {
	now := time.Now()
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	mv := testMusicView(now)
	mv.lyrics = testLyricsView(now, nil)
	for i := 0; b.Loop(); i++ {
		musicDraw(r, musicScene(now.Add(time.Duration(i)*50*time.Millisecond), mv))
	}
}

func BenchmarkLyricsGlow(b *testing.B) {
	now := time.Now()
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	mv := testMusicView(now)
	mv.lyrics = testLyricsView(now, lyricsLook{"style": "glow", "ground": "black"})
	for i := 0; b.Loop(); i++ {
		musicDraw(r, musicScene(now.Add(time.Duration(i)*50*time.Millisecond), mv))
	}
}

// A frame drawn over the kept page is the frame drawn whole: the panel and the words' page alike, the
// words in every fill.
func TestAKeptPageDrawsTheSameAsAWholeOne(t *testing.T) {
	start := time.Date(2026, 12, 6, 23, 40, 0, 0, time.Local)
	for _, look := range []lyricsLook{nil, {"style": "glow"}, {"style": "line", "motion": "bounce"}, {"others": "off", "ground": "black"}} {
		for _, lyricsUp := range []bool{false, true} {
			kept := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
			mv := testMusicView(start)
			if lyricsUp {
				mv.lyrics = testLyricsView(start, look)
			}
			// Frames until the page has settled and is kept, then one more over it.
			var last scene
			for i := range 30 {
				last = musicScene(start.Add(time.Duration(i)*50*time.Millisecond), mv)
				musicDraw(kept, last)
			}
			id := "music-page"
			if lyricsUp {
				id = "lyrics-page"
			}
			if customCache(kept, id, func() *musicKept { return &musicKept{} }).key == "" {
				t.Fatalf("look %v, words %v: the page was never kept", look, lyricsUp)
			}
			whole := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
			if lyricsUp {
				// The same song and the page already on the line, as the kept renderer's is.
				c := whole.lyricsLayout(mv.lyrics)
				k := kept.lyricsLayout(mv.lyrics)
				c.active, c.activeAt, c.scroll, c.from, c.to, c.moved = k.active, k.activeAt, k.scroll, k.from, k.to, k.moved
			} else {
				mv.opened = start.Add(-time.Hour)
			}
			customCache(whole, "music-page", func() *musicKept { return &musicKept{} }).key = "none"
			customCache(whole, "lyrics-page", func() *musicKept { return &musicKept{} }).key = "none"
			musicDraw(whole, last)
			if diff := countDiff(kept.dst, whole.dst); diff > 0 {
				t.Errorf("look %v, words %v: %d pixels differ from the whole frame", look, lyricsUp, diff)
			}
		}
	}
}

func countDiff(a, b *image.RGBA) int {
	n := 0
	for i := 0; i < len(a.Pix); i += 4 {
		if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] {
			n++
		}
	}
	return n
}

// A new song's look comes in over the last one's: part way through, the screen is neither the old
// song's nor the new one's; once it has come in, it is the new one's alone.
func TestANewSongComesInOverTheLast(t *testing.T) {
	start := time.Date(2026, 12, 6, 23, 40, 0, 0, time.Local)
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	mv := testMusicView(start)
	mv.opened = start.Add(-time.Hour)
	musicDraw(r, musicScene(start, mv))
	before := image.NewRGBA(r.dst.Rect)
	copy(before.Pix, r.dst.Pix)

	next := mv
	next.rd.Title, next.rd.Thumb = "Another Song", solidCanvas(color.RGBA{20, 160, 90, 255}).SubImage(image.Rect(0, 0, 240, 240)).(*image.RGBA)
	at := start.Add(time.Second)
	musicDraw(r, musicScene(at, next))
	if musicNext(musicScene(at, next)) > 40*time.Millisecond {
		t.Error("the change is not drawn smoothly")
	}
	musicDraw(r, musicScene(at.Add(musicSongChange/3), next))
	mid := image.NewRGBA(r.dst.Rect)
	copy(mid.Pix, r.dst.Pix)
	musicDraw(r, musicScene(at.Add(2*musicSongChange), next))
	whole := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	musicDraw(whole, musicScene(at.Add(2*musicSongChange), next))
	if countDiff(mid, before) == 0 || countDiff(mid, r.dst) == 0 {
		t.Error("part way through, the screen is one song's or the other's")
	}
	if d := countDiff(r.dst, whole.dst); d != 0 {
		t.Errorf("after the change %d pixels still differ from the new song's page", d)
	}
}

// The rest of a swipe down that put the music panel away does not go on to open the settings, nor a
// swipe up to open the panel again; a swipe after it does what it always does.
func TestTheRestOfAClosingSwipeIsQuiet(t *testing.T) {
	d := nightTestDisplay(t)
	d.r = testRenderer()
	d.view = voice.State{Phase: "idle"}
	d.on, d.nightGlow = true, false
	quietSwipes()
	d.gesture(touch.Gesture{Kind: touch.SwipeDown, X: 480, Y: 30})
	if d.sheet {
		t.Error("the rest of the closing swipe opened the settings")
	}
	d.gesture(touch.Gesture{Kind: touch.SwipeUp, X: 480, Y: 470})
	if d.customs.up != "" {
		t.Errorf("the rest of the closing swipe opened %q", d.customs.up)
	}
	swipeQuiet.Store(time.Now().Add(-time.Millisecond).UnixNano())
	d.gesture(touch.Gesture{Kind: touch.SwipeUp, X: 480, Y: 470})
	if d.customs.up != musicScreenID {
		t.Errorf("a new swipe up from the bottom opened %q, not the music panel", d.customs.up)
	}
}

// A finger holding a slider keeps it wherever it goes: past the right end is the top, past the left
// the bottom, off the pill up or down where it is across.
func TestAHeldSliderKeepsTheFinger(t *testing.T) {
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	l := r.musicLayout()
	for _, which := range []string{"vol", "bright"} {
		tr := l.volTrack
		if which == "bright" {
			tr = l.brightTr
		}
		if got := r.musicDragLevel(which, tr.Max.X+200); got != 1 {
			t.Errorf("%s: past the right end %.2f, want 1", which, got)
		}
		if got := r.musicDragLevel(which, tr.Min.X-200); got != 0 {
			t.Errorf("%s: past the left end %.2f, want 0", which, got)
		}
		if got := r.musicDragLevel(which, (tr.Min.X+tr.Max.X)/2); got < 0.49 || got > 0.51 {
			t.Errorf("%s: in the middle %.2f, want 0.5", which, got)
		}
	}
}

// A saved look from another version, or a broken one, keeps only what this one can show, and a change
// after it is still saved.
func TestALyricsLookFileIsCheckedAsRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "look.json")
	was := lyricsLookPath
	lyricsLookPath = func() string { return path }
	defer func() {
		lyricsLookPath = was
		lyricsStore.Lock()
		lyricsStore.loaded, lyricsStore.look = false, nil
		lyricsStore.Unlock()
	}()
	for _, file := range []string{"null", `{"size":"xxl","align":"center","offset":"99999","made":"up"}`, "{broken"} {
		os.WriteFile(path, []byte(file), 0o644)
		lyricsStore.Lock()
		lyricsStore.loaded, lyricsStore.look = false, nil
		lyricsStore.Unlock()
		l := currentLyricsLook()
		if l["size"] != lyricsDefaults["size"] || l["offset"] != "0" || l["made"] != "" {
			t.Errorf("%s: read as %v", file, l)
		}
		if file[0] == '{' && file[1] == '"' && l["align"] != "center" {
			t.Errorf("%s: a good setting was lost: %v", file, l)
		}
		setLyricsLook("size", "xl") // must not panic on a nil look
		setLyricsLook("size", "huge")
		if got := currentLyricsLook()["size"]; got != "xl" {
			t.Errorf("%s: size after setting %q, want xl", file, got)
		}
	}
}

// A slider's percentage, at its widest, sits clear of the track and of the knob at the top.
func TestASlidersNumberIsClearOfItsTrack(t *testing.T) {
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
	l := r.musicLayout()
	for _, p := range [][2]image.Rectangle{{l.volPill, l.volTrack}, {l.brightPill, l.brightTr}} {
		labelAt := p[0].Max.X - r.s(18) - r.width(r.small, "100%")
		knob := r.s(15) // the knob held
		if p[1].Max.X+knob >= labelAt {
			t.Errorf("track ends at %d (+%d knob), the number starts at %d", p[1].Max.X, knob, labelAt)
		}
		if p[1].Dx() < r.s(120) {
			t.Errorf("track only %dpx long", p[1].Dx())
		}
	}
}

// A word is lit as it is begun, stays lit while sung, lets go just after, and is dark either side.
func TestASungWordLightsAndLetsGo(t *testing.T) {
	start, end := 10*time.Second, 11*time.Second
	for _, c := range []struct {
		at   time.Duration
		want func(float64) bool
	}{
		{start - time.Millisecond, func(v float64) bool { return v == 0 }},
		{start + 500*time.Millisecond, func(v float64) bool { return v == 1 }},
		{end + lyricsAfter/2, func(v float64) bool { return v > 0 && v < 1 }},
		{end + lyricsAfter, func(v float64) bool { return v == 0 }},
	} {
		if got := lyricsLive(c.at, start, end); !c.want(got) {
			t.Errorf("lit at %v: %.2f", c.at, got)
		}
	}
	if got := lyricsLift(start+500*time.Millisecond, start, end, "bounce"); got < 0.99 {
		t.Errorf("bounce halfway through the word: %.2f, want the top", got)
	}
	if got := lyricsLift(end+time.Millisecond, start, end, "bounce"); got != 0 {
		t.Errorf("bounce once the word is over: %.2f, want 0", got)
	}
}

// The fill's soft edge is whole before it, nothing past it and falling in between.
func TestTheFillsEdgeIsSoft(t *testing.T) {
	r := newRenderer(image.NewRGBA(image.Rect(0, 0, 200, 10)))
	m := image.NewAlpha(image.Rect(0, 0, 200, 10))
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	r.paintMaskSoft(m, 0, 0, color.RGBA{255, 255, 255, 255}, 100, 40)
	px := func(x int) uint8 { return r.dst.RGBAAt(x, 5).R }
	if px(70) != 255 || px(130) != 0 {
		t.Errorf("before the edge %d, past it %d; want 255 and 0", px(70), px(130))
	}
	if !(px(85) > px(100) && px(100) > px(115) && px(100) > 0 && px(100) < 255) {
		t.Errorf("across the edge: %d %d %d, want falling", px(85), px(100), px(115))
	}
}

// The heart says what happened: it breathes while saving, then says saved or not, moving for a moment
// and then still, and is itself again after a while.
func TestTheHeartSaysWhatHappened(t *testing.T) {
	defer func() {
		musicUI.Lock()
		musicUI.fav = ""
		musicUI.Unlock()
	}()
	t0 := time.Now()
	set := func(state string) {
		musicUI.Lock()
		musicUI.fav, musicUI.favAt = state, t0
		musicUI.Unlock()
	}
	set("saving")
	if st, _ := musicFav(t0.Add(time.Second)); st != "saving" || !musicFavMoving(t0.Add(time.Second)) {
		t.Errorf("a second into saving: %q", st)
	}
	if st, _ := musicFav(t0.Add(musicFavSaving + time.Second)); st != "" {
		t.Errorf("saving long after: %q, want it to give up", st)
	}
	for _, state := range []string{"saved", "failed"} {
		set(state)
		if !musicFavMoving(t0.Add(musicFavMove/2)) || musicFavMoving(t0.Add(musicFavMove+time.Millisecond)) {
			t.Errorf("%s: should move for %v only", state, musicFavMove)
		}
		if st, _ := musicFav(t0.Add(musicFavSaid - time.Millisecond)); st != state {
			t.Errorf("%s: said %q before %v", state, st, musicFavSaid)
		}
		if st, _ := musicFav(t0.Add(musicFavSaid + time.Millisecond)); st != "" {
			t.Errorf("%s: still said after %v", state, musicFavSaid)
		}
	}
}
