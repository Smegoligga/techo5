package sendspin

import (
	"math"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// anchored fixes the frame/time origin directly, so the tests are about placement rather than about
// what the clock filter happened to converge to.
func anchored(t *testing.T) *out {
	t.Helper()

	o := newOut(nil)
	o.ready = true
	o.anchored = true
	o.frame = 1000
	o.at = 0
	o.played = 1000
	return o
}

func frames(n int) []int16 { return make([]int16, n*speaker.Channels) }

func tone(n int, v int16) []int16 {
	s := frames(n)
	for i := range s {
		s[i] = v
	}
	return s
}

// microsFor is the server timestamp that lands audio n frames after the anchor.
func microsFor(n int64) int64 { return n * 1e6 / speaker.Rate }

func rendered(o *out, from uint64, n int) []int16 {
	buf := frames(n)
	o.Render(from, buf)
	return buf
}

// The whole point: the same timestamp lands on the same frame no matter when it arrived.
func TestAChunkLandsOnTheFrameItsTimestampAsksFor(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(480), tone(10, 500))

	if got := rendered(o, 1000, 10)[0]; got != 0 {
		t.Errorf("at the anchor = %d, want silence, the audio is 480 frames later", got)
	}
	if got := rendered(o, 1480, 10)[0]; got != 500 {
		t.Errorf("at the placed frame = %d, want 500", got)
	}
}

// Arriving out of order must not matter, which is what makes a jitter burst recoverable.
func TestOrderOfArrivalDoesNotMoveAudio(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(480), tone(10, 700))
	o.write(microsFor(0), tone(10, 300))

	if got := rendered(o, 1000, 10)[0]; got != 300 {
		t.Errorf("first chunk = %d, want 300", got)
	}
	if got := rendered(o, 1480, 10)[0]; got != 700 {
		t.Errorf("second chunk = %d, want 700", got)
	}
}

// A gap between chunks is silence at the frames nobody filled, not audio pulled earlier.
func TestAGapPlaysAsSilenceRatherThanShiftingWhatFollows(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(0), tone(10, 400))
	o.write(microsFor(2000), tone(10, 900))

	if got := rendered(o, 1010, 10)[0]; got != 0 {
		t.Errorf("in the gap = %d, want silence", got)
	}
	if got := rendered(o, 3000, 10)[0]; got != 900 {
		t.Errorf("after the gap = %d, want 900", got)
	}
}

// Audio whose frame has already gone is dropped, not played late. Playing it is what leaves a room
// permanently behind the others.
func TestAudioThatArrivesAfterItsFrameIsDropped(t *testing.T) {
	o := anchored(t)
	rendered(o, 5000, 10)

	o.write(microsFor(0), tone(10, 600))

	if o.late.Load() != 1 {
		t.Errorf("late = %d, want 1", o.late.Load())
	}
	if got := rendered(o, 5010, 10)[0]; got != 0 {
		t.Errorf("played = %d, want silence", got)
	}
}

// Only the part of a chunk that is still due gets played.
func TestAPartlyLateChunkKeepsTheFramesStillToCome(t *testing.T) {
	o := anchored(t)
	rendered(o, 1005, 1)

	o.write(microsFor(0), tone(10, 800))

	if got := rendered(o, 1005, 5)[0]; got != 800 {
		t.Errorf("remainder = %d, want 800", got)
	}
}

// An underrun re-asks for the same frames, so dropping what has passed cannot be a consume.
func TestRenderingTheSameFrameTwiceGivesTheSameAudio(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(0), tone(10, 250))

	first := rendered(o, 1000, 10)[0]
	second := rendered(o, 1000, 10)[0]

	if first != 250 || second != 250 {
		t.Errorf("got %d then %d, want 250 both times", first, second)
	}
}

// A timestamp we cannot believe must not turn into an allocation.
func TestAbsurdlyDistantAudioIsRefused(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(holdMax+speaker.Rate), tone(10, 100))

	if o.dropped.Load() != 1 {
		t.Errorf("dropped = %d, want 1", o.dropped.Load())
	}
	if len(o.pcm) != 0 {
		t.Errorf("held %d samples, want none", len(o.pcm))
	}
}

func TestDuckingAppliesAsFramesAreRendered(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(0), tone(10, 1000))
	o.gain, o.target = 0.5, 0.5

	if got := rendered(o, 1000, 10)[0]; got != 500 {
		t.Errorf("ducked = %d, want 500", got)
	}
}

// A duck, and coming back up from one, move over duckFrames rather than in one step (#509): the first
// frame after either is barely changed, every frame is a little nearer the target than the one before,
// and the level arrives there and stays.
func TestADuckAndItsReleaseRamp(t *testing.T) {
	o := anchored(t)
	const n = 3 * duckFrames
	o.write(microsFor(0), tone(n, 10000))
	want := scale(10000, float32(math.Pow(10, -15.0/20)))

	check := func(name string, from uint64, down bool, end int16) {
		t.Helper()
		buf := rendered(o, from, duckFrames+100)
		first, prev := buf[0], buf[0]
		start := want // where the level was before this move
		if down {
			start = 10000
		}
		if d := int(first) - int(start); d > 10 || d < -10 {
			t.Errorf("%s: the first frame is %d, a step rather than the start of a ramp", name, first)
		}
		for f := speaker.Channels; f < len(buf); f += speaker.Channels {
			if buf[f] != buf[f+1] {
				t.Fatalf("%s: frame %d's channels differ: %d, %d", name, f/2, buf[f], buf[f+1])
			}
			if (down && buf[f] > prev) || (!down && buf[f] < prev) {
				t.Fatalf("%s: frame %d went the wrong way: %d after %d", name, f/2, buf[f], prev)
			}
			prev = buf[f]
		}
		if last := buf[len(buf)-1]; last < end-1 || last > end+1 {
			t.Errorf("%s: ended at %d, want %d", name, last, end)
		}
	}
	o.Duck(-15)
	check("duck", 1000, true, want)
	o.Duck(0)
	check("release", 1000+duckFrames+100, false, 10000)
}

func TestSuspendedPlaysNothing(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(0), tone(10, 1000))
	o.held = true

	if got := rendered(o, 1000, 10)[0]; got != 0 {
		t.Errorf("suspended = %d, want silence", got)
	}
}

// A flush ends the timeline: what comes next anchors again rather than against the old stream.
func TestFlushDropsTheAnchor(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(0), tone(10, 100))
	o.flush()

	if o.anchored {
		t.Error("still anchored after a flush")
	}
	if len(o.pcm) != 0 {
		t.Errorf("held %d samples, want none", len(o.pcm))
	}
}

// ramp is audio whose frames can be told apart, so a repeated or skipped one shows.
func ramp(n int) []int16 {
	s := frames(n)
	for i := range s {
		s[i] = int16(i / speaker.Channels)
	}
	return s
}

// heard is the write position at which the anchor frame is the one being heard: the tail further on.
const heard = 1000 + uint64(tailFrames)

// listening anchors a room and queues a ramp from the anchor to well past the write position, as a
// running stream has, then puts the card where the anchor frame is being heard, so that only the
// server clock decides what the correction sees.
func listening(t *testing.T) *out {
	t.Helper()
	o := anchored(t)
	o.write(microsFor(0), ramp(int(tailFrames)+4800))
	o.played = heard
	return o
}

// A room whose speaker runs fast finds itself rendering frames the server clock has not reached yet.
// The renderer should repeat frames until the two agree, moving the anchor with them.
func TestDriftCorrectionRepeatsFramesWhenEarly(t *testing.T) {
	o := listening(t)

	// The server clock says a frame well outside the deadband is due where the card is hearing 1000.
	// Sized against the band rather than fixed, so that the band can be retuned without rewriting what
	// this is asking: correct until the two are inside it, and no further.
	early := int64(4 * driftBand)
	o.now = func() int64 { return microsFor(-early) }
	for range 8 * driftBand {
		o.Render(heard, frames(1))
	}

	if o.corrected < early-2*driftBand || o.corrected > early {
		t.Fatalf("corrected %d frames, want most of %d", o.corrected, early)
	}
	if int64(o.frame) != 1000+o.corrected {
		t.Fatalf("anchor frame %d did not move with the %d frames repeated", o.frame, o.corrected)
	}
	if got := len(o.pcm) / speaker.Channels; got != 4800+int(o.corrected) {
		t.Fatalf("queue holds %d frames, want %d", got, 4800+int(o.corrected))
	}
	// The repeats are spread over the head of the queue as a change of speed (TestCorrectionsDoNotClick
	// has how smoothly); past the stretched head the original run follows, moved on by the frames added.
	// The test renders the same head every time, so the corrections all stretch it: past them all.
	at := stretchFrames + int(o.corrected) + 10
	if want := int16(heard-1000) + int16(at) - int16(o.corrected); o.pcm[at*speaker.Channels] != want {
		t.Fatalf("frame %d is %d, want %d", at, o.pcm[at*speaker.Channels], want)
	}
}

func TestDriftCorrectionSkipsFramesWhenLate(t *testing.T) {
	o := listening(t)

	late := int64(4 * driftBand)
	o.now = func() int64 { return microsFor(late) }
	for range 8 * driftBand {
		o.Render(heard, frames(1))
	}

	if o.corrected > -(late-2*driftBand) || o.corrected < -late {
		t.Fatalf("corrected %d frames, want most of %d", o.corrected, -late)
	}
	if int64(o.frame) != 1000+o.corrected {
		t.Fatalf("anchor frame %d did not move with the %d frames skipped", o.frame, -o.corrected)
	}
	// The skips are spread over the head, which starts with the frame that was due: no jump.
	if want := int16(heard - 1000); o.pcm[0] != want {
		t.Fatalf("queue head is frame %d, want the frame that was due, %d", o.pcm[0], want)
	}
	at := stretchFrames - int(o.corrected) + 10
	if want := int16(heard-1000) + int16(at) - int16(o.corrected); o.pcm[at*speaker.Channels] != want {
		t.Fatalf("frame %d is %d, want %d", at, o.pcm[at*speaker.Channels], want)
	}
}

// A large error at the start of a stream is a misplaced anchor, and is put right in one step of
// silence rather than a frame at a time.
func TestDriftCorrectionSnapsLargeErrors(t *testing.T) {
	o := listening(t)
	o.now = func() int64 { return microsFor(-2400) }
	for range 800 {
		o.Render(heard, frames(1))
	}
	// The snap takes out the bulk of it and the fine correction walks the rest in, stopping once it is
	// inside the band, so what is left over is the band's width rather than nothing.
	if o.corrected < 2400-2*driftBand || o.corrected > 2400+driftBand {
		t.Fatalf("corrected %d frames, want about 2400", o.corrected)
	}
	// Silence, faded into from the audio that was due rather than cut to.
	if o.pcm[1000*speaker.Channels] != 0 {
		t.Fatal("the snap did not insert silence at the head")
	}
	if int64(o.frame) != 1000+o.corrected {
		t.Fatalf("anchor frame %d did not move with the %d frames inserted", o.frame, o.corrected)
	}
}

// Inside the band nothing moves: correcting jitter would be worse than the jitter.
func TestDriftCorrectionLeavesSmallErrorsAlone(t *testing.T) {
	o := listening(t)
	o.now = func() int64 { return microsFor(-10) }
	for range 400 {
		o.Render(heard, frames(1))
	}
	if o.corrected != 0 || o.frame != 1000 {
		t.Fatalf("corrected %d, frame %d", o.corrected, o.frame)
	}
}

// A stream that ends while a reply holds the speaker gives the speaker back held. The reply's end goes
// to the backgrounds there are, and this one has left, so it has to forget the hold itself: the next
// stream joined held and stayed silent for as long as it played.
func TestAStreamThatEndsHeldForgetsTheHold(t *testing.T) {
	o := newOut(speaker.New())
	o.Suspend()
	o.close()
	o.mu.Lock()
	held := o.held
	o.mu.Unlock()
	if held {
		t.Fatal("a closed stream kept the hold on it")
	}
}

// A delay places the same timestamp later by exactly that many frames, which is how a room is held
// back to match a slower player.
func TestADelayPlacesAudioLater(t *testing.T) {
	o := anchored(t)
	o.setDelay(10) // 480 frames
	o.write(microsFor(0), tone(10, 500))

	if got := rendered(o, 1000, 10)[0]; got != 0 {
		t.Errorf("at the undelayed frame = %d, want silence", got)
	}
	if got := rendered(o, 1480, 10)[0]; got != 500 {
		t.Errorf("at the delayed frame = %d, want 500", got)
	}
}

// Changing the delay in a stream that is playing moves what is already queued, and what arrives next
// lands against it with no seam.
func TestChangingTheDelayMovesWhatIsQueued(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(0), tone(10, 500))
	o.setDelay(10)
	o.write(microsFor(10), tone(10, 600))

	if got := rendered(o, 1480, 10)[0]; got != 500 {
		t.Errorf("queued audio at the delayed frame = %d, want 500", got)
	}
	if got := rendered(o, 1490, 10)[0]; got != 600 {
		t.Errorf("the next chunk = %d, want 600, right after it", got)
	}

	// Rendering consumed what was queued, so take the delay off in a fresh stream.
	o = anchored(t)
	o.write(microsFor(0), tone(10, 500))
	o.setDelay(10)
	o.setDelay(0)
	if got := rendered(o, 1000, 10)[0]; got != 500 {
		t.Errorf("after the delay is taken off, queued audio at its own frame = %d, want 500", got)
	}
}

func TestADelayIsHeldToTheSettingsRange(t *testing.T) {
	o := anchored(t)
	o.setDelay(-5)
	if o.delay != 0 {
		t.Errorf("a negative delay = %d frames, want 0", o.delay)
	}
	o.setDelay(1 << 20)
	if want := int64(speaker.Rate); o.delay != want {
		t.Errorf("a huge delay = %d frames, want %d (one second)", o.delay, want)
	}
}

type otherSource struct{}

func (otherSource) Render(uint64, []int16) {}

// A cast attached while this output was stood down and cleared the speaker's one source slot when it
// ended: resuming takes it back, so the music does not carry on in silence.
func TestResumeTakesTheSourceSlotBack(t *testing.T) {
	p := speaker.New()
	o := newOut(p)
	o.ready = true
	p.Attach(otherSource{})
	o.Suspend()
	p.Attach(nil)
	o.Resume()
	if p.Source() != speaker.Source(o) {
		t.Fatal("the output was not attached after resuming")
	}
	o.ready = false
	p.Attach(nil)
	o.Resume()
	if p.Source() != nil {
		t.Fatal("an output that is not open took the slot")
	}
}

// A new stream/start with no end, during a cast, opens the output again while it is stood down: it must
// not take the speaker's one slot, which leaves the cast silent. Resume takes it back later.
func TestOpenWhileStoodDownLeavesTheSlotAlone(t *testing.T) {
	p := speaker.New()
	o := newOut(p)
	if err := o.open(speaker.Rate, speaker.Channels, speaker.Bits); err != nil {
		t.Fatal(err)
	}
	cast := otherSource{}
	p.Attach(cast) // the cast took the slot when it started
	o.Suspend()
	if err := o.open(speaker.Rate, speaker.Channels, speaker.Bits); err != nil {
		t.Fatal(err)
	}
	if p.Source() != speaker.Source(cast) {
		t.Fatal("a stream restarting during a cast took the slot from it")
	}
	o.Resume()
	if p.Source() != speaker.Source(o) {
		t.Fatal("the output did not take the slot back when it resumed")
	}
}

// sine is a loud 1 kHz tone, the kind of signal a cut in the waveform is heard on as a click.
func sine(n int) []int16 {
	s := frames(n)
	for i := range n {
		v := int16(20000 * math.Sin(2*math.Pi*1000*float64(i)/speaker.Rate))
		for c := range speaker.Channels {
			s[i*speaker.Channels+c] = v
		}
	}
	return s
}

// maxStep is the largest change between neighboring frames in the first n frames: on a sine, a cut
// shows as a step far over the tone's own.
func maxStep(pcm []int16, n int) int {
	most := 0
	for i := 1; i < n && (i+1)*speaker.Channels <= len(pcm); i++ {
		d := int(pcm[i*speaker.Channels]) - int(pcm[(i-1)*speaker.Channels])
		most = max(most, d, -d)
	}
	return most
}

// Every kind of correction, on a loud tone, leaves no step bigger than the tone's own (plus a little
// for a fade): the crackle at the start of a song was these, frames repeated and dropped 47 times a
// second while the clock settled, and snaps cut straight to silence or across a gap.
func TestCorrectionsDoNotClick(t *testing.T) {
	natural := int(math.Round(20000 * 2 * math.Pi * 1000 / speaker.Rate))
	for _, c := range []struct {
		name string
		do   func([]int16) []int16
	}{
		{"longer", func(p []int16) []int16 { return stretchHead(p, +1) }},
		{"shorter", func(p []int16) []int16 { return stretchHead(p, -1) }},
		{"snap later", func(p []int16) []int16 { return insertQuiet(p, 480) }},
		{"snap earlier", func(p []int16) []int16 { return skipSmoothly(p, 480) }},
	} {
		// What was already played ends on the frame before the queue's head; the join counts too.
		all := sine(48001)
		played, queue := all[:speaker.Channels], append([]int16(nil), all[speaker.Channels:]...)
		for range 50 {
			queue = c.do(queue)
		}
		joined := append(append([]int16(nil), played...), queue...)
		if got := maxStep(joined, 2000); got > natural*11/10 {
			t.Errorf("%s: a step of %d, the tone's own is %d", c.name, got, natural)
		}
	}
}

// A room that suddenly falls 64 ms behind (the card ran dry while the device was busy) catches up in
// one snap, not six: the smoothed error first crosses the band at about a sixth of a sudden step, and
// snapping only that much was six skips in a second and a half, each heard.
func TestASuddenStallIsOneSnap(t *testing.T) {
	o := listening(t)
	late := int64(speaker.Rate * 64 / 1000)
	o.now = func() int64 { return microsFor(late) }
	snaps := 0
	for range 400 {
		before := o.corrected
		o.Render(heard, frames(1))
		if d := before - o.corrected; d > snapBand {
			snaps++
		}
	}
	if snaps != 1 {
		t.Fatalf("%d snaps, want 1", snaps)
	}
	if o.corrected > -(late-2*driftBand) || o.corrected < -late-driftBand {
		t.Fatalf("corrected %d frames, want about %d", o.corrected, -late)
	}
}

// A skip asked here quietens the track being left at once, and the next stream comes up from silence;
// a server that ignores it has the track heard again once skipFor has passed.
func TestASkipGoesQuietAtOnce(t *testing.T) {
	o := anchored(t)
	o.write(microsFor(0), tone(2*duckFrames, 10000))
	o.skip()
	buf := rendered(o, 1000, 2*duckFrames)
	if first, last := buf[0], buf[len(buf)-1]; first < 9000 || last != 0 {
		t.Errorf("skipping: first frame %d, last %d; want a ramp from full to silence", first, last)
	}
	// The next stream opens: it starts from silence and comes up. (Held, so no speaker is attached.)
	o.held = true
	if err := o.open(speaker.Rate, speaker.Channels, speaker.Bits); err != nil {
		t.Fatal(err)
	}
	if o.skipping || o.gain != 0 || o.target != 1 {
		t.Errorf("after the next stream opens: skipping %v, gain %v, target %v", o.skipping, o.gain, o.target)
	}
}

func TestASkipTheServerIgnoresComesBack(t *testing.T) {
	o := anchored(t)
	o.skip()
	o.Render(1000+skipFor+1, make([]int16, 8))
	if o.skipping || o.target != 1 {
		t.Errorf("a skip that never came: skipping %v, target %v", o.skipping, o.target)
	}
}
