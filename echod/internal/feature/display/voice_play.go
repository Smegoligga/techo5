//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"math"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/HuskerMinion/techo5/echod/internal/feature/hastate"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
)

// A voice "play ..." can take a while: the song is looked up, then Music Assistant asks Spotify for it,
// and Spotify sometimes takes many seconds to send the first audio. With the turn's words gone and the
// music not there yet, the device looked as if it had not heard. A pill at the foot of whatever is on the
// screen says what is happening until the song plays: finding it, starting it, Spotify being slow.
//
// It follows the voice stack's sensor in Home Assistant: "pending" while the words are looked up, the
// song's address once found, "none" when nothing was.

const voicePlaySensor = "sensor.echo_music_resolved"

const (
	voicePlayEnter = 220 * time.Millisecond // the pill rising into place
	voicePlayLeave = 260 * time.Millisecond // and going
	voicePlaySlow  = 6 * time.Second        // from here a start says Spotify is slow
	voicePlayStuck = 30 * time.Second       // from here it says it has given up
	voicePlayMost  = 38 * time.Second       // and from here it is gone
	voicePlayNone  = 4 * time.Second        // how long "couldn't find" stays
	voicePlayDone  = 900 * time.Millisecond // the song's name, once it plays, before the pill goes
)

func init() {
	hastate.Get().Follow("voice-play",
		hastate.Key{Entity: voicePlaySensor},
		hastate.Key{Entity: voicePlaySensor, Attribute: "query"},
		hastate.Key{Entity: voicePlaySensor, Attribute: "name"},
		hastate.Key{Entity: voicePlaySensor, Attribute: "artist"})
	hastate.Get().Changed.Listen(func(u hastate.Update) {
		if u.Entity != voicePlaySensor || u.Attribute != "" || u.First {
			return
		}
		voicePlay.Lock()
		voicePlay.state, voicePlay.at, voicePlay.doneAt = u.Value, time.Now(), time.Time{}
		voicePlay.Unlock()
		Get().wake()
	})
}

var voicePlay struct {
	sync.Mutex
	state  string
	at     time.Time // when state arrived
	doneAt time.Time // when the song was first seen playing
}

// voicePlayView is the pill as one frame shows it.
type voicePlayView struct {
	icon  string  // "" for the spinner
	line  string  // what is happening
	sub   string  // and more, smaller, when it is slow
	show  float64 // 0 to 1: rising in, then going
	warn  bool
	since time.Duration
}

// voicePlayNow is the pill at now, and whether there is one.
func voicePlayNow(now time.Time) (voicePlayView, bool) {
	if v, ok := resumeOfferNow(now); ok {
		return v, true
	}
	voicePlay.Lock()
	defer voicePlay.Unlock()
	st, at := voicePlay.state, voicePlay.at
	if st == "" || at.IsZero() {
		return voicePlayView{}, false
	}
	since := now.Sub(at)
	attr := func(a string) string { v, _ := hastate.Get().Value(voicePlaySensor, a); return v }
	v := voicePlayView{since: since, show: easeOut(min(float64(since)/float64(voicePlayEnter), 1))}
	leaving := func(from time.Duration) bool {
		if since < from {
			return false
		}
		k := float64(since-from) / float64(voicePlayLeave)
		v.show = min(v.show, 1-k)
		return k >= 1
	}
	switch st {
	case "pending":
		v.line = tr("voice_play_finding") + " " + quoted(attr("query"))
		if leaving(12 * time.Second) {
			return v, false
		}
	case "none", "unknown", "unavailable":
		v.icon, v.warn = "magnify-close", true
		v.line = tr("voice_play_not_found") + " " + quoted(attr("query"))
		if leaving(voicePlayNone) {
			return v, false
		}
	default:
		name, artist := attr("name"), attr("artist")
		if voicePlay.doneAt.IsZero() && sameSong(home.Get().Radio().Title, name) {
			voicePlay.doneAt = now
		}
		if !voicePlay.doneAt.IsZero() {
			v.icon, v.line = "play", name
			done := voicePlay.doneAt.Sub(at) + voicePlayDone
			if leaving(done) {
				voicePlay.state = ""
				return v, false
			}
			return v, true
		}
		v.line = tr("voice_play_starting") + " " + name
		if artist != "" {
			v.line += " · " + firstArtist(artist)
		}
		switch {
		case since >= voicePlayStuck:
			v.icon, v.warn, v.sub = "alert-circle-outline", true, tr("voice_play_gave_up")
		case since >= voicePlaySlow:
			v.sub = tr("voice_play_slow")
		}
		if leaving(voicePlayMost) {
			return v, false
		}
	}
	return v, true
}

func quoted(s string) string {
	if s == "" {
		return ""
	}
	return "“" + s + "”"
}

// firstArtist is the first of a list of artists ("a, b" or "a / b").
func firstArtist(s string) string {
	for _, sep := range []string{", ", " / ", "/", " & "} {
		if i := strings.Index(s, sep); i > 0 {
			return s[:i]
		}
	}
	return s
}

// sameSong compares two titles by their letters and digits, case aside: "VICODIN" is "Vicodin".
func sameSong(a, b string) bool {
	fold := func(s string) string {
		var out []rune
		for _, r := range strings.ToLower(s) {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				out = append(out, r)
			}
		}
		return string(out)
	}
	fa, fb := fold(a), fold(b)
	return fa != "" && fb != "" && (fa == fb || strings.HasPrefix(fa, fb) || strings.HasPrefix(fb, fa))
}

// voicePlayPill draws the pill at the foot of the screen, over the page.
func (r *renderer) voicePlayPill(s scene) {
	v := s.voicePlay
	if v == nil || v.show <= 0 || r.small == nil {
		return
	}
	k := v.show
	padX, h := r.s(22), r.s(58)
	if v.sub != "" {
		h = r.s(78)
	}
	icon := r.s(30)
	maxW := r.w - r.s(60)
	line := r.clipTo(r.small, v.line, maxW-padX*2-icon-r.s(14))
	sub := ""
	if v.sub != "" {
		sub = r.clipTo(r.micro, v.sub, maxW-padX*2-icon-r.s(14))
	}
	w := padX*2 + icon + r.s(14) + max(r.width(r.small, line), r.width(r.micro, sub))
	x := (r.w - w) / 2
	// It rises from under the edge into place: above a cue's captions when they are up too, or over
	// the controls at the foot of a page that has them.
	foot := r.h - r.s(20)
	r.zmu.Lock()
	capt := r.captionsAt
	r.zmu.Unlock()
	if !capt.Empty() {
		foot = capt.Min.Y - r.s(14)
	}
	y := foot - h + int(float64(r.s(26))*(1-k))
	b := image.Rect(x, y, x+w, y+h)
	r.fillRound(b.Inset(-r.s(2)), float64(h)/2+float64(r.s(2)), fadeTo(white255, 0.10*k))
	r.fillRound(b, float64(h)/2, fadeTo(black255, 0.86*k))
	ink := fadeTo(white255, k)
	accent := fadeTo(amber, k)
	if v.warn {
		accent = fadeTo(color.RGBA{0xF2, 0x8B, 0x82, 0xff}, k)
	}
	cx, cy := x+padX+icon/2, y+h/2
	if v.icon == "" {
		// A spinner: eight dots round a circle, the lit one going round once a second.
		turn := math.Mod(v.since.Seconds(), 1)
		for i := range 8 {
			a := 2 * math.Pi * float64(i) / 8
			lit := math.Mod(turn*8-float64(i)+8, 8) / 8 // 0 for the lit dot, rising behind it
			px := cx + int(float64(icon/2-r.s(4))*math.Sin(a))
			py := cy - int(float64(icon/2-r.s(4))*math.Cos(a))
			r.disc(px, py, r.s(3), fadeTo(accent, k*(1-0.8*lit)))
		}
	} else {
		r.mdiIconIn(v.icon, image.Rect(cx-icon/2, cy-icon/2, cx+icon/2, cy+icon/2), 26, accent)
	}
	tx := x + padX + icon + r.s(14)
	if sub == "" {
		r.text(r.small, line, tx, cy+r.s(9), ink)
		return
	}
	r.text(r.small, line, tx, cy-r.s(4), ink)
	r.text(r.micro, sub, tx, cy+r.s(22), fadeTo(white255, 0.7*k))
}

// resumeOfferNow is the pill after a restart whose music was paused to ask first (media.OfferResume):
// the track's name and that play carries on, until it plays or the offer runs out.
func resumeOfferNow(now time.Time) (voicePlayView, bool) {
	since, ok := media.ResumeOffered(now)
	if !ok {
		return voicePlayView{}, false
	}
	if playing, paused := media.Get().RemotePlaying(); playing && !paused {
		return voicePlayView{}, false
	}
	v := voicePlayView{icon: "play-circle-outline", since: since, sub: tr("resume_offer_tap"),
		show: easeOut(min(float64(since)/float64(voicePlayEnter), 1))}
	v.line = tr("resume_offer")
	if t := home.Get().Radio().Title; t != "" {
		v.line += " · " + t
	}
	if left := 20*time.Second - since; left < voicePlayLeave {
		v.show = min(v.show, float64(left)/float64(voicePlayLeave))
	}
	return v, true
}
