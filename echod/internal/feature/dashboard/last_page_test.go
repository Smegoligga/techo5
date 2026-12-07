//go:build !dot

package dashboard

import (
	"testing"
	"time"
)

// A dashboard opened again shows the page it had when it closed at once, not "Loading", and the
// fresh one once that is read.
func TestADashboardOpenedAgainDrawsAtOnce(t *testing.T) {
	f := drawnAt(t, "home/room")
	s := loaded(f)
	s.mu.Lock()
	s.view.Sections = []Section{{Blocks: []Block{{Title: "lights"}}}}
	s.mu.Unlock()
	f.CloseDrawn()

	d := f.Drawn(screenWidth)
	if len(d.Sections) == 0 || d.Sections[0].Blocks[0].Title != "lights" {
		t.Fatalf("opened again: %+v, want the last page at once", d)
	}
	loaded(f) // read: an empty page, which takes the kept one's place
	if d := f.Drawn(screenWidth); len(d.Sections) != 1 || len(d.Sections[0].Blocks) != 0 {
		t.Errorf("once read: %+v, want the fresh page", d)
	}
}

// Nothing is kept for another dashboard, for a page with pictures, or from long ago.
func TestTheKeptPageIsOnlyForTheSameDashboard(t *testing.T) {
	l := lastPage{path: "home/room", view: Drawn{Sections: []Section{{}}}, at: time.Now()}
	if l.page("other/view", time.Now()) != nil {
		t.Error("kept for another dashboard")
	}
	if l.page("home/room", time.Now().Add(lastFor+time.Minute)) != nil {
		t.Error("kept from too long ago")
	}
	if l.page("home/room", time.Now()) == nil {
		t.Error("not kept for the same dashboard")
	}

	f := drawnAt(t, "home/room")
	arrived(loaded(f, room), room)
	f.CloseDrawn()
	if f.last.path != "" {
		t.Error("a page with pictures was kept")
	}
}
