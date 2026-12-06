package media

import "sync"

// The queue's shuffle and repeat, as the server playing to this device last said them (Sendspin's
// metadata). The music page lights its buttons from them; known is false until a server has said.
var queueMode struct {
	sync.Mutex
	known   bool
	shuffle bool
	repeat  string // "off", "one" or "all"
}

// SetQueueMode takes what the server says; either may be missing from a message, which leaves it.
func SetQueueMode(shuffle *bool, repeat *string) {
	if shuffle == nil && repeat == nil {
		return
	}
	queueMode.Lock()
	defer queueMode.Unlock()
	queueMode.known = true
	if shuffle != nil {
		queueMode.shuffle = *shuffle
	}
	if repeat != nil {
		queueMode.repeat = *repeat
	}
}

// QueueMode is the queue's shuffle and repeat, and whether a server has said them.
func QueueMode() (shuffle bool, repeat string, known bool) {
	queueMode.Lock()
	defer queueMode.Unlock()
	r := queueMode.repeat
	if r == "" {
		r = "off"
	}
	return queueMode.shuffle, r, queueMode.known
}
