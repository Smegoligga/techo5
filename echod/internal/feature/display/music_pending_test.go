//go:build !dot && !spot

package display

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
)

// Play on a paused page holds the page up for the stream coming back; pause does not.
func TestResumeHoldsNowPlayingUp(t *testing.T) {
	d := &Display{}
	if playing, paused := media.Get().ScreenState(); playing || paused {
		t.Skip("something is playing in the test process")
	}
	// Nothing playing: the button shows play, and a tap asks for it and holds the page up for it.
	d.toggleMusic()
	if pending, fresh := d.musicPending(); !pending || fresh {
		t.Errorf("a resume: pending %v, fresh %v; want held and not fresh", pending, fresh)
	}
	if playing, paused := intendedMusic(false, false, time.Now()); !playing || paused {
		t.Error("the button does not show the play it was tapped for")
	}
	// Tapped again before the state caught up: it pauses, from what the button shows, not the state.
	d.toggleMusic()
	if pending, _ := d.musicPending(); pending {
		t.Error("a pause holds the page up")
	}
	// The state still says playing: the button shows the pause it was tapped for.
	if _, paused := intendedMusic(true, false, time.Now()); !paused {
		t.Error("the second tap did not show a pause")
	}
	if playing, paused := intendedMusic(true, false, time.Now().Add(musicIntentFor)); !playing || paused {
		t.Error("a tap the state never caught up with is shown for good")
	}
}

// Music asked for here keeps Now Playing up while the stream is on its way, for a while and no longer,
// and ending the music lets go at once.
func TestNowPlayingIsHeldForMusicOnItsWay(t *testing.T) {
	d := &Display{}
	if d.nowPlaying() {
		t.Skip("something is playing in the test process")
	}
	d.musicPendingStart(true)
	if !d.nowPlaying() {
		t.Error("the clock shows while the music the library started is on its way")
	}
	if pending, fresh := d.musicPending(); !pending || !fresh {
		t.Errorf("pending %v, fresh %v", pending, fresh)
	}
	d.musicPendingAt = time.Now().Add(-musicPendingFor - time.Second)
	if d.nowPlaying() {
		t.Error("a start that never came holds the page up for good")
	}
	d.musicPendingStart(false)
	d.musicPendingEnd()
	if d.nowPlaying() {
		t.Error("ending the music leaves the page up")
	}
}

// The hold lets go when the music is stopped, and not for a play or a gap: a library play that
// replaces a song is playing at the tap and through the switch.
func TestMusicHoldEndsOnAStop(t *testing.T) {
	was := media.SetStopSettle(50 * time.Millisecond)
	defer media.SetStopSettle(was)
	d := &Display{}
	d.musicPendingStart(true)
	media.Get().RemoteState("playing")
	media.Get().RemoteState("stopped") // a gap in the switch, not yet a stop
	if pending, _ := d.musicPending(); !pending {
		t.Error("playing at the tap, or a gap in the switch, ended the hold")
	}
	media.Get().Transport(media.TransportStop)
	if pending, _ := d.musicPending(); pending {
		t.Error("a Stop tap left the hold up")
	}
	d.musicPendingStart(false)
	if pending, _ := d.musicPending(); !pending {
		t.Error("a stop before the hold began ended a later hold")
	}
	// The gap's settle timer must not count a stop into other tests later: playing ends it.
	media.Get().RemoteState("playing")
}
