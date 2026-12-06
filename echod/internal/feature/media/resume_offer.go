package media

import (
	"sync"
	"time"
)

// A device that loses power while music plays comes back to Music Assistant, which picks the queue
// up where it was and plays it at once: music out of nowhere seconds after the screen lights. The
// Sendspin session pauses that first play instead (OfferResume), and the screen says so and offers play.

// resumeOfferFor is how long the screen offers it.
const resumeOfferFor = 20 * time.Second

var resumeOffer struct {
	sync.Mutex
	at time.Time
}

// OfferResume says music the server started by itself as the device came up was paused, to ask first.
func OfferResume() {
	resumeOffer.Lock()
	resumeOffer.at = time.Now()
	resumeOffer.Unlock()
}

// ResumeOffered is how long ago the offer was made, while the screen should still make it.
func ResumeOffered(now time.Time) (time.Duration, bool) {
	resumeOffer.Lock()
	defer resumeOffer.Unlock()
	if resumeOffer.at.IsZero() {
		return 0, false
	}
	since := now.Sub(resumeOffer.at)
	if since < 0 || since > resumeOfferFor {
		return 0, false
	}
	return since, true
}

// ResumeTaken ends the offer: the music was played, or something else was.
func ResumeTaken() {
	resumeOffer.Lock()
	resumeOffer.at = time.Time{}
	resumeOffer.Unlock()
}
