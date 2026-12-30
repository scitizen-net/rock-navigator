package main

import (
	"math"
	"testing"
	"time"
)

func TestPlaceNeedsTwoPictures(t *testing.T) {
	for _, speed := range []float64{0, 40} {
		e, c, _ := testEngine(t)
		ship := alone
		at := ship.add(vec3{100, 100, 53})
		look := func(misread func(i int) float64, n int) *rock {
			for i := range n {
				c.t = c.t.Add(400 * time.Millisecond)
				ship = ship.add(vec3{-speed * 0.4, speed * 0.2, 0})
				to := at.sub(ship)
				// CamDir is in whole degrees.
				v := vec3{math.Round(math.Asin(to[2]/to.length()) * 180 / math.Pi), 0, math.Round(math.Atan2(-to[0], to[1]) * 180 / math.Pi)}
				e.takeReading(debugReading{OK: true, Verified: true, Pos: ship, View: &v, FOV: 72, Place: "NyxStar"}, c.t)
				d := math.Round(to.length()) + 5
				if x := misread(i); x > 0 {
					d = x
				}
				e.takeScan(whole, &marker{Distance: d, Error: laserError}, &ship, true, nil, c.t)
			}
			rocks := e.current().Rocks
			return rocks[len(rocks)-1]
		}
		n := len(e.current().Rocks)
		r := look(func(i int) float64 { // the first one and every third are wrong
			if i%3 == 0 {
				return 60 + float64(i*83)
			}
			return 0
		}, 14)
		if off := r.Pos.distance(at); off > 15 || len(e.current().Rocks) != n+1 {
			t.Errorf("speed %.0f: %.0f m off, says %.0f", speed, off, r.Err)
		}
		// Recorded wrong once: the next look puts it right.
		r.Pos, r.Err = r.Pos.add(vec3{40, 40, 20}), 3
		r.Samples = []sample{{From: ship, Distance: 91, Error: 0.05}}
		r.Samples[0].Dir = func() *vec3 { d := r.Pos.sub(ship); d = d.scale(1 / d.length()); return &d }()
		c.t = c.t.Add(time.Hour)
		if look(func(int) float64 { return 0 }, 6); r.Pos.distance(at) > 15 || len(e.current().Rocks) != n+1 {
			t.Errorf("speed %.0f: still %.0f m off, says %.0f", speed, r.Pos.distance(at), r.Err)
		}
		// A single misread number moves nothing.
		c.t = c.t.Add(time.Minute)
		if look(func(int) float64 { return 700 }, 1); r.Pos.distance(at) > 15 {
			t.Errorf("speed %.0f: moved to %.0f m off", speed, r.Pos.distance(at))
		}
	}
}
