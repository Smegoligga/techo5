package detect

import (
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
