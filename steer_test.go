package main

import (
	"math"
	"testing"
	"time"
)

// Nobody chose anything: wherever the ship flies, nothing leads.
func TestNothingLeadsByItself(t *testing.T) {
	e, c, sounds := testEngine(t)
	stops := e.plan().Stops
	pos := stops[1].Pos.add(vec3{0, 0, 9000})
	for range 200 {
		pos = pos.add(stops[1].Pos.sub(pos).unit().scale(60))
		c.step(e, pos, "NyxStar")
		v := e.overlay()
		if e.guiding || v.Guide.Active || v.Aim >= 0 || v.Plan.Way != 0 {
			t.Fatalf("%+v", v.Guide)
		}
	}
	if len(*sounds) != 0 {
		t.Fatal(*sounds)
	}
}

func TestRoute(t *testing.T) {
	e, c, _ := testEngine(t)
	pos := e.plan().Stops[6].Pos.add(vec3{3000, 0, 5000})
	c.step(e, pos, "NyxStar")
	near := math.Inf(1)
	for _, s := range e.plan().Stops {
		near = math.Min(near, s.Pos.distance(pos))
	}
	if err := e.run(command{Do: "toggle"}); err != nil || !e.routing() || e.byHand() {
		t.Fatal(err)
	}
	if g := e.guidance(); math.Abs(g.Distance-near) > 1 {
		t.Fatalf("not to the nearest: %.0f, %.0f", g.Distance, near)
	}
	n := len(e.plan().Stops)
	order := append([]stop(nil), e.plan().Stops...)
	for i, s := range order {
		p := e.plan()
		if p.Way != n-i || p.Target != 0 || p.Stops[0].Pos != s.Pos || len(p.Stops) != n {
			t.Fatalf("%d: %d left, target %d", i, p.Way, p.Target)
		}
		switch i {
		case 3: // over it, and gone
			e.fixes = nil
			c.step(e, s.Pos.add(vec3{100, 0, 0}), "NyxStar")
			if err := e.run(command{Do: "mined"}); err != nil {
				t.Fatal(err)
			}
			for j := range e.plan().Stops {
				if e.plan().Stops[j].Pos == s.Pos {
					t.Fatal("still there")
				}
			}
			if e.plan().Way != n-i-1 {
				t.Fatal(e.plan().Way)
			}
			return
		case 1:
			e.leaf(1)
		default:
			e.fixes = nil
			c.step(e, s.Pos.add(vec3{100, 0, 0}), "NyxStar")
			c.step(e, s.Pos.add(vec3{500, 0, 0}), "NyxStar")
			if e.plan().Stops[0].Pos != s.Pos {
				t.Fatal("left too early")
			}
			for d := 500.0; d < arriveMeters+1500; d += 200 {
				c.step(e, s.Pos.add(vec3{d, 0, 0}), "NyxStar")
			}
		}
	}
}

func TestRouteEnds(t *testing.T) {
	e, c, _ := testEngine(t)
	c.step(e, e.plan().Stops[2].Pos.add(vec3{0, 0, 5000}), "NyxStar")
	e.run(command{Do: "start"})
	for range e.plan().Stops {
		if !e.routing() {
			t.Fatal("too short")
		}
		e.leaf(1)
	}
	if e.guiding {
		t.Fatal("past its end")
	}
	e.run(command{Do: "start"})
	id := e.plan().Stops[7].Rocks[0]
	if e.run(command{Do: "go", ID: id}); e.routing() || !e.byHand() || e.target != id || e.plan().Way != 0 {
		t.Fatal("a chosen deposit ends the route")
	}
	if e.run(command{Do: "toggle"}); e.guiding {
		t.Fatal("the key drops the choice")
	}
}

func TestScaleRestsWhileLooking(t *testing.T) {
	for _, presses := range []int{0, 2, 14} {
		e, c, _ := testEngine(t)
		pos := e.plan().Stops[4].Pos.add(vec3{-9000, 6000, 3000})
		c.step(e, pos, "NyxStar")
		for range presses {
			e.leaf(1)
		}
		low, high := math.Inf(1), 0.0
		for i := range 900 {
			s, k := math.Sincos(float64(i) / 60)
			b := levelBasis(vec3{s, k, 1.5 * math.Sin(float64(i)/45)})
			c.t = c.t.Add(50 * time.Millisecond)
			e.posAt, e.view, e.viewAt = c.t, &b, c.t
			v := e.overlay()
			if i > 300 {
				low, high = math.Min(low, v.Radius), math.Max(high, v.Radius)
			}
			if i%60 == 0 {
				drawMap(v, 1)
			}
		}
		if high/low > 1.001 {
			t.Fatalf("%d: %.0f to %.0f", presses, low, high)
		}
	}
}

// At a deposit already: the route starts with the next one.
func TestRouteFromADeposit(t *testing.T) {
	e, c, _ := testEngine(t)
	at := e.plan().Stops[4]
	c.step(e, at.Pos.add(vec3{100, 0, 0}), "NyxStar")
	n := len(e.plan().Stops)
	e.startRoute()
	if p := e.plan(); !e.routing() || p.Way != n-1 || contains(p.Stops[0].Rocks, at.Rocks[0]) {
		t.Fatalf("%d of %d left, to %q", p.Way, n, p.Stops[0].Title)
	}
}

func TestListFollowsTheChosen(t *testing.T) {
	for _, c := range [][6]int{ // count, chosen, fit; from, to, below
		{5, 4, 8, 0, 5, 0}, {20, -1, 8, 0, 7, 13}, {20, 6, 8, 0, 7, 13}, {20, 7, 8, 1, 8, 12},
		{20, 17, 8, 11, 18, 2}, {20, 18, 8, 12, 20, 0}, {20, 19, 8, 12, 20, 0}, {9, 8, 8, 1, 9, 0},
	} {
		if from, to, below := listRows(c[0], c[1], c[2]); [3]int{from, to, below} != [3]int{c[3], c[4], c[5]} {
			t.Errorf("%v: %d %d %d", c, from, to, below)
		}
	}
}
