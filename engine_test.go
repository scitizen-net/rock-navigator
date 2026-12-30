package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type testClock struct{ t time.Time }

func testEngine(t *testing.T) (*engine, *testClock, *[]string) {
	t.Helper()
	e := nyxEngine(t, t.TempDir())
	c := &testClock{time.Date(2026, 12, 27, 7, 0, 0, 0, time.UTC)}
	var sounds []string
	e.now = func() time.Time { return c.t }
	e.setShard(nyxShard)
	e.sound = func(s string) { sounds = append(sounds, s) }
	return e, c, &sounds
}

func (c *testClock) step(e *engine, p vec3, place string) {
	c.t = c.t.Add(250 * time.Millisecond)
	e.takeReading(debugReading{OK: true, Verified: true, Pos: p, Place: place, Zone: "belt"}, c.t)
}

var bexalite = scanResult{Name: "BEXALITE (RAW)", Mass: 42220, Resistance: 55, Instability: 585.59, SCU: 51.47,
	Parts: []part{{6.89, "BEXALITE (RAW)", 875, false}, {56.34, "BEXALITE (RAW)", 302, false}, {4.98, "GOLD (ORE)", 553, false}, {2.80, "BORASE (ORE)", 584, false}, {28.97, "INERT MATERIALS", 0, false}}}

func scanFrom(e *engine, c *testClock, s scanResult, rockPos, ship vec3) {
	c.step(e, ship, "NyxStar")
	m := marker{Distance: math.Round(rockPos.distance(ship)*10) / 10, Error: 0.05}
	e.takeScan(s, &m, &ship, true, nil, c.t)
}

func TestStartsWithNyxPoints(t *testing.T) {
	e, _, _ := testEngine(t)
	m := e.current()
	if m == nil || len(m.Rocks) != 30 || m.System != "Nyx" {
		t.Fatalf("%+v", m)
	}
	p := e.plan()
	if len(p.Stops) != 15 {
		t.Fatalf("%d stops", len(p.Stops))
	}
	// The way must stay as short as it was found once.
	pts := make([]vec3, 15)
	for i, s := range p.Stops {
		pts[i] = s.Pos
	}
	length := 0.0
	for i := 1; i < len(pts); i++ {
		length += pts[i].distance(pts[i-1])
	}
	t.Logf("route %.2f km", length/1000)
	if length > 289480 {
		t.Fatalf("route %.0f m is longer than the manual one", length)
	}
}

func TestScanOneRockOnce(t *testing.T) {
	e, c, sounds := testEngine(t)
	ship := beltOrigin
	rockPos := ship.add(vec3{150, 140, 60})
	to := rockPos.sub(ship).unit()
	for i := range 20 {
		s := bexalite
		if i%5 == 2 {
			s.Mass = 42228 // a misread zero now and then
		}
		if i%4 == 1 {
			s.Resistance = -1
		}
		scanFrom(e, c, s, rockPos, ship.add(to.scale(float64(i)*8)))
	}
	m := e.current()
	if len(m.Rocks) != 31 {
		t.Fatalf("%d rocks", len(m.Rocks))
	}
	r := m.Rocks[30]
	if r.Mass != 42220 || r.Resistance != 55 || len(r.Parts) != 5 || r.Pos.distance(rockPos) > r.Err+1 || r.Err > 60 || r.Shard != nyxShard {
		t.Fatalf("%+v off %.1f", r, r.Pos.distance(rockPos))
	}
	// Another rock nearby, then back to the first one half an hour later.
	other := bexalite
	other.Resistance, other.Instability, other.SCU = 12, 71.4, 8.9
	other.Mass, other.Parts = 9120, []part{{12.5, "GOLD (ORE)", 600, false}, {87.5, "INERT MATERIALS", 0, false}}
	for i := range 8 {
		scanFrom(e, c, other, ship.add(vec3{0, 300, 0}), ship.add(vec3{float64(i) * 7, 0, 0}))
	}
	c.t = c.t.Add(30 * time.Minute)
	for i := range 8 {
		again := bexalite
		again.Resistance = 47 // another module is on
		scanFrom(e, c, again, rockPos, ship.add(vec3{0, float64(i) * 7, 0}))
	}
	if len(m.Rocks) != 32 {
		t.Fatalf("%d rocks after coming back", len(m.Rocks))
	}
	if got := (*sounds)[len(*sounds)-1]; got != "known" {
		t.Fatal(*sounds)
	}
}

func TestEachPlaceHasItsMap(t *testing.T) {
	e, c, _ := testEngine(t)
	nyx := e.mapID
	c.step(e, beltOrigin, "NyxStar")
	if e.mapID != nyx {
		t.Fatal("the ship is near the Nyx points")
	}
	far := beltOrigin.add(vec3{4e6, 0, 0}) // jumped to another part of the belt
	c.step(e, far, "NyxStar")
	if e.current() != nil {
		t.Fatal("no map here yet")
	}
	for i := range 6 {
		scanFrom(e, c, bexalite, far.add(vec3{200, 0, 0}), far.add(vec3{float64(i) * 6, 0, 0}))
	}
	second := e.mapID
	if second == nyx || len(e.current().Rocks) != 1 || len(e.db.Maps) != 2 {
		t.Fatal("a new place needs a new map")
	}
	c.step(e, beltOrigin, "NyxStar")
	if e.mapID != nyx {
		t.Fatal("coming back opens the old map")
	}
	c.step(e, beltOrigin, "Stanton1a")
	if e.mapID != nyx {
		t.Fatal("the same place is the same map")
	}
}

func TestGuidance(t *testing.T) {
	e, c, sounds := testEngine(t)
	start := e.plan().Stops[0].Pos.add(vec3{-20000, 0, 0})
	c.step(e, start, "NyxStar")
	e.startRoute()
	target, _, _ := e.targetPoint()
	dir := target.sub(start).unit()
	ship := start
	fly := func(d vec3, n int) {
		for range n {
			ship = ship.add(d.scale(50))
			c.step(e, ship, "NyxStar")
		}
	}
	fly(dir, 20)
	if g := e.guidance(); g.Level != levelGood || g.Miss > 5 || !g.Moving || math.Abs(g.Speed-200) > 1 {
		t.Fatalf("straight: %+v", g)
	}
	fly(levelBasis(dir).Right, 30)
	if g := e.guidance(); g.Level != levelWrong || g.HasTurn {
		t.Fatalf("sideways: %+v", g)
	}
	fly(dir.scale(-1), 30)
	if g := e.guidance(); !g.Away || g.Level != levelWrong {
		t.Fatalf("back: %+v", g)
	}
	ship = target.add(dir.scale(-900))
	e.fixes = nil
	fly(dir, 15)
	if g := e.guidance(); !g.Arrived {
		t.Fatalf("arrival: %+v", g)
	}
	fly(dir, 60)
	if !e.routing() || e.leg != 1 || contains(e.route[0], e.target) {
		t.Fatal("been there and left: the next one")
	}
	t.Log(*sounds)
	has := map[string]bool{}
	for _, s := range *sounds {
		has[s] = true
	}
	if !has["wrong"] || !has["arrived"] {
		t.Fatal(*sounds)
	}
}

func TestBase(t *testing.T) {
	e, c, _ := testEngine(t)
	do := func(c command, ok bool) {
		t.Helper()
		if err := e.run(c); (err == nil) != ok {
			t.Fatalf("%+v: %v", c, err)
		}
	}
	fly := func(p vec3) {
		c.t = c.t.Add(time.Hour)
		for range 5 {
			c.step(e, p, "NyxStar")
		}
	}
	do(command{Do: "base"}, false) // where is the ship?
	nyx := e.current()
	ship := nyx.Rocks[0].Pos
	fly(ship)
	do(command{Do: "base"}, true)
	if b := e.base(); b == nil || b.Pos != ship || b.Name != "" || b.title() != unnamed {
		t.Fatalf("%+v", b)
	}
	do(command{Do: "base_rename", Name: " Мой дом "}, true)
	do(command{Do: "base_rename", Name: " "}, false)
	v := e.db.Settings
	v.BaseName = "" // the settings on the page don't know it
	do(command{Do: "settings", Values: &v}, true)
	at := ship.add(vec3{8000, 2000, 0})
	fly(at)
	do(command{Do: "base"}, true)
	if b := e.base(); b.Pos.distance(at) > 1 || b.Name != "Мой дом" {
		t.Fatalf("%+v", b)
	}
	// Another place without rocks: a map and a base of its own.
	far := ship.add(vec3{5e9, 0, 0})
	fly(far)
	do(command{Do: "base"}, true)
	if b := e.base(); e.current() == nyx || b == nil || b.Pos.distance(far) > 1 || nyx.Base.Pos.distance(at) > 1 {
		t.Fatalf("%+v %+v", b, nyx.Base)
	}
	maps := len(e.db.Maps)
	fly(ship)
	if e.current() != nyx {
		t.Fatal("back on the first map")
	}
	fly(far)
	if len(e.db.Maps) != maps || e.base() == nil || e.base().Pos.distance(far) > 1 {
		t.Fatal("the map with nothing but a base is lost")
	}
	do(command{Do: "base_delete"}, true)
	do(command{Do: "base_delete"}, false)
	if nyx.Base == nil {
		t.Fatal("the wrong base is gone")
	}
}

func TestKeyIsPressedOnce(t *testing.T) {
	var k keyPress
	at := time.Now()
	for i, want := range []bool{true, false, true} { // 0, 100, 200 ms
		if k.first(keyBase, at.Add(time.Duration(i)*100*time.Millisecond)) != want {
			t.Fatal(i)
		}
	}
	if !k.first(keyOverlay, at) {
		t.Fatal("another key")
	}
}

func TestDatabaseSurvivesRestart(t *testing.T) {
	e, c, _ := testEngine(t)
	for i := range 6 {
		scanFrom(e, c, bexalite, beltOrigin.add(vec3{200, 0, 0}), beltOrigin.add(vec3{float64(i) * 6, 0, 0}))
	}
	e.save()
	again, err := newEngine(e.dir)
	if err != nil || len(again.current().Rocks) != 31 {
		t.Fatal(err)
	}
	path := filepath.Join(e.dir, "rocks.json")
	os.WriteFile(path, []byte("{broken"), 0600)
	if _, err = newEngine(e.dir); err == nil {
		t.Fatal("a damaged base must not be replaced silently")
	}
}

func TestUnverifiedJumpIsIgnored(t *testing.T) {
	e, c, _ := testEngine(t)
	c.step(e, beltOrigin, "NyxStar")
	c.t = c.t.Add(250 * time.Millisecond)
	if e.takeReading(debugReading{OK: true, Pos: beltOrigin.add(vec3{7e6, 0, 0})}, c.t) || e.pos != beltOrigin {
		t.Fatal("one misread digit moved the ship")
	}
}

// A quality that most frames miss is kept from the frame that has it.
func TestQualityFromAnyFrame(t *testing.T) {
	o := newObservation(time.Now())
	for i := 0; i < 5; i++ {
		s := scanResult{Mass: 42220, Resistance: 55, Instability: 5, SCU: 51, Parts: []part{{60, "GOLD (ORE)", -1, false}, {40, "INERT MATERIALS", 0, false}}}
		if i == 1 {
			s.Parts[0].Quality = 553
		}
		o.add(s)
	}
	if r, ok := o.result(); !ok || r.Parts[0].Quality != 553 {
		t.Fatalf("%v %+v", ok, r)
	}
}

func TestScanSaysWhenThePlaceIsUnsure(t *testing.T) {
	e, c, sounds := testEngine(t)
	rockPos := beltOrigin.add(vec3{180, 120, -40})
	for range 8 {
		scanFrom(e, c, bexalite, rockPos, beltOrigin)
	}
	m, i := e.db.find(e.lastScan)
	if m == nil || e.scanTold != toldScanning || len(*sounds) != 0 {
		t.Fatalf("still: told %d, %v", e.scanTold, *sounds)
	}
	drawGuide(e.overlay(), 1)
	to, moved := rockPos.sub(beltOrigin).unit(), 0.0
	for e.scanTold == toldScanning && moved < 200 {
		moved += 2
		scanFrom(e, c, bexalite, rockPos, beltOrigin.add(to.scale(moved)))
	}
	r := m.Rocks[i]
	t.Logf("settled after %.0f m: off %.0f m, says %.0f m", moved, r.Pos.distance(rockPos), r.Err)
	if e.scanTold != toldSaved || moved > 80 || r.Pos.distance(rockPos) > settledErr || (*sounds)[len(*sounds)-1] != "saved" || len(*sounds) != 1 {
		t.Fatalf("told %d after %.0f m, %v", e.scanTold, moved, *sounds)
	}
	c.t = c.t.Add(time.Minute)
	for range 8 {
		scanFrom(e, c, bexalite, rockPos, beltOrigin.add(to.scale(moved)))
	}
	if e.scanTold != toldKnown || (*sounds)[len(*sounds)-1] != "known" || len(*sounds) != 2 {
		t.Fatalf("again: told %d, %v", e.scanTold, *sounds)
	}
	if e.overlay().Scan == nil {
		t.Fatal("not shown")
	}
	for i := range 60 {
		if i == 30 {
			c.t = c.t.Add(10 * time.Second)
		}
		scanFrom(e, c, bexalite, rockPos, beltOrigin.add(to.scale(moved)))
		if v := e.overlay(); c.t.Sub(e.toldAt) > toldFor && (v.Scan != nil || v.Busy) {
			t.Fatalf("reading %d: shown again, busy %v", i, v.Busy)
		}
	}
	if len(*sounds) != 2 || c.t.Sub(e.toldAt) < 2*toldFor {
		t.Fatalf("%v, %v since", *sounds, c.t.Sub(e.toldAt))
	}
}
