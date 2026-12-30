package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand"
	"os"
	"testing"
	"time"
)

type simShip struct {
	b        basis
	pos, vel vec3
}

func (s *simShip) step(dt, speed float64, c controls, yaw, pitch, roll float64) {
	turn := func(axis vec3, deg float64) {
		k, sn := math.Cos(deg*math.Pi/180), math.Sin(deg*math.Pi/180)
		for _, v := range []*vec3{&s.b.Forward, &s.b.Right, &s.b.Up} {
			*v = v.scale(k).add(axis.cross(*v).scale(sn)).add(axis.scale(axis.dot(*v) * (1 - k)))
		}
	}
	turn(s.b.Up, -yaw*dt)
	turn(s.b.Right, pitch*dt)
	turn(s.b.Forward, roll*dt)
	want := s.b.Forward.scale(speed).add(s.b.Right.scale(60 * float64(c.Right))).add(s.b.Up.scale(60 * float64(c.Up)))
	pull := want.sub(s.vel)
	if limit := 45 * dt; pull.length() > limit {
		pull = pull.unit().scale(limit)
	}
	s.vel = s.vel.add(pull)
	s.pos = s.pos.add(s.vel.scale(dt))
}

type simFlight struct {
	r     *rand.Rand
	ship  simShip
	a     attitude
	t     time.Time
	n     int
	each  func()
	mouse int // 0 none, 1 it pushes a stick that stays, 2 it turns the ship itself, 3 the same with up and down swapped
	stick [2]float64
}

func newSim(seed int64) *simFlight {
	f := &simFlight{r: rand.New(rand.NewSource(seed)), t: time.Date(2026, 12, 27, 7, 0, 0, 0, time.UTC)}
	b := camBasis(vec3{f.r.Float64()*120 - 60, f.r.Float64()*360 - 180, f.r.Float64() * 360})
	f.ship = simShip{b: b, pos: beltOrigin}
	return f
}

// hand moves the mouse for a turn, with a little shiver.
func (f *simFlight) hand(yaw, pitch float64) {
	want := [2]float64{yaw * 10, pitch * 10}
	var d [2]float64
	for i := range d {
		switch d[i] = want[i] / 10; {
		case f.mouse == 1: // the stick goes there within a fifth of a second
			d[i] = math.Max(-50, math.Min(50, want[i]-f.stick[i]))
			f.stick[i] += d[i]
		}
		if d[i] != 0 {
			d[i] += f.r.NormFloat64() * 0.15 * math.Abs(d[i])
		}
	}
	if f.mouse == 3 {
		d[1] = -d[1]
	}
	if f.mouse > 0 {
		f.a.mouse(d[0], d[1], f.t)
	}
}

func (f *simFlight) fly(seconds, speed float64, c controls, yaw, pitch, roll float64) {
	const dt = 0.05
	c.Roll = c.Roll || roll != 0
	for range int(seconds / dt) {
		f.a.hold(c, f.t)
		f.hand(yaw, pitch)
		f.ship.step(dt, speed, c, yaw, pitch, roll)
		f.t = f.t.Add(50 * time.Millisecond)
		if f.n++; f.n%5 == 0 { // printed with 0.1 m, taken a little earlier or later
			p := f.ship.pos.add(f.ship.vel.scale((f.r.Float64() - 0.5) * 0.03))
			for k := range p {
				p[k] = math.Round(p[k]*10) / 10
			}
			f.a.moved(p, f.t)
		}
		if f.each != nil {
			f.each()
		}
	}
}

func TestAttitudeFromStrafes(t *testing.T) {
	for i, c := range []controls{{Right: 1}, {Right: -1}, {Up: 1}, {Up: -1}} {
		f := newSim(int64(i))
		f.fly(6, 150, controls{}, 0, 0, 0)
		if f.a.basis(f.t) != nil {
			t.Fatal("the roll can't be known yet")
		}
		f.fly(1, 150, c, 0, 0, 0)
		f.fly(4, 150, controls{}, 0, 0, 0)
		b := f.a.basis(f.t)
		if b == nil || angle(b.Up, f.ship.b.Up) > 8 || angle(b.Right, f.ship.b.Right) > 8 || angle(b.Forward, f.ship.b.Forward) > 5 {
			t.Fatalf("%+v: %+v, ship %+v", c, b, f.ship.b)
		}
		f.fly(3, 150, controls{}, 20, 0, 0) // turns are followed
		f.fly(3, 150, controls{}, 0, -15, 0)
		f.fly(3, 150, controls{}, 0, 0, 0)
		if b = f.a.basis(f.t); b == nil || angle(b.Up, f.ship.b.Up) > 12 {
			t.Fatalf("after turns: %+v, ship %+v", b, f.ship.b)
		}
		f.fly(0.5, 150, controls{}, 0, 0, 40)
		f.fly(3, 150, controls{}, 0, 0, 0)
		if f.a.basis(f.t) != nil {
			t.Fatal("a roll must forget the side")
		}
	}
}

func TestAttitudeIsHonest(t *testing.T) {
	for name, calm := range map[string]int{"wild": 1, "travelling": 4} {
		shown, wrong := pilot(400, calm)
		t.Logf("%s: shown %.0f%% of the time, wrong %.2f%% of it", name, 100*shown, 100*wrong)
		if shown < 0.02 || calm > 1 && shown < 0.2 || wrong > 0.02 {
			t.Fail()
		}
	}
}

// The mouse alone: turns, some strafes, now and then a roll.
func TestSideFromMouse(t *testing.T) {
	none, _ := pilotMouse(300, 3, 0)
	for mouse, name := range map[int]string{1: "stick", 2: "direct", 3: "swapped"} {
		shown, wrong := pilotMouse(300, 3, mouse)
		t.Logf("%s: shown %.0f%% of the time (%.0f%% without), wrong %.2f%% of it", name, 100*shown, 100*none, 100*wrong)
		if wrong > 0.02 || mouse < 3 && shown < none {
			t.Fail()
		}
	}
}

func pilot(flights int64, calm int) (part, bad float64) { return pilotMouse(flights, calm, 0) }

func pilotMouse(flights int64, calm, mouse int) (part, bad float64) {
	shown, wrong, total := 0, 0, 0
	for seed := range flights {
		f := newSim(seed + 100)
		f.mouse = mouse
		f.each = func() {
			total++
			if b := f.a.basis(f.t); b != nil {
				shown++
				if angle(b.Up, carry(f.ship.b.Up, f.ship.b.Forward, b.Forward)) > 35 {
					wrong++
				}
			}
		}
		speed := 150.0
		for range 25 {
			c, yaw, pitch, roll := controls{}, 0.0, 0.0, 0.0
			if f.r.Intn(3*calm) == 0 {
				speed = []float64{0, 60, 150, 220}[f.r.Intn(4)]
			}
			switch f.r.Intn(5 * calm) {
			case 0:
				c.Right = 1 - 2*f.r.Intn(2)
			case 1:
				c.Up = 1 - 2*f.r.Intn(2)
			}
			if f.r.Intn(3*calm) == 0 {
				yaw, pitch = f.r.NormFloat64()*15, f.r.NormFloat64()*15
			}
			if f.r.Intn(25*calm) == 0 {
				roll = 50
			}
			f.fly(0.4+f.r.Float64()*6, speed, c, yaw, pitch, roll)
		}
	}
	return float64(shown) / float64(total), float64(wrong) / float64(shown)
}

func TestNoseAheadAndBack(t *testing.T) {
	for _, speed := range []float64{8, 20, 60} {
		wrong, stale, total := 0, 0, 0
		for seed := range int64(60) {
			f := newSim(seed)
			f.fly(5, 60, controls{Forward: true}, 0, 0, 0)
			f.fly(4, 0, controls{}, 25, 0, 0)
			f.fly(3, speed, controls{Forward: true}, 0, 0, 0)
			f.each = func() {
				total++
				if off := angle(f.a.nose, f.ship.b.Forward); off > 90 {
					wrong++
				} else if off > 25 {
					stale++
				}
			}
			for range 4 {
				f.fly(2, 0, controls{}, 0, 0, 0)
				f.fly(3, -speed, controls{Back: true}, 0, 0, 0)
				f.fly(f.r.Float64()*3, 0, controls{}, 0, 0, 0)
				f.fly(3, speed, controls{Forward: true}, 5, 0, 0)
			}
		}
		t.Logf("%.0f m/s: back to front %.2f%%, stale %.2f%% of the time", speed, 100*float64(wrong)/float64(total), 100*float64(stale)/float64(total))
		if wrong+stale > total/200 {
			t.Fail()
		}
	}
}

func TestAttitudeAroundRock(t *testing.T) {
	shown, wrong, total, worst := 0, 0, 0, 0.0
	for seed := range int64(300) {
		f := newSim(seed + 900)
		away := 250 + f.r.Float64()*900
		rock := f.ship.pos.add(f.ship.b.Forward.scale(away))
		// Where the program thinks the rock is.
		known := rock.add(vec3{f.r.NormFloat64(), f.r.NormFloat64(), f.r.NormFloat64()}.scale(away * 0.03))
		var yaw, pitch float64
		n := 0
		play := func(seconds float64, c controls, follow bool) {
			for range int(seconds / 0.05) {
				right, up := f.ship.b.offset(rock.sub(f.ship.pos))
				yaw, pitch = 0, 0
				if follow {
					yaw, pitch = right*4+f.r.NormFloat64()*8, up*4+f.r.NormFloat64()*8
				}
				f.fly(0.051, 0, c, yaw, pitch, 0)
				if n++; n%9 == 0 && math.Hypot(right, up) < 12 {
					var off *[2]float64
					if math.Hypot(right, up) > 4 {
						off = &[2]float64{right + f.r.NormFloat64()*0.3, up + f.r.NormFloat64()*0.3 - 1}
					}
					f.a.sight(known.sub(f.ship.pos), off, f.t)
				}
				total++
				if b := f.a.basis(f.t); b != nil {
					shown++
					off := math.Max(angle(b.Up, f.ship.b.Up), angle(b.Forward, f.ship.b.Forward))
					worst = math.Max(worst, off)
					if off > 25 {
						wrong++
					}
				}
			}
		}
		play(3, controls{}, true)
		for range 8 {
			c := controls{}
			if f.r.Intn(2) == 0 {
				c.Right = 1 - 2*f.r.Intn(2)
			} else {
				c.Up = 1 - 2*f.r.Intn(2)
			}
			play(0.6+f.r.Float64()*3, c, f.r.Intn(4) > 0)
			play(1.5+f.r.Float64()*2, controls{}, f.r.Intn(4) > 0)
		}
	}
	t.Logf("shown %.0f%%, wrong %.2f%%, at most %.0f° off", 100*float64(shown)/float64(total), 100*float64(wrong)/float64(shown), worst)
	if float64(shown) < 0.6*float64(total) || float64(wrong) > 0.01*float64(shown) {
		t.Fail()
	}
}

func TestControls(t *testing.T) {
	held := func(keys ...int) controls {
		return controlsFrom(func(k int) bool {
			for _, x := range keys {
				if x == k {
					return true
				}
			}
			return false
		})
	}
	if c := held(keyA, keySpace); c != (controls{Right: -1, Up: 1}) {
		t.Fatal(c)
	}
	if c := held(keyA, keyD, keyQ); c != (controls{Roll: true}) {
		t.Fatal(c)
	}
}

// Without the ship's roll no side may be drawn or said.
func TestCorridorDoesNotGuess(t *testing.T) {
	e, c, _ := testEngine(t)
	start := e.plan().Stops[0].Pos.add(vec3{-9000, -16000, 3000})
	c.step(e, start, "NyxStar")
	e.startRoute()
	to, _, _ := e.targetPoint()
	dir := to.sub(start).unit().add(levelBasis(to.sub(start)).Right.scale(0.12)).unit()
	for i := range 16 {
		c.step(e, start.add(dir.scale(45*float64(i+1))), "NyxStar")
	}
	g := e.guidance()
	if g.HasTurn || g.Level != levelClose {
		t.Fatalf("%+v", g)
	}
	var w corridor
	w.draw(g, c.t, 1300, 1)
	pic := w.draw(g, c.t.Add(time.Second/3), 1300, 1)
	for y := range corridorHeight / 3 {
		for x := range corridorWidth {
			if pic.RGBAAt(x, y) != pic.RGBAAt(corridorWidth-1-x, y) && math.Abs(float64(int(pic.RGBAAt(x, y).A)-int(pic.RGBAAt(corridorWidth-1-x, y).A))) > 90 {
				t.Fatalf("not in the middle at %d %d", x, y)
			}
		}
	}
	shots := map[string]guide{"unknown": g}
	b := levelBasis(dir)
	e.turned.nose, e.turned.noseAt, e.turned.up, e.turned.upAt = dir, c.t, b.Up, c.t
	if g = e.guidance(); !g.HasTurn || g.Right > -5 {
		t.Fatalf("%+v", g)
	}
	shots["left"] = g
	g.Level, g.Right, g.Up, g.Angle = levelGood, 2.4, 0.3, 2.5
	shots["good"] = g
	g.Level, g.Right, g.Up, g.Angle = levelWrong, 55, 20, 58
	shots["far"] = g
	g.Level, g.Right, g.Up, g.Angle, g.Away = levelWrong, 150, 20, 150, true
	shots["away"] = g
	folder := os.Getenv("ROCK_PICTURES")
	for name, g := range shots {
		var w corridor
		w.draw(g, c.t, 1240, 1)
		pic := w.draw(g, c.t.Add(time.Second/3), 1240, 1)
		if folder == "" {
			continue
		}
		out := image.NewRGBA(pic.Rect)
		draw.Draw(out, out.Rect, image.NewUniform(color.RGBA{10, 40, 52, 255}), image.Point{}, draw.Src)
		draw.Draw(out, out.Rect, pic, image.Point{}, draw.Over)
		f, _ := os.Create(folder + "/corridor-" + name + ".png")
		png.Encode(f, out)
		f.Close()
	}
	if new(corridor).draw(guide{Active: true, Moving: true, Arrived: true}, c.t, 1240, 1) != nil {
		t.Fatal("nothing to show on the spot")
	}
}

// The frames come nearer evenly, whatever the speed.
func TestFramesRunToTheShip(t *testing.T) {
	for _, speed := range []float64{35, 200, 1200} {
		var w corridor
		now, sum := time.Now(), 0.0
		g := guide{Active: true, Moving: true, HasTurn: true, Right: 7, Angle: 7, Distance: 20000, Speed: speed, Level: levelClose}
		for range 100 {
			before := w.phase
			w.draw(g, now, 1240, 0.2)
			now = now.Add(40 * time.Millisecond)
			d := w.phase - before
			if d < 0 {
				d++
			}
			if d > 0.1 {
				t.Fatalf("a jump of %.2f", d)
			}
			sum += d
		}
		if sum < 1.9 || sum > 6.5 {
			t.Fatalf("%.0f m/s: %.1f frames in 4 s", speed, sum)
		}
	}
}

func BenchmarkCorridor(b *testing.B) {
	var w corridor
	now := time.Now()
	for b.Loop() {
		now = now.Add(40 * time.Millisecond)
		w.draw(guide{Active: true, Moving: true, HasTurn: true, Right: 7, Angle: 7, Distance: 20000, Speed: 200, Level: levelClose}, now, 1240, 1.13)
	}
}

func TestFramesOnlyWhenNeeded(t *testing.T) {
	e, _, _ := testEngine(t)
	var w corridor
	now := time.Now()
	fly := func(km, angle, seconds float64) (shown float64) {
		for s := 0.0; s < seconds; s += 0.04 {
			g := guide{Active: true, Moving: true, Distance: km * 1000, Angle: angle, Speed: 200, Level: e.courseLevel(km*1000, angle)}
			if w.draw(g, now, 1240, 0.2) != nil {
				shown += 0.04
			}
			now = now.Add(40 * time.Millisecond)
		}
		return shown
	}
	for _, c := range []struct {
		km, angle, seconds, least, most float64
		level                           int
	}{
		{40, 2, 20, 19.9, 20.1, levelGood}, // until it is exact
		{40, 1, 20, 0.3, 0.7, levelGood},
		{40, 2, 5, 0, 0, levelGood}, // not at once back
		{40, 8, 10, 9.8, 10.1, levelClose},
		{40, 4.5, 3, 2.9, 3.1, levelClose},
		{40, 20, 10, 9.9, 10.1, levelWrong},
		{40, 0.4, 20, 0.3, 0.7, levelGood},
		{2.9, 30, 10, 0, 0, levelNone},
	} {
		if got := fly(c.km, c.angle, c.seconds); got < c.least || got > c.most || w.level != c.level {
			t.Fatalf("%v: %.1f s, level %d", c, got, w.level)
		}
	}
}

func TestArrow(t *testing.T) {
	now := time.Now()
	see := func(right, up float64) guide {
		return guide{Active: true, Aiming: true, ByView: true, HasTurn: true, Right: right, Up: up, Distance: 20000, Level: levelWrong,
			Angle: math.Acos(math.Cos(right*math.Pi/180)*math.Cos(up*math.Pi/180)) * 180 / math.Pi}
	}
	for _, c := range []struct {
		right, up float64
		there     bool
		turn      float64 // degrees, clockwise from the right
	}{
		{20, 0, true, 0}, {-20, 0, true, 180}, {0, 12, true, -90}, {0, -12, true, 90}, {10, -10, true, 45}, {-160, 0, true, 180},
		{1, 1, false, 0}, {60, 89.5, true, -90},
	} {
		var w corridor
		g := see(c.right, c.up)
		var pic *image.RGBA
		for range 50 {
			pic, now = w.draw(g, now, 1240, 1), now.Add(40*time.Millisecond)
		}
		if w.arrow > 0 != c.there || c.there && math.Abs(math.Remainder(w.turn*180/math.Pi-c.turn, 360)) > 1 || w.phase != 0 || (pic != nil) != c.there || w.strong > 0 != (g.Angle > 1.5 && !g.behind()) {
			t.Errorf("%v: arrow %.1f at %.0f, phase %.2f, strong %.1f", c, w.arrow, w.turn*180/math.Pi, w.phase, w.strong)
		}
		if dir := os.Getenv("ROCK_PICTURES"); dir != "" && pic != nil {
			savePNG(fmt.Sprintf("%s/arrow%.0f,%.0f.png", dir, c.right, c.up), pic)
		}
	}
	var w corridor
	w.draw(see(-20, 1), now, 1240, 0.2)
	last, most := w.turn, 0.0
	for range 60 {
		now = now.Add(40 * time.Millisecond)
		w.draw(see(-20, -12), now, 1240, 0.2)
		most = math.Max(most, math.Abs(w.turn-last))
		last = w.turn
	}
	if most > 0.12 || math.Abs(math.Remainder(w.turn-math.Pi*0.83, 2*math.Pi)) > 0.05 {
		t.Errorf("by %.2f at once, now at %.2f", most, w.turn)
	}
	// It stops on the way: they come to rest without a jump.
	w = corridor{phase: 0.4, at: now, strong: 1}
	g := guide{Active: true, Aiming: true, HasTurn: true, ByView: true, Right: 9, Angle: 9, Distance: 20000, Level: levelClose}
	for range 60 {
		now = now.Add(40 * time.Millisecond)
		w.draw(g, now, 1240, 0.2)
	}
	if w.phase != 0 {
		t.Fatal(w.phase)
	}
}
