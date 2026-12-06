package home

import (
	"testing"
	"time"
)

// The Music Assistant player, once found, is kept a while and let go when it has gone.
func TestMusicAssistantPlayerIsKeptAndForgotten(t *testing.T) {
	maEntity.mu.Lock()
	maEntity.id, maEntity.at = "media_player.kept", time.Now()
	maEntity.mu.Unlock()
	t.Cleanup(forgetMusicAssistantPlayer)
	if id, err := knownMusicAssistantPlayer(); err != nil || id != "media_player.kept" {
		t.Fatalf("kept player = %q, %v", id, err)
	}
	forgetMusicAssistantPlayer()
	maEntity.mu.Lock()
	gone := maEntity.id == ""
	maEntity.mu.Unlock()
	if !gone {
		t.Error("the player was not forgotten")
	}
}
