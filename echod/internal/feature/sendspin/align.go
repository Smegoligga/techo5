package sendspin

import (
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
)

// aligner keeps the server's song clock to the audio the room hears. Music Assistant starts a track's
// clock when it asks for the track, not when the audio reaches the speaker: the seconds Spotify takes to
// answer are counted as played, so the words ran up to a few seconds early. That lead stays the same for
// every track the stream carries on to, so it is measured once a stream's first audio plays and taken
// off every place the server reports until the next stream.
type aligner struct {
	mu        sync.Mutex
	streamAt  time.Time     // when the current stream's first audio plays, here
	bias      time.Duration // how far the server's clock runs ahead of the audio
	calTitle  string        // the track the bias was measured on
	measured  bool
	raw       media.Position // the last place as the server gave it
	rawSeen   time.Time
	rawBefore string // the track the server reported before raw's
	paused    string // a track the server last reported at a standstill
}

const (
	// alignWindow is how close together a stream's first audio and the report that describes it come.
	alignWindow = 5 * time.Second
	// alignMost bounds a measured lead: more is a report about some other start, not this one.
	alignMost  = 8 * time.Second
	alignLeast = -1500 * time.Millisecond
	// alignResume is from where a report of the track already playing is a resume or a seek, not its
	// start again.
	alignResume = 5 * time.Second
)

// started is a new stream whose first audio plays at at. A report that came just before it describes
// it, so the lead is measured from that one at once.
func (a *aligner) started(at, now time.Time) (media.Position, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.streamAt, a.bias, a.measured, a.calTitle = at, 0, false, ""
	if a.rawSeen.IsZero() || now.Sub(a.rawSeen) > alignWindow || a.raw.Rate <= 0 {
		return media.Position{}, false
	}
	a.measure(a.raw, a.rawBefore)
	return a.apply(a.raw), true
}

// heard is a report from the server; it returns the place the room is at.
func (a *aligner) heard(p media.Position, now time.Time) media.Position {
	a.mu.Lock()
	defer a.mu.Unlock()
	before := a.raw.Title
	if a.rawSeen.IsZero() {
		before = ""
	}
	if before != p.Title {
		a.rawBefore = before
	}
	a.raw, a.rawSeen = p, now
	if p.Rate <= 0 {
		// A standstill at the very start is a skip on its way, not a pause to resume from.
		a.paused = ""
		if p.Pos-a.bias >= time.Second {
			a.paused = p.Title
		}
		return a.apply(p)
	}
	fresh := !a.streamAt.IsZero() && now.Sub(a.streamAt) < alignWindow
	if fresh && (!a.measured || a.calTitle != p.Title) {
		a.measure(p, a.rawBefore)
	}
	return a.apply(p)
}

// measure takes the lead from a report describing the current stream's start. A new track starts at
// its beginning; the track that was already playing (a resume, a seek) starts where the report says.
func (a *aligner) measure(p media.Position, before string) {
	ext := p.Pos + time.Duration(float64(a.streamAt.Sub(p.At))*p.Rate) // the server's place as the audio starts
	start := time.Duration(0)
	if p.Title == a.paused || (p.Title == before && p.Pos >= alignResume) {
		start = p.Pos - max(0, p.At.Sub(a.streamAt))
	}
	bias := ext - start
	if bias < alignLeast || bias > alignMost {
		bias = 0
	}
	a.bias, a.measured, a.calTitle, a.paused = bias, true, p.Title, ""
}

func (a *aligner) apply(p media.Position) media.Position {
	p.Pos -= a.bias
	return p
}

// lead is the measured lead, for the log.
func (a *aligner) lead() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.bias
}
