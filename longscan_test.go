package main

import (
	"math"
	"testing"
)

func TestPanelShowsMoreLater(t *testing.T) {
	first := scanResult{Name: "BEXALITE (RAW)", Mass: 25528, Resistance: 59, Instability: 377.09, SCU: 27.49,
		Parts: []part{{6.59, "BEXALITE (RAW)", 597, false}, {71.19, "BEXALITE (RAW)", 302, false}, {22.22, inert, 0, false}}}
	then := first
	then.Parts = []part{{6.12, "BEXALITE (RAW)", 597, false}, {70.85, "BEXALITE (RAW)", 302, false}, {4.32, "GOLD (ORE)", 264, false}, {3.39, "BORASE (ORE)", -1, false}, {15.32, inert, 0, false}}
	for _, long := range []int{8, 60} {
		l := newLook(t, 1)
		l.ship = alone
		m, at := l.e.db.Maps[0], alone.add(vec3{60, 0, 0})
		n := len(m.Rocks)
		look := func(s scanResult, times int) {
			for i := range times {
				scanFrom(l.e, l.c, s, at, l.ship.add(vec3{float64(i%6) * 6, 0, 0}))
				l.see()
			}
		}
		look(first, long)
		misread := then
		misread.Parts = []part{{6.12, "BEXALITE (RAW)", 597, false}, {70.85, "BEXALITE (RAW)", 302, false}, {4.32, "GOLD (ORE)", 264, false}}
		look(misread, 2)
		look(then, 5)
		if len(m.Rocks) != n+1 {
			t.Fatalf("after %d: %d rocks", long, len(m.Rocks)-n)
		}
		r := m.Rocks[n]
		if len(r.Parts) != 5 || r.Parts[0].Percent != 6.12 || r.Parts[3].Quality != -1 {
			t.Fatalf("after %d: %v", long, r.Parts)
		}
		l.pause(lookLasts)
		better := then
		better.Mass, better.Parts = 2552, []part{{6.12, "BEXALITE (RAW)", 59, false}, {70.85, "BEXALITE (RAW)", -1, false}, {4.32, "GOLD (ORE)", 264, false}, {3.39, "BORASE (ORE)", 584, false}, {15.32, inert, 0, false}}
		look(better, 8)
		if len(m.Rocks) != n+1 || r.Mass != 25528 || r.Parts[0].Quality != 597 || r.Parts[1].Quality != 302 || r.Parts[3].Quality != 584 {
			t.Fatalf("after %d: %v %v", long, r.Mass, r.Parts)
		}
		if s := (scanResult{Parts: r.Parts}); !s.complete() || math.IsNaN(r.Err) {
			t.Fatal(r.Parts)
		}
	}
}
