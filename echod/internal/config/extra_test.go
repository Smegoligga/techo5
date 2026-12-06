package config

import (
	"slices"
	"testing"
)

func TestExtraWakeWordsStartWithTheDefaults(t *testing.T) {
	var w Wake
	if got := w.ExtraWords(4); !slices.Equal(got, []string{"alexa", "glados", "hey_jarvis", ""}) {
		t.Fatalf("defaults: %v", got)
	}
	// One chosen keeps the others as they were, and from then on the choice is what is saved.
	w.Extra, w.ExtraChosen = w.ExtraWords(4), true
	w.Extra[1] = ""
	if got := w.ExtraWords(4); !slices.Equal(got, []string{"alexa", "", "hey_jarvis", ""}) {
		t.Fatalf("after a choice: %v", got)
	}
	w.Extra = nil
	if got := w.ExtraWords(4); !slices.Equal(got, []string{"", "", "", ""}) {
		t.Fatalf("all cleared: %v", got)
	}
}
