package detect

import (
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sync"
	"sync/atomic"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/HuskerMinion/techo5/echod/internal/component"
	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/detect/assets"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// Extra wake words: Home Assistant offers a device two wake word slots, one per assistant. These are
// more words, heard on the device in slots of their own past the command words', each opening the
// first slot's assistant as its own word does. They are chosen on the device's page, not in Home
// Assistant's wake word selects, so the two slots there are left as they are.

const (
	// ExtraSlot is the first extra wake word's slot, past the command words'.
	ExtraSlot = lastCommandSlot + 1
	// ExtraSlots is how many extra wake words there are.
	ExtraSlots = 4
	// lastSlot is the highest slot anything listens in, the last the engine is sized for.
	lastSlot = ExtraSlot + ExtraSlots - 1
)

// isExtraSlot reports whether a slot is an extra wake word's.
func isExtraSlot(slot int) bool { return slot >= ExtraSlot && slot <= lastSlot }

// assistantSlot is the Home Assistant slot whose assistant a word heard in slot opens: an extra word's is
// the first's, every other is its own.
func assistantSlot(slot int) int {
	if isExtraSlot(slot) {
		return 0
	}
	return slot
}

// extraCutoffs are the extra words' own least cutoffs, as float64 bits: the cutoff their models'
// authors suggest. An extra word has no sensitivity setting of its own and is judged as the first
// slot's word is, whose cutoff suits that word; the stricter of the two stands, so a word tuned to want
// more ("Alexa" 0.9, "Hey Jarvis" 0.97) does not wake on conversation at the first slot's 0.85.
var extraCutoffs [ExtraSlots]atomic.Uint64

// extraCutoff is the least cutoff for slot, 0 for a slot that is not an extra word's or names none.
func extraCutoff(slot int) float64 {
	if !isExtraSlot(slot) {
		return 0
	}
	return math.Float64frombits(extraCutoffs[slot-ExtraSlot].Load())
}

// extraWords are the extra wake words' selects and what they have loaded.
type extraWords struct {
	d      *Detect
	words  [ExtraSlots]*esphome.Select
	opts   [ExtraSlots]*component.Options
	mu     sync.Mutex
	failed map[string]bool // models that failed on the audio, out until chosen again
	nudged atomic.Bool
}

func newExtraWords(d *Detect) *extraWords {
	x := &extraWords{d: d, failed: map[string]bool{}}
	for i := range ExtraSlots {
		sel := &esphome.Select{
			Base: esphome.Base{
				ObjectID: fmt.Sprintf("extra_wake_word_%d", i+1),
				DeviceID: component.DeviceMicrophone,
				Name:     fmt.Sprintf("Extra wake word %d", i+1),
				Icon:     "mdi:account-voice",
				Category: esphome.CategoryConfig,
			},
			Options: []string{commandNone},
		}
		x.words[i], x.opts[i] = sel, component.NewOptions(sel)
		sel.OnCommand = func(v string) {
			id, ok := x.idFor(v)
			if !ok {
				slog.Warn("extra wake word: not a model the device has", "option", v)
				return
			}
			if err := config.Set().Extra().Set(i, ExtraSlots, id); err != nil {
				slog.Error("saving the extra wake word failed", "err", err)
				return
			}
			x.mu.Lock()
			delete(x.failed, id)
			x.mu.Unlock()
			sel.Set(v)
			slog.Info("setting changed", "setting", sel.ObjectID, "using", v)
			x.nudge()
		}
	}
	wake.Lib().Changed.Listen(func(struct{}) { x.nudge() })
	return x
}

func (x *extraWords) entities() []esphome.Entity {
	out := make([]esphome.Entity, 0, ExtraSlots)
	for _, w := range x.words {
		out = append(out, w)
	}
	return out
}

// offered are the models a select offers, each phrase once; not the stop word's.
func (x *extraWords) offered() []wake.Model {
	var out []wake.Model
	for _, m := range x.d.library().Ours() {
		if m.Phrase == assets.StopPhrase || slices.ContainsFunc(out, func(o wake.Model) bool { return o.Phrase == m.Phrase }) {
			continue
		}
		out = append(out, m)
	}
	return out
}

func (x *extraWords) options() []string {
	out := []string{commandNone}
	for _, m := range x.offered() {
		out = append(out, m.Phrase)
	}
	return out
}

func (x *extraWords) idFor(phrase string) (string, bool) {
	if phrase == commandNone {
		return "", true
	}
	for _, m := range x.offered() {
		if m.Phrase == phrase {
			return m.ID, true
		}
	}
	return "", false
}

func (x *extraWords) phraseFor(id string) string {
	if m, ok := wake.Find(x.d.library().Ours(), id); ok && id != "" {
		return m.Phrase
	}
	return commandNone
}

// restore publishes the saved choices.
func (x *extraWords) restore(w config.Wake) {
	ids := w.ExtraWords(ExtraSlots)
	for i, sel := range x.words {
		x.opts[i].Restore(x.options())
		sel.Set(x.phraseFor(ids[i]))
	}
	slog.Info("restored", "what", "extra wake words", "using", ids)
}

// nudge has follow look again, off the caller's goroutine: a load reads a model off disk.
func (x *extraWords) nudge() {
	if x == nil || !x.nudged.CompareAndSwap(false, true) {
		return
	}
	safe.Go("extra wake words", func() {
		x.nudged.Store(false)
		x.follow()
	})
}

// follow loads each chosen word into its slot. A word that is one of Home Assistant's wake words
// already, or chosen twice, listens once: heard in two slots it would open two turns.
func (x *extraWords) follow() {
	x.mu.Lock()
	defer x.mu.Unlock()
	models := x.d.library().Ours()
	ids := config.Get().Wake.ExtraWords(ExtraSlots)
	samePhrase := func(a, b string) bool {
		if a == b {
			return true
		}
		ma, okA := wake.Find(models, a)
		mb, okB := wake.Find(models, b)
		return okA && okB && ma.Phrase == mb.Phrase
	}
	wakes := x.d.wakeWordIDs()
	var listening []string
	for i, id := range ids {
		slot := ExtraSlot + i
		x.opts[i].Set(x.options())
		if v := x.phraseFor(id); x.words[i].Get() != v {
			x.words[i].Set(v)
		}
		m, ok := wake.Find(models, id)
		why := ""
		switch {
		case id == "":
			why = "none chosen"
		case !ok:
			why = "not on the device"
		case x.failed[id]:
			why = "its model failed"
		case slices.ContainsFunc(wakes, func(w string) bool { return samePhrase(w, id) }):
			why = "already a wake word"
		case slices.ContainsFunc(listening, func(w string) bool { return samePhrase(w, id) }):
			why = "chosen twice"
		}
		have, loaded := x.d.engine.Loaded(slot)
		if why == "" {
			extraCutoffs[i].Store(math.Float64bits(m.Suggested))
		}
		if why != "" {
			if loaded {
				x.d.engine.Clear(slot)
				slog.Info("extra wake word off", "n", i+1, "id", have.ID, "why", why)
			}
			continue
		}
		listening = append(listening, id)
		if loaded && have.ID == m.ID {
			continue
		}
		if err := x.d.engine.Use(slot, m); err != nil {
			slog.Error("loading an extra wake word failed", "n", i+1, "id", id, "err", err)
			x.failed[id] = true
			continue
		}
		slog.Info("extra wake word listening", "n", i+1, "id", id)
	}
}

// dropped is the engine having taken an extra word's model out for failing on the audio.
func (x *extraWords) dropped(slot int, id string) {
	x.mu.Lock()
	x.failed[id] = true
	x.mu.Unlock()
	slog.Error("an extra wake word's model failed and is left out until it is chosen again", "n", slot-ExtraSlot+1, "id", id)
}
