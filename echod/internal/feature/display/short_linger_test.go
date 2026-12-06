//go:build !dot

package display

import (
	"testing"
	"time"
)

// A confirmation goes after shortLinger, any other answer after the answer time, and one with nothing
// said at once.
func TestShortAnswersGoSooner(t *testing.T) {
	if got := lingerFor("Volume 60 to 40%", ""); got != min(linger(), shortLinger) {
		t.Errorf("short answer lingers %v", got)
	}
	for _, a := range []string{"It is sunny and 72 degrees in Sheffield today.", "It's 5 degrees", "Volume is at 20 percent and rising slowly now"} {
		if got := lingerFor(a, ""); got != linger() {
			t.Errorf("%q lingers %v, want %v", a, got, linger())
		}
	}
	for _, a := range []string{"Volume set", "Volume is 20%", "Turned on the light", "Done."} {
		if got := lingerFor(a, ""); got != min(linger(), shortLinger) {
			t.Errorf("%q lingers %v", a, got)
		}
	}
	if got := lingerFor("", ""); got != quietLinger {
		t.Errorf("no answer lingers %v", got)
	}
	if got := lingerFor("Sorry", "no connection"); got != linger() {
		t.Errorf("a failure lingers %v, want the answer time", got)
	}
	if shortLinger > 3*time.Second {
		t.Error("shortLinger is not short")
	}
}
