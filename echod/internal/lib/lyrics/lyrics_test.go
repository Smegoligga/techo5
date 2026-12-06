package lyrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	lrc := "[ar: A Band]\n[00:12.50] First line\n[00:05.00][01:02.25]Chorus\nno time here\n[00:20.123] Third\n[bad:time] x\n"
	got := Parse(lrc)
	want := []Line{
		{At: 5 * time.Second, Text: "Chorus"},
		{At: 12500 * time.Millisecond, Text: "First line"},
		{At: 20123 * time.Millisecond, Text: "Third"},
		{At: 62250 * time.Millisecond, Text: "Chorus"},
	}
	if len(got) != len(want) {
		t.Fatalf("Parse = %v, want %v", got, want)
	}
	for i := range want {
		if got[i].At != want[i].At || got[i].Text != want[i].Text {
			t.Errorf("line %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestAt(t *testing.T) {
	lines := []Line{{At: 5 * time.Second, Text: "one"}, {At: 10 * time.Second, Text: "two"}}
	for _, c := range []struct {
		pos       time.Duration
		cur, next string
		nextAt    time.Duration
	}{
		{0, "", "one", 5 * time.Second},
		{5 * time.Second, "one", "two", 10 * time.Second},
		{12 * time.Second, "two", "", 0},
	} {
		cur, next, at := At(lines, c.pos)
		if cur != c.cur || next != c.next || at != c.nextAt {
			t.Errorf("At(%v) = %q %q %v", c.pos, cur, next, at)
		}
	}
}

// With everything known the exact lookup answers; a song it does not have falls back to a search, where a
// version of another length, an instrumental and one without times are passed over.
func TestFind(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.Header.Get("User-Agent") == "" {
			t.Error("no User-Agent")
		}
		switch r.URL.Path {
		case "/api/get":
			if r.URL.Query().Get("track_name") == "Known" {
				w.Write([]byte(`{"syncedLyrics":"[00:01.00] exact","duration":200}`))
				return
			}
			http.NotFound(w, r)
		case "/api/search":
			w.Write([]byte(`[{"duration":300,"syncedLyrics":"[00:01.00] live take"},
				{"duration":200,"instrumental":true,"syncedLyrics":""},
				{"duration":201,"syncedLyrics":""},
				{"duration":199,"syncedLyrics":"[00:02.00] studio"}]`))
		}
	}))
	defer srv.Close()
	old := Base
	Base = srv.URL
	defer func() { Base = old }()

	lines, err := Find(context.Background(), "Known", "A Band", "An Album", 200*time.Second)
	if err != nil || len(lines) != 1 || lines[0].Text != "exact" {
		t.Errorf("exact: %v %v", lines, err)
	}
	lines, err = Find(context.Background(), "Other", "A Band", "An Album", 200*time.Second)
	if err != nil || len(lines) != 1 || lines[0].Text != "studio" {
		t.Errorf("search: %v %v (asked %v)", lines, err, asked)
	}
	if _, err := Find(context.Background(), "", "A Band", "", 0); err != ErrNone {
		t.Errorf("no title: %v", err)
	}
}

// Enhanced LRC's word stamps are taken out of the words and kept as each word's time.
func TestParseKeepsWordTimes(t *testing.T) {
	got := Parse("[00:12.00]<00:12.30> Hello <00:12.80> big <00:13.10> world\n[00:14.00]Plain line")
	if len(got) != 2 {
		t.Fatalf("%d lines, want 2", len(got))
	}
	if got[0].Text != "Hello big world" || len(got[0].Words) != 3 {
		t.Fatalf("line 1 = %q with %d words", got[0].Text, len(got[0].Words))
	}
	if got[0].Words[1].Text != "big" || got[0].Words[1].At != 12800*time.Millisecond {
		t.Fatalf("word 2 = %+v", got[0].Words[1])
	}
	if got[1].Text != "Plain line" || got[1].Words != nil {
		t.Fatalf("line 2 = %+v", got[1])
	}
	if l := Parse("[00:01.00]a <b> c"); l[0].Text != "a <b> c" || l[0].Words != nil {
		t.Fatalf("angle brackets in words = %+v", l[0])
	}
}
