package main

import (
	"math"
	"testing"
	"time"
)

func TestGazeLeapHasToLast(t *testing.T) {
	var g gaze
	at := time.Unix(1000, 0)
	see := func(yaw float64) { at = at.Add(60 * time.Millisecond); g.take(camBasis(vec3{0, 0, yaw}), at) }
	is := func(yaw float64) bool { return g.view.turnedFrom(camBasis(vec3{0, 0, yaw})) < 0.1 }
	see(20)
	if see(24); !is(24) {
		t.Fatal("not followed")
	}
	see(124)
	if see(124); !is(24) {
		t.Fatal("misread digit believed")
	}
	if see(26); !is(26) {
		t.Fatal("lost")
	}
	for range 5 {
		see(126)
	}
	if !is(126) {
		t.Fatal("a real leap is not believed")
	}
}

func TestMapMovesEvenly(t *testing.T) {
	e, c, _ := testEngine(t)
	start := e.plan().Stops[4].Pos.add(vec3{-9000, 6000, 3000})
	const speed, frame = 200.0, 33 * time.Millisecond
	begin, read := c.t, c.t
	place := func(at time.Time) vec3 { return start.add(vec3{speed * at.Sub(begin).Seconds(), 0, 0}) }
	var before *overlayView
	for c.t.Sub(begin) < 8*time.Second {
		yaw := 10 * c.t.Sub(begin).Seconds()
		if !c.t.Before(read) {
			view := vec3{0, 0, math.Round(yaw)}
			e.takeReading(debugReading{OK: true, Verified: true, Pos: place(c.t), View: &view, Place: "NyxStar"}, c.t)
			read = read.Add(250 * time.Millisecond)
		}
		e.gaze.take(camBasis(vec3{0, 0, math.Round(yaw)}), c.t)
		v := e.overlay()
		if before != nil && c.t.Sub(begin) > 4*time.Second {
			if step := v.Pos.distance(*before.Pos); math.Abs(step-speed*frame.Seconds()) > 1 {
				t.Fatalf("the ship moved %.1f m", step)
			}
			if off := v.Pos.distance(place(c.t)); off > 10 {
				t.Fatalf("the ship is %.1f m off", off)
			}
			if turn := v.Look.turnedFrom(*before.Look); turn < 0.1 || turn > 0.6 {
				t.Fatalf("the map turned %.2f degrees", turn)
			}
			if off := v.Look.turnedFrom(camBasis(vec3{0, 0, yaw})); off > 2.5 {
				t.Fatalf("the map is %.1f degrees late", off)
			}
		}
		before = &v
		c.t = c.t.Add(frame)
	}
}
