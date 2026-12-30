package main

import (
	"testing"
	"time"
)

func TestAnyThreeTellRocksApart(t *testing.T) {
	e, _, _ := testEngine(t)
	rocks, most := e.current().Rocks, 0
	for i, a := range rocks {
		for _, b := range rocks[:i] {
			if !sameMineral(a.Name, b.Name) {
				continue
			}
			same, known := alike(a.scan(), b.scan())
			most = max(most, same)
			if sameRock(a, b.scan(), a.Pos, 0, nil) {
				t.Errorf("%s %s and %s %s: %d of %d", a.Tag, a.Name, b.Tag, b.Name, same, known)
			}
		}
	}
	t.Logf("%d rocks, at most %d in common", len(rocks), most)
}

func TestAnyThreeAreTheSameRock(t *testing.T) {
	at := func(change func(s *scanResult)) scanResult {
		s := bexalite
		s.Parts = append([]part(nil), bexalite.Parts...)
		change(&s)
		return s
	}
	r := &rock{Name: bexalite.Name, Mass: bexalite.Mass, Resistance: bexalite.Resistance, Instability: bexalite.Instability, SCU: bexalite.SCU, Parts: bexalite.Parts}
	for name, c := range map[string]struct {
		s    scanResult
		same bool
	}{
		"two shares and the mass":        {at(func(s *scanResult) { s.Resistance, s.Instability, s.SCU, s.Parts = 1, 1, -1, s.Parts[:2] }), true},
		"the laser on, SCU misread":      {at(func(s *scanResult) { s.Resistance, s.Instability, s.SCU, s.Parts = 1, 1, 1, s.Parts[:2] }), true},
		"a share, mass and resistance":   {at(func(s *scanResult) { s.Instability, s.SCU, s.Parts = 1, 1, s.Parts[1:2] }), true},
		"mass, instability and SCU":      {at(func(s *scanResult) { s.Resistance, s.Parts = 1, nil }), true},
		"another resistance":             {at(func(s *scanResult) { s.Resistance = 47 }), true},
		"cut off mass, no shares":        {at(func(s *scanResult) { s.Mass, s.Parts = 42, nil }), true},
		"only two":                       {at(func(s *scanResult) { s.Resistance, s.Instability, s.Parts = 1, 1, nil }), false},
		"another ore, all numbers equal": {at(func(s *scanResult) { s.Name = "GOLD (ORE)" }), false},
	} {
		if got := sameRock(r, c.s, vec3{}, 10, nil); got != c.same {
			same, known := alike(r.scan(), c.s)
			t.Errorf("%s: %v, %d of %d", name, got, same, known)
		}
	}
}

// A rock is looked for on its own map only: the same place and shard.
func TestKnownRocksOfThisMapOnly(t *testing.T) {
	scan := func(e *engine, c *testClock, at vec3) {
		for range 6 {
			c.step(e, at, "NyxStar")
			e.takeScan(bexalite, nil, &at, false, nil, c.t)
		}
		for range 40 { // looks away
			c.step(e, at, "NyxStar")
			e.overlay()
		}
		c.t = c.t.Add(time.Minute)
	}
	e, c, sounds := testEngine(t)
	m := e.current()
	n := len(m.Rocks)
	scan(e, c, beltOrigin)
	if len(*sounds) != 1 || (*sounds)[0] != "saved" || m.Rocks[n].Pending {
		t.Fatalf("a short look: %q", *sounds)
	}
	there := beltOrigin.add(vec3{1350}) // recorded far off: the place is corrected
	scan(e, c, there)
	if len(m.Rocks) != n+1 || m.Rocks[n].Pos.distance(there) > 200 || (*sounds)[len(*sounds)-1] != "known" {
		t.Fatalf("%d rocks, %v", len(m.Rocks)-n, *sounds)
	}
	e.setShard("another_shard")
	scan(e, c, there)
	if len(m.Rocks) != n+1 || e.current() == m || len(e.current().Rocks) != 1 {
		t.Fatalf("the other shard: %d and %d rocks", len(m.Rocks)-n, len(e.current().Rocks))
	}
}

func TestTwoRocksOfIce(t *testing.T) {
	const ice = "RAW ICE"
	rock := func(mass, scu, first float64, quality int, second, rest float64) scanResult {
		return scanResult{Name: ice, Mass: mass, SCU: scu, Parts: []part{{first, ice, quality, false}, {second, ice, 322, false}, {rest, inert, 0, false}}}
	}
	twoRocks(t, rock(3476, 24.33, 15.06, 659, 55.03, 29.9), rock(3416, 23.91, 15.02, 659, 41.84, 43.13))
	twoRocks(t, rock(5220, 36.54, 15.43, 561, 65.56, 18.99), rock(5224, 36.57, 15.09, 659, 53.26, 31.64))
	// Without the shares the two numbers tell them apart as well.
	a, b := scanResult{Name: ice, Mass: 5220, SCU: 36.54}, scanResult{Name: ice, Mass: 5224, SCU: 36.57}
	if same, _ := alike(a, b); same != 0 {
		t.Fatal(same)
	}
	// So does the quality alone; a misread or unread one doesn't.
	for q, want := range map[int]int{659: 0, 551: 1, 56: 1, -1: 1} {
		x := scanResult{Name: ice, Mass: 5220, Parts: []part{{10, ice, 561, true}, {90, inert, 0, true}}}
		y := scanResult{Name: ice, Mass: 5224, Parts: []part{{10, ice, q, true}, {90, inert, 0, true}}}
		if same, _ := alike(x, y); same != want {
			t.Fatal(q, same)
		}
	}
	// One misread digit is still the same rock.
	b = a
	b.Mass = 5228
	if same, _ := alike(a, b); same != 2 {
		t.Fatal(same)
	}
}

func TestTooMuchToPutRight(t *testing.T) {
	const ore = "IRON (ORE)"
	a := scanResult{Name: ore, Mass: 20000, Resistance: 30, Instability: 200.5, SCU: 25.5, Parts: []part{{10.5, ore, 710, false}, {39.5, ore, 325, false}, {50, inert, 0, false}}}
	b := a
	b.Mass, b.SCU = 31000, 39.7
	b.Parts = []part{{10.5, ore, 710, false}, {29.5, ore, 325, false}, {60, inert, 0, false}}
	if same, _ := alike(a, b); same < enoughAlike { // three to put right, five stay
		t.Fatal(same)
	}
	b.Resistance, b.Parts[0].Quality, b.Parts[1].Quality = 44, 561, 0
	if same, known := alike(a, b); same != 0 || known < enoughAlike {
		t.Fatal(same, known)
	}
	b.Mass, b.Resistance, b.SCU = -1, -1, -1 // not read: nothing against it
	if doubtful(a, b) {
		t.Fatal("doubted for what was not read")
	}
}

func twoRocks(t *testing.T, a, b scanResult) {
	t.Helper()
	if same, known := alike(a, b); same != 0 || known != 4 {
		t.Fatal(same, known)
	}
	e, c, _ := testEngine(t)
	at := beltOrigin.add(vec3{0, 60000, 0})
	n := len(e.db.Maps[0].Rocks)
	for i, s := range []scanResult{a, b, a, b} {
		for k := range 6 {
			scanFrom(e, c, s, at.add(vec3{float64(i%2) * 250, 150, 0}), at.add(vec3{float64(k), 0, 0}))
		}
	}
	rocks := e.current().Rocks
	if e.mapID != e.db.Maps[0].ID {
		n = 0
	}
	if len(rocks) != n+2 {
		t.Fatalf("%d rocks", len(rocks)-n)
	}
	for i, s := range []scanResult{a, b} {
		if r := rocks[n+i]; r.Mass != s.Mass || r.SCU != s.SCU || r.Parts[1].Percent != s.Parts[1].Percent {
			t.Fatalf("%+v", r.scan())
		}
	}
}

func TestAnotherPlaceIsAnotherRock(t *testing.T) {
	const ore = "IRON (ORE)"
	a := scanResult{Name: ore, Mass: 20000, Resistance: 30, Instability: 200.5, SCU: -1, Parts: []part{{10.5, ore, 710, false}, {39.5, ore, 325, false}, {50, inert, 0, false}}}
	b := a
	b.Mass = 31000
	misread, laser := a, a
	misread.Mass = 20800
	laser.Resistance, laser.Instability = 21, 220.55
	if same, _ := alike(a, b); same < enoughAlike {
		t.Fatal(same)
	}
	if same, _ := alike(a, laser); same < enoughAlike {
		t.Fatal(same)
	}
	for _, views := range []bool{true, false} {
		e, c, _ := testEngine(t)
		at := beltOrigin.add(vec3{0, 60000, 0})
		look := func(s scanResult, angles vec3, distance float64) {
			for range 6 {
				c.step(e, at, "NyxStar")
				e.view = nil
				if v := camBasis(angles); views {
					e.view, e.viewAt = &v, c.t
				}
				m := marker{Distance: distance, Error: 0.05}
				e.takeScan(s, &m, &at, true, nil, c.t)
			}
		}
		first, second := vec3{-128, -31, 36}, vec3{-146, -41, 49}
		look(a, first, 363.8)
		look(misread, vec3{-125, -29, 34}, 366) // its edge
		n := len(e.current().Rocks)
		look(laser, first, 363.8)
		if len(e.current().Rocks) != n {
			t.Fatal("one rock recorded twice")
		}
		look(b, second, 236.5)
		look(a, first, 363.8)
		look(b, second, 236.5)
		if got := len(e.current().Rocks) - n; views && got != 1 || !views && got != 0 {
			t.Fatal(views, got)
		}
	}
}

func TestSameRockOnlyNearby(t *testing.T) {
	for away, more := range map[float64]int{1400: 0, 1700: 1} {
		e, c, _ := testEngine(t)
		at := beltOrigin.add(vec3{0, 60000, 0})
		scan := func(ship vec3) {
			for k := range 6 {
				ship := ship.add(vec3{0, 0, float64(k)})
				scanFrom(e, c, bexalite, ship.add(vec3{100, 0, 0}), ship)
			}
		}
		scan(at)
		n := len(e.current().Rocks)
		c.t = c.t.Add(time.Minute)
		scan(at.add(vec3{100 + away, 0, 0}))
		if got := len(e.current().Rocks) - n; got != more {
			t.Fatalf("%.0f m: %d more", away, got)
		}
	}
}
