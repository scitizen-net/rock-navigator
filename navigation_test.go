package main

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
)

var beltOrigin = vec3{5432367260.9, 14321132997.4, 20430.5}

func distances(rock vec3, from ...vec3) []sample {
	var out []sample
	for _, p := range from {
		out = append(out, sample{From: p, Distance: math.Round(rock.distance(p)*10) / 10, Error: 0.05})
	}
	return out
}

func TestLocateFromDistances(t *testing.T) {
	rock := beltOrigin.add(vec3{300, -150, 80})
	// Standing still: somewhere on the sphere around the ship.
	p, e := locate(distances(rock, beltOrigin))
	if p.distance(rock) > e+1 || e > 400 {
		t.Fatalf("still: off %.0f, error %.0f", p.distance(rock), e)
	}
	// Flying straight at the rock settles it along the line.
	to := rock.sub(beltOrigin).unit()
	var line []vec3
	for i := range 8 {
		line = append(line, beltOrigin.add(to.scale(float64(i)*25)))
	}
	p, e = locate(distances(rock, line...))
	if p.distance(rock) > 10 || e > 40 {
		t.Fatalf("approach: off %.1f, error %.1f", p.distance(rock), e)
	}
	// Moving in all directions gives the place itself.
	p, e = locate(distances(rock, beltOrigin, beltOrigin.add(vec3{60, 0, 0}), beltOrigin.add(vec3{0, 60, 0}), beltOrigin.add(vec3{0, 0, 60}), beltOrigin.add(vec3{40, 40, 30})))
	if p.distance(rock) > 6 || e > 25 {
		t.Fatalf("three axes: off %.1f, error %.1f", p.distance(rock), e)
	}
	// With the view direction one look is enough.
	s := distances(rock, beltOrigin)
	s[0].Dir = &to
	if p, e = locate(s); p.distance(rock) > 1 || e > 10 {
		t.Fatalf("view: off %.1f, error %.1f", p.distance(rock), e)
	}
}

// The reported error has to cover the real one in random situations.
func TestLocateErrorIsHonest(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	at := func(k float64) vec3 {
		return beltOrigin.add(vec3{r.NormFloat64() * k, r.NormFloat64() * k, r.NormFloat64() * k})
	}
	bad := 0
	for range 2000 {
		rock := at(250)
		var from []vec3
		k := math.Pow(10, r.Float64()*3)
		for range 1 + r.Intn(8) {
			from = append(from, at(k))
		}
		if p, e := locate(distances(rock, from...)); p.distance(rock) > e*1.5+2 {
			bad++
		}
	}
	if bad > 20 {
		t.Fatalf("%d of 2000 answers were worse than promised", bad)
	}
}

func TestGroups(t *testing.T) {
	at := func(id int, x float64) spot { return spot{id: id, pos: beltOrigin.add(vec3{x, 0, 0})} }
	g := groupSpots([]spot{at(1, 0), at(2, 1000), at(3, 5000), at(4, 6600), at(5, 1400)}, 1500)
	if len(g) != 3 || len(g[0].Rocks) != 3 || math.Abs(g[0].Pos[0]-beltOrigin[0]-800) > 0.01 {
		t.Fatalf("%+v", g)
	}
	// A chain of rocks 1 km apart must not become one 9 km long stop.
	var chain []spot
	for i := range 10 {
		chain = append(chain, at(i, float64(i)*1000))
	}
	for _, c := range groupSpots(chain, 1500) {
		if len(c.Rocks) > 2 {
			t.Fatalf("chain merged: %+v", c)
		}
	}
}

func TestRouteGoesToTheNearest(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for n := range 30 {
		pts := make([]vec3, n)
		for i := range pts {
			pts[i] = vec3{r.Float64() * 3e5, r.Float64() * 3e5, r.Float64() * 2e4}
		}
		at := vec3{r.Float64() * 3e5, 0, 0}
		start := at
		left := map[int]bool{}
		for i := range pts {
			left[i] = true
		}
		order := nearestOrder(pts, &start)
		for _, i := range order {
			for j := range left {
				if pts[j].distance(at) < pts[i].distance(at) {
					t.Fatalf("%d is nearer than %d", j, i)
				}
			}
			at = pts[i]
			delete(left, i)
		}
		if len(left) != 0 || len(nearestOrder(pts, nil)) != n {
			t.Fatal(order)
		}
	}
}

func TestRouteLeavesNothingBehind(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for n := 2; n < 40; n++ {
		pts := make([]vec3, n)
		for i := range pts {
			pts[i] = vec3{r.Float64() * 3e5, r.Float64() * 2e4, 0}
		}
		length := func(at vec3, order []int) (sum float64) {
			seen := map[int]bool{}
			for _, i := range order {
				sum += at.distance(pts[i])
				at = pts[i]
				seen[i] = true
			}
			if len(seen) != n || len(order) != n {
				t.Fatal(order)
			}
			return
		}
		start := vec3{r.Float64() * 1e5, 0, 0}
		near, tidy := nearestOrder(pts, &start), routeOrder(pts, &start, -1)
		if near[0] != tidy[0] || length(start, tidy) > length(start, near) || routeOrder(pts, &start, n-1)[0] != n-1 {
			t.Fatal(n, near, tidy)
		}
		length(start, routeOrder(pts, nil, -1))
	}
	// A player's map: the leftmost was skipped and left for the end.
	row := []vec3{{84e3}, {178e3}, {234e3}, {284e3}, {346e3}, {453e3}, {666e3}}
	if got := routeOrder(row, &vec3{170e3}, -1); fmt.Sprint(got) != "[1 0 2 3 4 5 6]" {
		t.Fatal(got)
	}
}

func TestCube(t *testing.T) {
	c, _ := boundingCube([]vec3{{0, 0, 0}, {10000, 4000, 2000}}, 0.15)
	if c.Min != (vec3{-750, -300, -150}) || c.Max != (vec3{10750, 4300, 2150}) {
		t.Fatalf("%+v", c)
	}
}

func TestCamBasis(t *testing.T) {
	if f := camBasis(vec3{90, 0, 0}).Forward; f.distance(vec3{0, 0, 1}) > 1e-9 {
		t.Fatal(f)
	}
	if f := camBasis(vec3{0, 0, 90}).Forward; f.distance(vec3{-1, 0, 0}) > 1e-9 {
		t.Fatal(f)
	}
	b := levelBasis(vec3{0, 1, 0})
	if r, u := b.offset(vec3{1, 1, 0}); math.Abs(r-45) > 1e-9 || math.Abs(u) > 1e-9 {
		t.Fatal(r, u)
	}
}

func TestRouteStartsAtTheShip(t *testing.T) {
	e, c, _ := testEngine(t)
	from, far := e.plan().Stops[2].Pos.add(vec3{0, 0, 6000}), e.plan().Stops[9]
	way := far.Pos.sub(from)
	for d := 0.0; d < way.length()-3000; d += 100 {
		c.step(e, from.add(way.unit().scale(d)), "NyxStar")
		p := e.plan()
		if e.guiding && !e.toBase {
			if p.Target != 0 || !contains(p.Stops[0].Rocks, e.target) {
				t.Fatalf("target %d of %d", p.Target, e.target)
			}
			continue
		}
		for _, s := range p.Stops {
			if s.Pos.distance(e.pos)*1.1+1500 < p.Stops[0].Pos.distance(e.pos) { // planned up to 500 m ago
				t.Fatalf("at %.0f %s is nearer than the first", d, s.Title)
			}
		}
	}
	e.goTo(far.Rocks[0])
	if p := e.plan(); p.Target != 0 || !contains(p.Stops[0].Rocks, far.Rocks[0]) {
		t.Fatal("chosen by hand, it comes first")
	}
	// The key goes on through all deposits, not to and fro between two.
	seen := map[string]bool{}
	for range e.plan().Stops {
		e.leaf(1)
		seen[fmt.Sprint(e.target)] = true
	}
	if len(seen) != len(e.plan().Stops) {
		t.Fatalf("%d of %d", len(seen), len(e.plan().Stops))
	}
}

func TestFirstStopIsSteady(t *testing.T) {
	e, c, _ := testEngine(t)
	a, b := e.plan().Stops[1].Pos, e.plan().Stops[2].Pos
	middle, way := a.add(b).scale(0.5), b.sub(a).unit()
	changes, last := 0, -1
	for i := range 200 {
		c.step(e, middle.add(way.scale(280*float64(i%2*2-1))), "NyxStar")
		e.stopRoute()
		if first := e.plan().Stops[0].Rocks[0]; first != last {
			last = first
			changes++
		}
	}
	if changes > 2 {
		t.Fatalf("%d changes", changes)
	}
}
