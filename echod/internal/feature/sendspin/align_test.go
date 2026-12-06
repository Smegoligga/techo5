package sendspin

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
)

// at is a time in the Echo log's seconds.
func at(s float64) time.Time { return time.Unix(0, 0).Add(time.Duration(s * float64(time.Second))) }

func ms(v float64) time.Duration { return time.Duration(v * float64(time.Millisecond)) }

func near(t *testing.T, what string, got, want time.Duration) {
	t.Helper()
	if (got - want).Abs() > 60*time.Millisecond {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

// The timings are from a real evening: a skip whose report came after its audio, and one whose report
// came 1.35 s before it, with the next track carried on in the same stream.
func TestTheWordsKeepToTheAudio(t *testing.T) {
	var a aligner
	// Next: the audio plays from 1831.51; the server says 1.416 s in at 1832.32, when it is 0.81 s.
	a.started(at(1831.51), at(1831.29))
	p := a.heard(media.Position{Title: "B", At: at(1832.32), Pos: ms(1416), Rate: 1}, at(1832.32))
	near(t, "after its audio", p.Now(at(1832.32)), ms(810))

	// Next again: the server's report comes first and the audio 1.35 s after it.
	p = a.heard(media.Position{Title: "C", At: at(1874.23), Pos: ms(1358), Rate: 1}, at(1874.23))
	p, ok := a.started(at(1875.58), at(1875.34))
	if !ok {
		t.Fatal("the report just before the stream was not taken for it")
	}
	near(t, "before its audio", p.Now(at(1875.58)), 0)
	near(t, "held until its audio", p.Now(at(1875.0)), 0)
	near(t, "the lead", a.lead(), ms(2708))

	// The stream carries on to the next track: its report has the same lead.
	p = a.heard(media.Position{Title: "D", At: at(2020.41), Pos: ms(7610), Rate: 1}, at(2020.41))
	near(t, "the next track", p.Now(at(2020.41)), ms(7610-2708))
}

func TestAResumeStartsWhereItWas(t *testing.T) {
	var a aligner
	a.started(at(100), at(100))
	a.heard(media.Position{Title: "A", At: at(100.5), Pos: ms(500), Rate: 1}, at(100.5))
	// Paused at 78 s; the resume's report says 78.453 s, its audio starts 0.54 s later from there.
	a.heard(media.Position{Title: "A", At: at(180), Pos: ms(78453), Rate: 0}, at(180))
	a.heard(media.Position{Title: "A", At: at(2268.80), Pos: ms(78453), Rate: 1}, at(2268.80))
	p, _ := a.started(at(2269.34), at(2269.0))
	near(t, "resumed", p.Now(at(2269.34)), ms(78453))
	near(t, "a second on", p.Now(at(2270.34)), ms(79453))
}

func TestABackToTheStartIsTheStart(t *testing.T) {
	var a aligner
	a.heard(media.Position{Title: "A", At: at(10), Pos: ms(60000), Rate: 1}, at(10))
	// Back: the same track from its beginning; a passing standstill at 0 is not a pause.
	a.heard(media.Position{Title: "A", At: at(11), Pos: 0, Rate: 0}, at(11))
	a.started(at(12.0), at(11.8))
	p := a.heard(media.Position{Title: "A", At: at(12.5), Pos: ms(1100), Rate: 1}, at(12.5))
	near(t, "restarted", p.Now(at(12.5)), ms(500))
}

func TestAWildLeadIsNotTaken(t *testing.T) {
	var a aligner
	a.started(at(10), at(10))
	p := a.heard(media.Position{Title: "A", At: at(11), Pos: ms(40000), Rate: 1}, at(11))
	near(t, "as the server says", p.Now(at(11)), ms(40000))
}
