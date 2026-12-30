package main

import (
	"math"
	"time"
)

// bend is one turn that is being watched.
type bend struct {
	from   vec3 // the course before it
	since  time.Time
	x, y   float64 // where the mouse went at its beginning, right and up
	fx, fy float64 // and up to now
}

// lean is what one turn said about the roll.
type lean struct {
	up   vec3 // carried along like attitude.up; zero is nothing
	x, y float64
}

const (
	bendStart  = 400 * time.Millisecond // the mouse says where the turn goes
	bendLasts  = 5 * time.Second
	bendLeast  = 12.0 // counts of the mouse
	bendAngle  = 4.0  // degrees of the course
	bendAgrees = 25.0
)

// push of the mouse, right and up, since the last call.
func (a *attitude) mouse(x, y float64, at time.Time) {
	moved := math.Hypot(x, y) >= 2 // less is a hand at rest
	b := a.bend
	if moved && b == nil && a.held.straight() && !a.held.Roll && !a.held.Back && at.Sub(a.heldAt) > settle &&
		at.Sub(a.mouseAt) > 500*time.Millisecond && at.Sub(a.flown) < 700*time.Millisecond && at.Sub(a.sweptAt) > settle {
		b = &bend{from: a.course, since: at}
		a.bend = b
	}
	if moved {
		a.mouseAt = at
	}
	if b == nil {
		return
	}
	if at.Sub(b.since) <= bendStart {
		b.x, b.y = b.x+x, b.y+y
	}
	b.fx, b.fy = b.fx+x, b.fy+y
	size := math.Hypot(b.x, b.y)
	if at.Sub(b.since) > bendStart {
		aside := math.Abs(b.x*b.fy-b.y*b.fx) / math.Max(size, 1) // it went on to another side
		if size < bendLeast || aside > 0.35*size {
			a.bend = nil
		}
	}
	if at.Sub(b.since) > bendLasts {
		a.bend = nil
	}
}

func (a *attitude) bent(course vec3, at time.Time) {
	b := a.bend
	if b == nil || at.Sub(b.since) <= bendStart {
		return
	}
	off := angle(b.from, course)
	if off > 60 {
		a.bend = nil
		return
	}
	if off < bendAngle {
		return
	}
	a.bend = nil
	size := math.Hypot(b.x, b.y)
	x, y := b.x/size, b.y/size
	side := b.from.sub(course.scale(b.from.dot(course))).unit().scale(-1) // of the world, across the course
	up := side.scale(y).add(side.cross(course).scale(x))
	before := a.lean
	a.lean = lean{up, x, y}
	if before.up == (vec3{}) {
		return
	}
	across := math.Abs(before.x*y-before.y*x) > 0.6 // to another side of the screen
	switch same := angle(before.up, up) < bendAgrees; {
	case !same:
		a.proved = false
		a.up, a.strafe, a.push = vec3{}, nil, nil
	case across:
		a.proved = true
		a.lean.up = before.up.add(up).unit()
		a.up, a.upAt = a.lean.up, at
	case a.proved:
		a.up, a.upAt = up, at
	}
}
