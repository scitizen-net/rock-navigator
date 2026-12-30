package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"testing"
	"time"
)

func TestViewOfAnotherShip(t *testing.T) {
	b := camBasis(vec3{163, -18, 76})
	to := b.Right.scale(-0.6667).add(b.Forward.scale(0.7270)).add(b.Up.scale(0.1642))
	focal := 720 / math.Tan(36*math.Pi/180)
	x, y := focal*to.dot(b.Right)/to.dot(b.Forward), focal*to.dot(b.Up)/to.dot(b.Forward)
	if math.Hypot(x+914, y-218) > 15 {
		t.Fatalf("%.0f %.0f", x, y)
	}
}

func TestViewLeapIsReadTwice(t *testing.T) {
	e, c, _ := testEngine(t)
	pos := e.plan().Stops[4].Pos.add(vec3{-9000, 6000, 3000})
	see := func(a vec3) {
		c.t = c.t.Add(250 * time.Millisecond)
		e.takeReading(debugReading{OK: true, Verified: true, Pos: pos, View: &a, Place: "NyxStar"}, c.t)
	}
	is := func(a vec3) bool { return e.view.turnedFrom(camBasis(a)) < 0.1 }
	see(vec3{10, 5, 20})
	see(vec3{12, 6, 24})
	if !is(vec3{12, 6, 24}) {
		t.Fatal("not followed")
	}
	if see(vec3{12, 6, 124}); !is(vec3{12, 6, 24}) {
		t.Fatal("misread digit believed")
	}
	if see(vec3{12, 6, 26}); !is(vec3{12, 6, 26}) {
		t.Fatal("lost")
	}
	see(vec3{12, 6, 126})
	if see(vec3{12, 6, 128}); !is(vec3{12, 6, 128}) {
		t.Fatal("a fast turn is not believed")
	}
}

func TestAimedByView(t *testing.T) {
	e, c, _ := testEngine(t)
	pos := e.plan().Stops[4].Pos.add(vec3{-9000, 6000, 3000})
	c.step(e, pos, "NyxStar")
	e.leaf(1)
	b := levelBasis(e.guidance().Pos.sub(pos))
	e.view, e.viewAt = &b, c.t
	if g := e.guidance(); !g.HasTurn || g.Level != levelGood || g.Angle > 1 || math.Hypot(g.Right, g.Up) > 1 {
		t.Fatalf("%+v", g)
	}
	side := basis{b.Forward.scale(0.8).add(b.Right.scale(-0.6)), b.Right.scale(0.8).add(b.Forward.scale(0.6)), b.Up}
	e.view = &side
	if g := e.guidance(); g.Right < 30 || g.Level == levelGood {
		t.Fatalf("%+v", g)
	}
	for range 40 {
		c.t = c.t.Add(50 * time.Millisecond)
		e.viewAt = c.t
		e.turnMap()
	}
	if e.turnMap().turnedFrom(side) > 0.5 {
		t.Fatal("the map is not turned as the player looks")
	}
}

// One share of the height on every screen; the panel stays free.
func TestSizesOfScreens(t *testing.T) {
	for _, s := range [][3]int{{1920, 1080, 0}, {2560, 1440, 0}, {3840, 2160, 0}, {1920, 1200, 0}, {2560, 1080, 690}, {3440, 1440, 690}, {5120, 1440, 690}} {
		w, h := s[0], s[1]
		k, narrow := overlayScale(h), narrowMap(w, h)
		if share := 420 * k / float64(h); math.Abs(share-420.0/1270) > 0.001 {
			t.Errorf("%v: %.3f of the height", s, share)
		}
		if s[2] > 0 && narrow != float64(s[2]) || s[2] == 0 && (narrow < 260 || narrow >= mapWidth) {
			t.Errorf("%v: %.0f", s, narrow)
		}
		t.Logf("%dx%d: scale %.2f, map %.0f px, beside the panel %.0f px", w, h, k, mapWidth*k, narrow*k)
	}
}

func TestLostPoint(t *testing.T) {
	want := vec3{5432000506.4, 14321000585, -10664.7}
	for _, s := range []string{"5432000.5064km 14321000.5850km -10 6647km", "5432000 5064km 14321000.5850km -10.6647km"} {
		if p, ok := parsePosition(s); !ok || p.distance(want) > 0.1 {
			t.Errorf("%q: %v %v", s, p, ok)
		}
	}
}

func TestRockPlaceByView(t *testing.T) {
	e, c, _ := testEngine(t)
	b := camBasis(vec3{163, -18, 76})
	l := &look{e: e, c: c, ship: alone}
	for _, off := range [][2]float64{{0, 0}, {6, -4}, {-9, 5}} {
		n := len(e.current().Rocks)
		s := whole
		s.Mass, s.Instability, s.SCU = 9000+4321*float64(n-29), 100+137.31*float64(n-29), 7+12.34*float64(n-29)
		s.Resistance = float64(n)
		s.Parts = []part{{float64(n), "BEXALITE (RAW)", 632, false}, {100 - float64(n), inert, 0, false}}
		at := l.ship.add(b.toOffset(off[0], off[1]).scale(400))
		for range 24 {
			c.t = c.t.Add(250 * time.Millisecond)
			v := vec3{163, -18, 76}
			e.takeReading(debugReading{OK: true, Verified: true, Pos: l.ship, View: &v, FOV: 72, Place: "NyxStar"}, c.t)
			o := off
			e.takeScan(s, &marker{Distance: 400, Error: 0.05, Off: &o}, &l.ship, off[0] == 0, nil, c.t)
		}
		rocks := e.current().Rocks
		r := rocks[len(rocks)-1]
		if len(rocks) != n+1 || r.Pos.distance(at) > 5 || r.Err > 20 {
			t.Fatalf("%v: %d rocks, %.0f m off, error %.0f", off, len(rocks)-n, r.Pos.distance(at), r.Err)
		}
		c.t = c.t.Add(time.Minute)
		l.ship = l.ship.add(vec3{0, 0, 3000})
	}
}

func TestArc(t *testing.T) {
	g := guide{Active: true, Aiming: true, HasTurn: true, ByView: true, Distance: 40000, Level: levelWrong, Angle: 40}
	for name, off := range map[string][2]float64{"right": {30, -8}, "left": {-70, 10}, "near": {8, 5}, "behind": {120, 0}} {
		g.Right, g.Up = off[0], off[1]
		var w corridor
		at := time.Unix(1000, 0)
		w.draw(g, at, 874, 1)
		pic := w.draw(g, at.Add(time.Second/3), 874, 1)
		if pic == nil || w.strong > 0 != (name != "behind") { // there only the arrow is left
			t.Fatal(name)
		}
		if pic != nil {
			savePicture(t, "arc-"+name, pic)
		}
	}
}

func TestSpot(t *testing.T) {
	size := image.Pt(2560, 1440)
	focal := 720 / math.Tan(36*math.Pi/180) // 72 degrees high
	g := guide{Active: true, HasTurn: true, ByView: true, Distance: 20000}
	see := func(right, up, distance float64) (int, int, bool) {
		g.Right, g.Up, g.Distance = right, up, distance
		return new(spotter).place(g, time.Unix(1000, 0), focal, size)
	}
	if x, y, ok := see(0, 33, 20000); !ok || x != 0 || y > -642 || y < -645 {
		t.Fatal(x, y, ok)
	}
	look := levelBasis(vec3{0.3, 0.8, 0.1}.unit())
	to := look.Forward.scale(100).add(look.Right.scale(40)).add(look.Up.scale(-20))
	right, up := look.offset(to)
	if x, y, ok := see(right, up, 20000); !ok || math.Abs(float64(x)-0.4*focal) > 1 || math.Abs(float64(y)-0.2*focal) > 1 {
		t.Fatal(x, y, ok)
	}
	for _, c := range [][3]float64{{0, 40, 20000}, {60, 0, 20000}, {175, 0, 20000}, {5, 5, 2900}} {
		if _, _, ok := see(c[0], c[1], c[2]); ok {
			t.Fatal(c)
		}
	}
	savePicture(t, "spot", drawSpot("BEXALITE Q632 ×4", 1.13))
}

func savePicture(t *testing.T, name string, pic *image.RGBA) {
	dir := os.Getenv("ROCK_PICTURES")
	if dir == "" {
		return
	}
	out := image.NewRGBA(pic.Rect)
	draw.Draw(out, out.Rect, image.NewUniform(color.RGBA{10, 40, 52, 255}), image.Point{}, draw.Src)
	draw.Draw(out, out.Rect, pic, image.Point{}, draw.Over)
	f, err := os.Create(dir + "/" + name + ".png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, out)
}

func TestReadsFOV(t *testing.T) {
	path := os.Getenv("ROCK_SHOT")
	if path == "" {
		t.Skip()
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r := readDebugText(cropRGBA(src, debugArea(src.Bounds().Dx(), src.Bounds().Dy())), 11, true)
	if !r.Verified || r.View == nil || *r.View != (vec3{163, -18, 76}) || r.FOV != 72 {
		t.Fatalf("%+v", r)
	}
}
