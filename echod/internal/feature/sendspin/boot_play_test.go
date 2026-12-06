package sendspin

import (
	"testing"
	"time"
)

// The other tests play from their first moment: none of those is the server resuming after a power cut.
func init() { bootPlaySeen.Store(true) }

func TestTheServersOwnPlayAtStartIsCaughtOnce(t *testing.T) {
	was := bootPlaySeen.Load()
	defer bootPlaySeen.Store(was)

	bootPlaySeen.Store(false)
	if !startedByItself(daemonStarted.Add(5 * time.Second)) {
		t.Error("a play 5 s after start was not taken for the server's own")
	}
	if startedByItself(daemonStarted.Add(6 * time.Second)) {
		t.Error("a second play was taken for it too")
	}
	bootPlaySeen.Store(false)
	if startedByItself(daemonStarted.Add(2 * time.Minute)) {
		t.Error("a play two minutes in was taken for it")
	}
}
