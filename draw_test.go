package main

import (
	"cmp"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"slices"
	"testing"
)

// Set ROCK_PICTURES to a folder to look at the overlay.
func TestDrawOverlay(t *testing.T) {
	e, c, _ := testEngine(t)
	start := e.plan().Stops[0].Pos.add(vec3{-9000, -16000, 3000})
	c.step(e, start, "NyxStar")
	e.setBase(start.add(vec3{20000, 30000, 0}))
	e.startRoute()
	to, _, _ := e.targetPoint()
	for i, turn := range []float64{0, 0.12, 0.9} {
		dir := to.sub(start).unit().add(levelBasis(to.sub(start)).Right.scale(turn)).unit()
		ship := start
		e.fixes = nil
		for range 16 {
			ship = ship.add(dir.scale(45))
			c.step(e, ship, "NyxStar")
		}
		v := e.overlay()
		if i == 1 {
			v.Near = 0.5
		} else if i == 2 {
			v.Near = 1
		}
		if v.Guide.Level != i+1 {
			t.Fatalf("turn %.2f: level %d %+v", turn, v.Guide.Level, v.Guide)
		}
		m, g := drawMap(v, 1), drawGuide(v, 1)
		if m.Rect.Dx() != mapWidth || g.Rect.Dx() != guideWidth {
			t.Fatal("size")
		}
		if dir := os.Getenv("ROCK_PICTURES"); dir != "" {
			out := image.NewRGBA(image.Rect(0, 0, 1290, 780))
			draw.Draw(out, out.Rect, image.NewUniform(color.RGBA{10, 40, 52, 255}), image.Point{}, draw.Src)
			draw.Draw(out, m.Rect.Add(image.Pt(10, 10)), m, image.Point{}, draw.Over)
			draw.Draw(out, g.Rect.Add(image.Pt(715, 10)), g, image.Point{}, draw.Over)
			f, _ := os.Create(dir + "/overlay-" + string(rune('1'+i)) + ".png")
			png.Encode(f, out)
			f.Close()
		}
	}
}

func TestDrawEmpty(t *testing.T) {
	drawMap(overlayView{Plan: &plan{}}, 1)
	drawGuide(overlayView{Plan: &plan{}}, 1)
}

func TestQualityColors(t *testing.T) {
	names := map[color.NRGBA][]int{}
	for _, q := range []int{0, 1, 499, 500, 699, 700, 999, 1000} {
		names[qualityColor(q)] = append(names[qualityColor(q)], q)
	}
	if len(names) != 5 || len(names[qualityColor(1)]) != 2 || len(names[qualityColor(500)]) != 2 || len(names[qualityColor(700)]) != 2 {
		t.Fatal(names)
	}
}

func TestMapScale(t *testing.T) {
	e, c, _ := testEngine(t)
	p := e.plan().Stops
	from, to := p[5], p[6].Pos // a long leg
	way := to.sub(from.Pos)
	place := func(d float64) vec3 { return from.Pos.add(way.unit().scale(d)) }
	for range 40 {
		c.step(e, place(1500), "NyxStar")
		e.overlay()
	}
	if v := e.overlay(); v.Near != 1 || v.Radius != 5000 {
		t.Fatalf("beside: %.2f, %.0f", v.Near, v.Radius)
	}
	last := e.overlay().Radius
	settled := 0
	for d := 1500.0; d < way.length()-1500; d += 60 {
		c.step(e, place(d), "NyxStar")
		v := e.overlay()
		if v.Radius/last > 1.3 || last/v.Radius > 1.3 {
			t.Fatalf("jumps at %.0f: %.0f after %.0f", d, v.Radius, last)
		}
		if math.Abs(v.Radius/last-1) < 0.01 {
			settled++
		} else {
			settled = 0
		}
		last = v.Radius
		if e.beside || settled < 8 {
			continue
		}
		cam := shipCamera(*v.Pos, v.Radius, *v.Look, 331, 195)
		stops := slices.Clone(v.Plan.Stops)
		slices.SortFunc(stops, func(a, b stop) int { return cmp.Compare(a.Pos.distance(*v.Pos), b.Pos.distance(*v.Pos)) })
		for _, s := range stops[:2] {
			if !cam.holds(s.Pos, 10) || s.Pos.distance(*v.Pos) > v.Radius {
				t.Fatalf("at %.0f, radius %.0f: %q is off the map", d, v.Radius, s.Title)
			}
		}
	}
	// The one just left stays the first while it is the nearest.
	c.step(e, place(2600), "NyxStar")
	e.stopRoute()
	v := e.overlay()
	if s := v.Plan.Stops[0]; !contains(s.Rocks, from.Rocks[0]) {
		t.Fatalf("%+v is the first", s)
	}
	if dir := os.Getenv("ROCK_PICTURES"); dir != "" {
		for range 40 {
			c.step(e, place(2600), "NyxStar")
			v = e.overlay()
		}
		m := drawMap(v, 2)
		out := image.NewRGBA(m.Rect)
		draw.Draw(out, out.Rect, image.NewUniform(color.RGBA{10, 40, 52, 255}), image.Point{}, draw.Src)
		draw.Draw(out, m.Rect, m, image.Point{}, draw.Over)
		f, _ := os.Create(dir + "/left.png")
		png.Encode(f, out)
		f.Close()
	}
}

func TestMapKeepsStill(t *testing.T) {
	e, c, _ := testEngine(t)
	pos := e.plan().Stops[0].Pos.add(vec3{-9000, -16000, 3000})
	first := *e.turnMap()
	for i, dir := range []vec3{{0.3, 0.8, 0.5}, {-1, 0, 0}, {0, 0, 1}, {0.2, -0.7, 0}, {}} {
		for range 40 {
			pos = pos.add(dir.scale(40))
			c.step(e, pos, "NyxStar")
			e.overlay()
		}
		v := e.overlay()
		if *v.Look != first || (v.Course != nil) != (dir != vec3{}) || v.Course != nil && angle(*v.Course, dir) > 1 {
			t.Fatalf("%d: %+v, course %v", i, *v.Look, v.Course)
		}
	}
}

func TestMapTurnsToTheChosenOne(t *testing.T) {
	e, c, _ := testEngine(t)
	pos := e.plan().Stops[0].Pos.add(vec3{-9000, -16000, 3000})
	c.step(e, pos, "NyxStar")
	for range 6 {
		e.leaf(1)
		for range 16 {
			c.step(e, pos, "NyxStar")
			e.overlay()
		}
		v := e.overlay()
		to := v.Plan.Stops[v.Aim].Pos.sub(pos)
		if !v.Only || angle(v.Look.Forward, vec3{to[0], to[1], 0}) > 1 {
			t.Fatalf("%.1f degrees aside", angle(v.Look.Forward, vec3{to[0], to[1], 0}))
		}
		for range 40 {
			c.step(e, pos, "NyxStar")
			v = e.overlay()
		}
		if cam := shipCamera(pos, v.Radius, *v.Look, 330, 195); !cam.holds(to.add(pos), 0) {
			t.Fatal("not on the map")
		}
		before := e.heading
		c.step(e, to.add(pos).add(vec3{100, 900, 50}), "NyxStar")
		e.overlay()
		c.step(e, to.add(pos).add(vec3{-900, -100, -50}), "NyxStar")
		e.overlay()
		if e.heading != before {
			t.Fatal("it turns beside the deposit")
		}
		e.fixes = nil
		c.step(e, pos, "NyxStar")
	}
}

// Set ROCK_PICTURES to look at the map with a chosen deposit.
func TestDrawChosen(t *testing.T) {
	e, c, _ := testEngine(t)
	pos := e.plan().Stops[4].Pos.add(vec3{-9000, 6000, 3000})
	c.step(e, pos, "NyxStar")
	for range len(e.plan().Stops) - 3 {
		e.leaf(1)
	}
	dir := e.guidance().Pos.sub(pos).unit()
	dir = dir.add(levelBasis(dir).Right.scale(0.5)).unit()
	for i := range 60 {
		pos = pos.add(dir.scale(40))
		c.step(e, pos, "NyxStar")
		if i == 50 {
			b := levelBasis(dir)
			e.turned.up, e.turned.upAt = b.Up, c.t
		}
		e.overlay()
	}
	v := e.overlay()
	if !v.Guide.HasTurn || v.Guide.Right > -10 {
		t.Fatalf("%+v", v.Guide)
	}
	m := drawMap(v, 1.13)
	if dir := os.Getenv("ROCK_PICTURES"); dir != "" {
		out := image.NewRGBA(m.Rect)
		draw.Draw(out, out.Rect, image.NewUniform(color.RGBA{10, 40, 52, 255}), image.Point{}, draw.Src)
		draw.Draw(out, out.Rect, m, image.Point{}, draw.Over)
		f, _ := os.Create(dir + "/chosen.png")
		png.Encode(f, out)
		f.Close()
	}
}

func TestLeafing(t *testing.T) {
	e, c, _ := testEngine(t)
	pos := e.plan().Stops[4].Pos.add(vec3{-9000, 6000, 3000})
	c.step(e, pos, "NyxStar")
	n := len(e.plan().Stops)
	far, seen := 0.0, map[int]bool{}
	for range n {
		e.leaf(1)
		v := e.overlay()
		d := v.Plan.Stops[v.Aim].Pos.distance(pos)
		if d < far || !v.Only || !v.Guide.Active {
			t.Fatal("not in the order of the list")
		}
		far, seen[e.target] = d, true
		drawMap(v, 1)
		c.step(e, pos, "NyxStar")
	}
	if e.leaf(1); len(seen) != n || e.byHand() || e.overlay().Only {
		t.Fatal("past the end it is not chosen")
	}
	e.leaf(-1)
	if v := e.overlay(); v.Plan.Stops[v.Aim].Pos.distance(pos) != far {
		t.Fatal("up from the top is the last one")
	}
	e.leaf(-1)
	picked := e.target
	// Nothing changes the choice: another course, another deposit beside.
	other := e.plan().Stops[3].Pos
	for i := range 200 {
		c.step(e, other.add(vec3{float64(i)*40 - 4000, 300, 0}), "NyxStar")
	}
	if e.target != picked || !e.byHand() {
		t.Fatal("the choice is lost")
	}
	// Removed: nothing is chosen.
	if err := e.run(command{Do: "delete", IDs: e.plan().Stops[0].Rocks}); err != nil || e.byHand() {
		t.Fatal(err, "leads to what is gone")
	}
	c.step(e, other, "NyxStar")
	if e.byHand() {
		t.Fatal("another one is chosen")
	}
}

func TestCloseRocks(t *testing.T) {
	e, c, _ := testEngine(t)
	s := e.plan().Stops[5]
	c.step(e, s.Pos.add(vec3{1900, 0, 0}), "NyxStar")
	if v := e.overlay(); len(v.Close) != len(s.Rocks) {
		t.Fatalf("%d of %d", len(v.Close), len(s.Rocks))
	}
	c.step(e, s.Pos.add(vec3{2100, 0, 0}), "NyxStar")
	if v := e.overlay(); len(v.Close) != 0 {
		t.Fatal("far")
	}
}

// The rock on the scanner is marked on the map while it is there.
func TestAimedRock(t *testing.T) {
	l, m, at := start(t)
	for i := range 3 {
		s := neighbour
		k := 1 + float64(i)*0.37
		s.Mass, s.SCU, s.Instability, s.Resistance = math.Round(s.Mass*k), s.SCU*k, s.Instability*k, s.Resistance+float64(i)*4
		s.Parts = []part{{8 * k, "BEXALITE (RAW)", 632, false}, {31 * k, "BEXALITE (RAW)", 302, false}, {100 - 39*k, inert, 0, false}}
		l.scan(s, at.add(vec3{float64(i*90 - 60), 150, float64(i * 40)}), true)
	}
	aimed := func() (n, id int) {
		for i, r := range l.e.overlay().Close {
			if r.aimed {
				n, id = n+1, i
			}
		}
		return
	}
	l.e.panelGone()
	if n, _ := aimed(); n != 0 || len(m.Rocks) != 34 {
		t.Fatal(n, len(m.Rocks))
	}
	for range 3 {
		scanFrom(l.e, l.c, whole, at, l.ship)
		l.e.overlay()
	}
	n, i := aimed()
	if v := l.e.overlay(); n != 1 || v.Close[i].pos.distance(at) > 60 {
		t.Fatal(n, i)
	}
	bad := scanResult{Name: "GOLD (ORE)", Mass: 777, Resistance: -1, Instability: -1, SCU: -1}
	for i := range 24 {
		l.c.step(l.e, l.ship, "NyxStar")
		if i%12 == 0 {
			scanFrom(l.e, l.c, bad, at, l.ship)
		}
		if i%12 == 8 {
			scanFrom(l.e, l.c, whole, at, l.ship)
		}
		if n, j := aimed(); n != 1 || l.e.overlay().Close[j].pos.distance(at) > 60 {
			t.Fatal("it trembles", i)
		}
	}
	if dir := os.Getenv("ROCK_PICTURES"); dir != "" {
		savePNG(dir+"/aimed.png", drawMap(l.e.overlay(), 2))
	}
	l.e.panelGone()
	if n, _ := aimed(); n != 0 {
		t.Fatal("the panel is closed")
	}
	if dir := os.Getenv("ROCK_PICTURES"); dir != "" {
		savePNG(dir+"/unaimed.png", drawMap(l.e.overlay(), 2))
	}
}
