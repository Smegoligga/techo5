package detect

import (
	"os"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// With openWakeWord on its own goroutine, handing it a frame never waits for its step: the frame loop
// is held up by microseconds, not by the step's milliseconds.
func TestOpenWakeWordDoesNotHoldUpTheLoop(t *testing.T) {
	path := os.Getenv("OWW_MODEL")
	if path == "" {
		t.Skip("OWW_MODEL is not set")
	}
	b, err := newBackend(wake.KindOpenWakeWord)
	if err != nil {
		t.Fatal(err)
	}
	ob := b.(*owwBackend)
	defer ob.close()
	if ob.frames == nil {
		t.Skip("one core: the backend runs in the loop")
	}
	if err := ob.load(wake.Model{ID: "w", Path: path, Kind: wake.KindOpenWakeWord}); err != nil {
		t.Fatal(err)
	}
	frame := make([]int16, 320)
	var worst time.Duration
	for i := range 200 {
		for j := range frame {
			frame[j] = int16((i*320 + j) * 37 % 2000)
		}
		began := time.Now()
		ob.feed(frame)
		worst = max(worst, time.Since(began))
		time.Sleep(2 * time.Millisecond)
	}
	t.Logf("worst hand-over: %v", worst)
	if worst > 2*time.Millisecond {
		t.Errorf("a frame waited %v for the step", worst)
	}
}
