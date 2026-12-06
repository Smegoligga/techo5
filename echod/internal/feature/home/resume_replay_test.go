package home

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
)

func TestAnEndedQueuePlaysItsTrackAgain(t *testing.T) {
	ended := hass.State{State: "idle", Attributes: map[string]any{"media_content_id": "spotify--x://track/1"}}
	if got := replayURI(ended); got != "spotify--x://track/1" {
		t.Errorf("ended: %q", got)
	}
	playing := hass.State{State: "playing", Attributes: map[string]any{"media_content_id": "spotify--x://track/1"}}
	if got := replayURI(playing); got != "" {
		t.Errorf("playing: %q, want nothing", got)
	}
	if got := replayURI(hass.State{State: "idle"}); got != "" {
		t.Errorf("nothing held: %q", got)
	}
}
