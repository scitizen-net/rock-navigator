package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// A digit of the mass was lost when the rock was recorded.
func TestToldWhatIsPutRight(t *testing.T) {
	l, m, at := start(t)
	r := m.Rocks[len(m.Rocks)-1]
	look := func(s scanResult) (heads []int, line string) {
		for range 30 {
			scanFrom(l.e, l.c, s, at, l.ship)
			v := l.e.overlay()
			if v.Scan != nil && (len(heads) == 0 || heads[len(heads)-1] != v.Told) {
				heads = append(heads, v.Told)
			}
			if v.News != "" {
				line = v.News
				if dir := os.Getenv("ROCK_PICTURES"); dir != "" {
					savePNG(dir+"/news.png", drawGuide(v, 2))
				}
			}
		}
		return
	}
	look(whole) // its place is settled
	l.c.t = l.c.t.Add(time.Hour)
	if heads, line := look(whole); line != "" || len(heads) != 1 || heads[0] != toldKnown {
		t.Fatalf("nothing is new: %v %q", heads, line)
	}
	r.Mass = 12
	l.c.t = l.c.t.Add(time.Hour)
	l.e.shown = shown{}
	heads, line := look(whole)
	if len(heads) != 2 || heads[0] != toldKnown || heads[1] != toldNews || !strings.HasPrefix(line, "масса "+number(whole.Mass)) || strings.Contains(line, "·") {
		t.Fatalf("%v %q", heads, line)
	}
	l.c.t = l.c.t.Add(time.Hour)
	if heads, line := look(whole); line != "" || len(heads) != 1 {
		t.Fatalf("told again: %v %q", heads, line)
	}
}
