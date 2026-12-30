package main

import (
	"math"
	"time"
)

type gate struct {
	last   vec3
	at     time.Time
	next   vec3 // read again and again, but out of reach of the last one
	since  time.Time
	nextAt time.Time
}

const (
	fastest     = 2500.0 // m/s: more is only quantum travel
	leapLasts   = 3 * time.Second
	misreadLast = 10 * time.Second // when it looks just like a lost character
)

func reach(p, q vec3, dt time.Duration) bool {
	return p.distance(q) <= 500+fastest*math.Min(4, math.Max(0, dt.Seconds()))
}

func (g *gate) lets(p vec3, at time.Time) bool {
	if g.at.IsZero() || !reach(p, g.last, at.Sub(g.at)) {
		if g.nextAt.IsZero() || at.Sub(g.nextAt) > 2*time.Second || !reach(p, g.next, at.Sub(g.nextAt)) {
			g.since = at
		}
		g.next, g.nextAt = p, at
		wait := leapLasts
		if g.at.IsZero() {
			wait = 200 * time.Millisecond
		} else if lostCharacter(g.last, p) {
			wait = misreadLast
		}
		if at.Sub(g.since) < wait {
			return false
		}
	}
	g.last, g.at, g.nextAt = p, at, time.Time{}
	return true
}

func lostCharacter(was, now vec3) bool {
	const about = 20000
	for i := range was {
		a, b := math.Abs(was[i]), math.Abs(now[i])
		for near := math.Abs(was[i]-now[i]) < about; !near; {
			if near = math.Abs(a-b) < about; near {
				break
			}
			if a < 1000 {
				return false
			}
			a = math.Mod(a, math.Pow(10, math.Floor(math.Log10(a)))) // without the first digit
		}
	}
	return true
}
