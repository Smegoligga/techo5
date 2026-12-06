//go:build !dot && !spot

package display

import (
	"image"
	"os"
	"testing"
	"time"
)

func TestASongsNameIsTheSameSong(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{{"VICODIN", "Vicodin", true}, {"CHROME BERETTA", "Chrome Beretta", true},
		{"GRAILED (armani west Remix)", "GRAILED", true}, {"Vicoden", "VICODIN", false}, {"", "x", false}} {
		if sameSong(c.a, c.b) != c.same {
			t.Errorf("%q / %q: want %v", c.a, c.b, c.same)
		}
	}
	if firstArtist("1nonly/void/Softwilly") != "1nonly" || firstArtist("Softwilly, void") != "Softwilly" {
		t.Error("first artist")
	}
}

// The pill over the music panel: finding, starting, and slow.
func TestTheVoicePlayPillPreviews(t *testing.T) {
	dir := os.Getenv("SHOW_PREVIEW")
	if dir == "" {
		t.Skip("SHOW_PREVIEW is not set")
	}
	now := time.Date(2026, 12, 6, 23, 40, 0, 0, time.Local)
	mv := testMusicView(now)
	for _, c := range []struct {
		name string
		v    voicePlayView
	}{
		{"pill-finding", voicePlayView{line: tr("voice_play_finding") + " " + quoted("vicoden by one and only"), show: 1, since: 300 * time.Millisecond}},
		{"pill-starting", voicePlayView{line: tr("voice_play_starting") + " VICODIN · 1nonly", show: 1, since: 2 * time.Second}},
		{"pill-slow", voicePlayView{line: tr("voice_play_starting") + " VICODIN · 1nonly", sub: tr("voice_play_slow"), show: 1, since: 9 * time.Second}},
		{"pill-resume", voicePlayView{icon: "play-circle-outline", line: tr("resume_offer") + " · SOUL TRAPPED", sub: tr("resume_offer_tap"), show: 1, since: 2 * time.Second}},
		{"pill-rising", voicePlayView{line: tr("voice_play_starting") + " VICODIN · 1nonly", show: 0.5, since: 100 * time.Millisecond}},
	} {
		r := newRenderer(image.NewRGBA(image.Rect(0, 0, showWide, showHigh)))
		s := musicScene(now, mv)
		musicDraw(r, s)
		s.voicePlay = &c.v
		r.voicePlayPill(s)
		savePreview(t, dir, c.name, r.dst)
	}
}
