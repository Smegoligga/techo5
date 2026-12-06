package detect

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// openWakeWord on its own goroutine scores the same audio the same as in the loop, a little later.
// OWW_MODEL names an openWakeWord classifier to run (one of the image's, e.g. glados.tflite).
func TestOpenWakeWordOnItsOwnCoreScoresTheSame(t *testing.T) {
	path := os.Getenv("OWW_MODEL")
	if path == "" {
		t.Skip("OWW_MODEL is not set")
	}
	mk := func(async bool) *owwBackend {
		was := owwAsync
		owwAsync = async
		defer func() { owwAsync = was }()
		b, err := newBackend(wake.KindOpenWakeWord)
		if err != nil {
			t.Fatal(err)
		}
		ob := b.(*owwBackend)
		if err := ob.load(wake.Model{ID: "w", Path: path, Kind: wake.KindOpenWakeWord}); err != nil {
			t.Fatal(err)
		}
		return ob
	}
	inline, apart := mk(false), mk(true)
	defer apart.close()
	if apart.frames == nil {
		t.Skip("one core: the backend runs in the loop")
	}

	var want, got []float64
	for i := range 300 { // six seconds of 20 ms frames
		frame := make([]int16, 320)
		for j := range frame {
			n := i*320 + j
			frame[j] = int16(2500*math.Sin(float64(n)*0.07) + float64((n*7919)%1001-500))
		}
		if s, ok := inline.feed(frame); ok {
			want = append(want, s["w"])
		}
		if s, ok := apart.feed(frame); ok {
			got = append(got, s["w"])
		}
		time.Sleep(time.Millisecond)
	}
	// Whatever is still on its way: an empty frame adds no audio.
	deadline := time.Now().Add(2 * time.Second)
	for len(got) < len(want) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		if s, ok := apart.feed(nil); ok {
			got = append(got, s["w"])
		}
	}
	if len(want) == 0 {
		t.Fatal("no scores at all")
	}
	if len(got) != len(want) {
		t.Fatalf("%d scores apart, %d inline", len(got), len(want))
	}
	for i := range want {
		if want[i] != got[i] {
			t.Fatalf("score %d: %v apart, %v inline", i, got[i], want[i])
		}
	}
}
