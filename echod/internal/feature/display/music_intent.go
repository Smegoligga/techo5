//go:build !dot

package display

import (
	"sync"
	"time"
)

// The play and pause button shows what was asked for the moment it is tapped. What the server says
// comes back a second or more later, through Home Assistant or the stream: shown as it came, the button
// kept the old icon, and a second tap read that old state and sent the same pause again, so the music
// seemed not to answer. Now a tap decides from what the button shows, asks for that by name (play or
// pause, never a toggle someone else resolves), and the button holds it until the state agrees or
// musicIntentFor passes.

// musicIntentFor is how long a tap's play or pause is shown over a state that has not caught up.
const musicIntentFor = 4 * time.Second

var musicIntent struct {
	sync.Mutex
	set     bool
	playing bool
	at      time.Time
}

// intendMusic records a tap asking for playing (or pausing) at now.
func intendMusic(playing bool, now time.Time) {
	musicIntent.Lock()
	musicIntent.set, musicIntent.playing, musicIntent.at = true, playing, now
	musicIntent.Unlock()
}

// intendedMusic is the state the screen shows: what was tapped for, while it is fresh and the state has
// not caught up, else the state itself. Once they agree, the tap is done with.
func intendedMusic(playing, paused bool, now time.Time) (bool, bool) {
	musicIntent.Lock()
	defer musicIntent.Unlock()
	if !musicIntent.set {
		return playing, paused
	}
	actual := playing && !paused
	if actual == musicIntent.playing || now.Sub(musicIntent.at) >= musicIntentFor {
		musicIntent.set = false
		return playing, paused
	}
	if musicIntent.playing {
		return true, false
	}
	return playing || paused, true
}

// musicIntentFresh is whether a tap is still being shown, so the screen keeps drawing until it is not.
func musicIntentFresh(now time.Time) bool {
	musicIntent.Lock()
	defer musicIntent.Unlock()
	return musicIntent.set && now.Sub(musicIntent.at) < musicIntentFor
}
