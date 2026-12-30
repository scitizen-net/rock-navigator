package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"testing"
	"time"
)

func TestNoLeadingWithoutView(t *testing.T) {
	e, c, _ := testEngine(t)
	pos := e.plan().Stops[0].Pos.add(vec3{-9000, -16000, 3000})
	c.step(e, pos, "NyxStar")
	e.startRoute()
	to, _, _ := e.targetPoint()
	for i := range 40 {
		c.step(e, pos.add(to.sub(pos).unit().add(vec3{0.3, 0, 0}).scale(45*float64(i+1))), "NyxStar")
	}
	g := e.guidance()
	if !g.Active || !g.Moving || g.HasTurn {
		t.Fatalf("%+v", g)
	}
	var w corridor
	for i := range 10 {
		if w.draw(g, c.t.Add(time.Duration(i)*time.Second/10), 1240, 1) != nil {
			t.Fatal("brackets or an arrow")
		}
	}
}

func TestMapIsNarrowWhileScanning(t *testing.T) {
	e, c, _ := testEngine(t)
	e.narrow = narrowMap(2560, 1440)
	pos := e.plan().Stops[0].Pos
	fly := func(speed float64) float64 {
		for range 20 {
			pos = pos.add(vec3{speed / 4, 0, 0})
			c.step(e, pos, "NyxStar")
		}
		return e.overlay().Wide
	}
	for _, x := range [][2]float64{{0, e.narrow}, {200, e.narrow}, {900, mapWidth}, {550, mapWidth}, {300, e.narrow}, {550, e.narrow}} {
		if got := fly(x[0]); got != x[1] {
			t.Fatalf("%.0f m/s: %.0f", x[0], got)
		}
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
			g := guide{Active: true, Moving: true, HasTurn: true, Right: angle, Distance: km * 1000, Angle: angle, Speed: 200, Level: e.courseLevel(km*1000, angle)}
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
		return guide{Active: true, Aiming: true, HasTurn: true, Right: right, Up: up, Distance: 20000, Level: levelWrong,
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
	g := guide{Active: true, Aiming: true, HasTurn: true, Right: 9, Angle: 9, Distance: 20000, Level: levelClose}
	for range 60 {
		now = now.Add(40 * time.Millisecond)
		w.draw(g, now, 1240, 0.2)
	}
	if w.phase != 0 {
		t.Fatal(w.phase)
	}
}
