//go:build !dot

package display

import "testing"

func TestACommandWithNoAnswerLeavesAtOnce(t *testing.T) {
	if got := lingerFor("", ""); got != quietLinger {
		t.Errorf("no answer: %v", got)
	}
	if got := lingerFor("It's 5 degrees", ""); got != linger() {
		t.Errorf("an answer: %v", got)
	}
	if got := lingerFor("", "No reply"); got != linger() {
		t.Errorf("a failure: %v", got)
	}
}
