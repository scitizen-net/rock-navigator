package main

import (
	"math"
	"slices"
	"testing"
	"time"
)

func TestAimAtTheChosenOne(t *testing.T) {
	for _, mouse := range []int{1, 2} {
		var took []float64
		unknown := 0
		for seed := range int64(200) {
			e, _, _ := testEngine(t)
			f := newSim(seed + 900)
			f.mouse = mouse
			e.now = func() time.Time { return f.t }
			f.each = func() {
				if f.n%5 == 0 {
					e.pos = f.ship.pos
					before := e.turned
					e.moveTo(f.ship.pos, f.t, "r_DisplayInfo")
					e.turned = before
				}
				e.turned = f.a // the simulation keeps it
			}
			straight := func(s float64) { f.fly(s, 150, controls{}, 0, 0, 0) }
			straight(5)
			stops := e.plan().Stops
			e.goTo(stops[int(seed)%len(stops)].Rocks[0])
			start := f.t
			f.fly(1.2, 150, controls{}, 15, 0, 0)
			straight(3.5)
			f.fly(1.2, 150, controls{}, 0, 15, 0)
			straight(3.5)
			if g := e.guidance(); !g.HasTurn {
				unknown++
				continue
			}
			for f.t.Sub(start) < 2*time.Minute {
				g := e.guidance()
				if g.HasTurn && g.Angle < offAngle {
					break
				} else if !g.HasTurn {
					straight(1)
					continue
				}
				k := 25 / math.Max(25, math.Hypot(g.Right, g.Up))
				f.fly(1, 150, controls{}, g.Right*k, g.Up*k, 0)
				straight(1.5)
			}
			took = append(took, f.t.Sub(start).Seconds())
		}
		slices.Sort(took)
		t.Logf("mouse %d: side unknown after two turns in %d of 200; half on the course within %.0f s, nine of ten within %.0f s", mouse, unknown, took[len(took)/2], took[len(took)*9/10])
		if unknown > 20 || took[len(took)*9/10] > 45 {
			t.Fail()
		}
	}
}
