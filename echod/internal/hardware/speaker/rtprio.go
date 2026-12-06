package speaker

import (
	"log/slog"
	"runtime"

	"golang.org/x/sys/unix"
)

// The playback loop has one job with a deadline: hand the card its next period before the ring runs
// dry. On a Show 5 with two of its four cores online and the screen decoding a cover, blurring it and
// drawing the page, an ordinary thread can miss that by tens of milliseconds, which the card plays as
// a gap and Sendspin then has to win back (a crackle a few seconds into a song, as the page arrives).
// So the loop runs on its own thread at a modest real-time priority: above everything that draws or
// decodes, below the kernel's own audio and interrupt threads. It sleeps in the card's write between
// periods, so it takes no more CPU than before, only takes it first.
const playbackPriority = 20

// setRealtime is a variable for the tests, which have no right to real-time scheduling.
var setRealtime = func(on bool) error {
	attr := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_NORMAL}
	if on {
		attr.Policy, attr.Priority = unix.SCHED_FIFO, playbackPriority
	}
	return unix.SchedSetAttr(0, &attr, 0)
}

// realtimePlayback puts the calling goroutine on a thread of its own at playbackPriority and returns
// what undoes it. Refused (no CAP_SYS_NICE, a kernel without it), playback carries on as it always
// has. The thread goes back to the runtime only once it is ordinary again; if that fails it stays
// locked, and dies with the goroutine rather than run other goroutines in real time.
func realtimePlayback() (undo func()) {
	runtime.LockOSThread()
	if err := setRealtime(true); err != nil {
		runtime.UnlockOSThread()
		slog.Info("playback thread stays at normal priority", "err", err)
		return func() {}
	}
	slog.Info("playback thread at real-time priority", "priority", playbackPriority)
	return func() {
		if err := setRealtime(false); err != nil {
			slog.Warn("playback thread could not return to normal priority", "err", err)
			return
		}
		runtime.UnlockOSThread()
	}
}
