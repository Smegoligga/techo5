package detect

import (
	"math"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/feature/wakeword"
)

func TestAnExtraWordOpensTheFirstAssistant(t *testing.T) {
	for i := range ExtraSlots {
		if s := assistantSlot(ExtraSlot + i); s != 0 {
			t.Errorf("extra %d opens slot %d", i+1, s)
		}
	}
	for _, s := range []int{0, 1, StopSlot, HangupSlot, CommandSlot, NextSongSlot} {
		if assistantSlot(s) != s || isExtraSlot(s) {
			t.Errorf("slot %d is not its own", s)
		}
	}
	if ExtraSlot <= lastCommandSlot || ExtraSlot < wakeword.Slots {
		t.Errorf("extra slots overlap: %d", ExtraSlot)
	}
}

// An extra word is held to its own model's cutoff when that is stricter than the first slot's.
func TestAnExtraWordKeepsItsOwnCutoff(t *testing.T) {
	defer extraCutoffs[0].Store(0)
	extraCutoffs[0].Store(math.Float64bits(0.9))
	if got := extraCutoff(ExtraSlot); got != 0.9 {
		t.Fatalf("extra slot: %v, want 0.9", got)
	}
	if got := extraCutoff(0); got != 0 {
		t.Fatalf("Home Assistant's slot: %v, want 0", got)
	}
	if got := extraCutoff(ExtraSlot + 1); got != 0 {
		t.Fatalf("an extra slot naming none: %v, want 0", got)
	}
}
