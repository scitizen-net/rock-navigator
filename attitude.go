package main

import (
	"math"
	"time"
)

// controls are the flight keys held at this moment.
type controls struct {
	Right, Up int  // strafe: -1, 0 or 1
	Roll      bool // the axes turn in a way the path doesn't show
	Forward   bool
	Back      bool
}

func (c controls) straight() bool { return c.Right == 0 && c.Up == 0 }

type attitude struct {
	nose    vec3
	noseAt  time.Time
	course  vec3 // the nose by the course alone
	flown   time.Time
	sighted time.Time // and from a rock
	up      vec3      // zero while the roll is unknown
	upAt    time.Time

	held     controls
	heldAt   time.Time // since when these, forward and back aside
	thrustAt time.Time // and since when forward or back
	stood    bool      // the ship hardly moved then
	fixes    []fix
	steady   vec3      // the velocity it keeps
	bentAt   time.Time // when the course or the speed last changed
	strafe   *strafe
	push     *push
	bend     *bend // see mouse.go
	lean     lean
	proved   bool // the last turns agreed
	mouseAt  time.Time
	sweptAt  time.Time // when the course last changed its direction
}

type push struct {
	nose, from, speed vec3
	right, up         int
	since             time.Time
}

// strafe is one push aside, checked after it ends.
type strafe struct {
	nose        vec3
	from        vec3
	right, up   int
	side        vec3 // how far the ship went off its course
	along       float64
	last, ended time.Time
}

const (
	settle     = 1200 * time.Millisecond // the ship stops drifting after a strafe
	noseSpeed  = 12.0                    // m/s; slower the course says little
	upLasts    = 5 * time.Minute
	noseLasts  = 2500 * time.Millisecond
	courseFrom = 1100 * time.Millisecond
	sightLasts = 1200 * time.Millisecond
)

func (a *attitude) loseUp() {
	a.up, a.strafe, a.push = vec3{}, nil, nil
	a.bend, a.lean, a.proved = nil, lean{}, false
}

func (a *attitude) hold(c controls, at time.Time) {
	if c == a.held {
		return
	}
	if c.Forward != a.held.Forward || c.Back != a.held.Back {
		v, _ := velocityOf(a.fixes)
		a.thrustAt, a.stood = at, v.length() < 8
		a.held.Forward, a.held.Back = c.Forward, c.Back
		if c == a.held {
			return
		}
	}
	if a.strafe != nil && a.strafe.ended.IsZero() {
		a.strafe.ended = at
	}
	a.push = nil
	if !c.straight() || c.Back {
		a.bend = nil
	}
	pushed := (c.Right != 0) != (c.Up != 0) // one axis at a time
	calm := pushed && !c.Roll && a.held.straight() && at.Sub(a.thrustAt) > settle && !a.held.Roll && at.Sub(a.heldAt) > settle && len(a.fixes) > 0
	if v, even := a.even(); calm && even && at.Sub(a.sighted) < sightLasts {
		last := a.fixes[len(a.fixes)-1]
		a.push = &push{nose: a.nose, from: last.p, speed: v, right: c.Right, up: c.Up, since: last.t}
	} else if calm && at.Sub(a.flown) < 700*time.Millisecond && at.Sub(a.bentAt) > settle {
		a.strafe = &strafe{nose: a.nose, from: a.fixes[len(a.fixes)-1].p, right: c.Right, up: c.Up}
	}
	if c.Roll {
		a.loseUp()
	}
	a.held, a.heldAt = c, at
}

// even gives the velocity when it didn't change for the last second.
func (a *attitude) even() (vec3, bool) {
	n := len(a.fixes)
	if n < 4 || a.fixes[n-1].t.Sub(a.fixes[0].t) < 700*time.Millisecond {
		return vec3{}, false
	}
	speed := func(x, y fix) vec3 { return y.p.sub(x.p).scale(1 / y.t.Sub(x.t).Seconds()) }
	before, after := speed(a.fixes[0], a.fixes[n/2]), speed(a.fixes[n/2], a.fixes[n-1])
	return after, before.distance(after) < 3+0.06*after.length()
}

func (a *attitude) moved(p vec3, at time.Time) {
	if n := len(a.fixes); n > 0 && at.Sub(a.fixes[n-1].t) > noseLasts && p.distance(a.fixes[n-1].p) < 30 {
		a.fixes, a.strafe, a.push = nil, nil, nil // not read for a while, but it stands where it stood
	} else if n > 0 && (at.Sub(a.fixes[n-1].t) > noseLasts || p.distance(a.fixes[n-1].p) > 3000*at.Sub(a.fixes[n-1].t).Seconds()+100) {
		*a = attitude{held: a.held, heldAt: a.heldAt, thrustAt: a.thrustAt, stood: a.stood} // a jump
	}
	a.fixes = append(a.fixes, fix{at, p})
	for len(a.fixes) > 2 && at.Sub(a.fixes[0].t) > courseFrom {
		a.fixes = a.fixes[1:]
	}
	if s := a.strafe; s != nil && s.ended.IsZero() {
		way := p.sub(s.from)
		s.along = way.dot(s.nose)
		s.side, s.last = way.sub(s.nose.scale(s.along)), at
		if at.Sub(a.heldAt) > 4*time.Second {
			s.ended = at // enough
		}
	}
	if a.push != nil {
		a.pushed(p, at)
	}
	if !a.held.straight() || at.Sub(a.heldAt) < settle {
		return
	}
	v, moving := velocityOf(a.fixes)
	_, even := a.even()
	thrust := (a.held.Forward || a.held.Back) && at.Sub(a.thrustAt) > settle && even
	if !moving || v.length() < noseSpeed && !thrust {
		return
	}
	nose := v.unit()
	if thrust && (a.stood || at.Sub(a.thrustAt) > 2*settle) || at.Sub(a.noseAt) > 4*time.Second {
		if a.held.Back {
			nose = nose.scale(-1)
		}
	} else if nose.dot(a.nose) < 0 {
		nose = nose.scale(-1)
	}
	if nose.dot(v) > 0 && v.length() > 2*noseSpeed {
		a.bent(nose, at)
	} else {
		a.bend = nil
	}
	last := a.flown
	if at.Sub(a.sighted) > sightLasts { // the rock says it better
		a.turnTo(nose, at)
	}
	if at.Sub(last) > time.Second || angle(a.steady, v) > 1.5 || math.Abs(v.length()-a.steady.length()) > 5+0.05*v.length() {
		if angle(a.steady, v) > 1.5 || at.Sub(last) > time.Second {
			a.sweptAt = at
		}
		a.steady, a.bentAt = v, at
	}
	a.course, a.flown = nose, at
	if s := a.strafe; s != nil && at.Sub(s.ended) > 5*time.Second {
		a.strafe = nil // too much has happened since
	} else if s != nil && at.Sub(a.bentAt) > 700*time.Millisecond { // it flies straight again
		a.strafe = nil
		if up, ok := s.rolled(nose); ok {
			a.up, a.upAt = up, at
		}
	}
}

// turnTo sets the nose and turns the up along with it.
func (a *attitude) turnTo(nose vec3, at time.Time) {
	if a.lean.up != (vec3{}) {
		if at.Sub(a.noseAt) > time.Second && angle(a.nose, nose) > 25 {
			a.lean = lean{}
		} else {
			a.lean.up = carry(a.lean.up, a.nose, nose)
		}
	}
	if a.up != (vec3{}) {
		if at.Sub(a.noseAt) > time.Second && angle(a.nose, nose) > 25 {
			a.up = vec3{} // turned while standing or strafing: the way there is unknown
		} else {
			a.up = carry(a.up, a.nose, nose)
		}
	}
	a.nose, a.noseAt = nose, at
}

func (a *attitude) sight(to vec3, off *[2]float64, at time.Time) {
	to = to.unit()
	nose := to
	if off != nil {
		b := a.basis(at)
		if b == nil {
			return // it is aside, but which side of the world that is, is unknown
		}
		sx, cx := math.Sincos(off[0] * math.Pi / 180)
		sy, cy := math.Sincos(off[1] * math.Pi / 180)
		seen := b.Forward.scale(cx * cy).add(b.Right.scale(sx * cy)).add(b.Up.scale(sy))
		nose = rotate(b.Forward, seen, to).unit()
	}
	a.turnTo(nose, at)
	a.sighted = at
}

// pushed looks which way the ship went after the key was pressed.
func (a *attitude) pushed(p vec3, at time.Time) {
	s := a.push
	t := at.Sub(s.since).Seconds()
	if t > 3 || at.Sub(a.sighted) > sightLasts {
		a.push = nil
		return
	}
	middle := s.nose.add(a.nose).unit()
	way := p.sub(s.from.add(s.speed.scale(t)))
	way = way.sub(middle.scale(way.dot(middle)))
	side, turned := way.length(), angle(s.nose, a.nose)
	// Turning bends the flight ahead too: that is no strafe.
	if turned > 20 || math.Abs(s.speed.dot(s.nose))*t*turned*math.Pi/360 > 0.3*math.Max(side, 5) {
		a.push = nil
		return
	}
	if t < 0.6 || side < 5 {
		return
	}
	axis := way.unit().scale(float64(s.right + s.up))
	if s.right != 0 {
		axis = axis.cross(middle)
	}
	a.up, a.upAt, a.push = carry(axis.unit(), middle, a.nose), at, nil
}

func (s *strafe) rolled(nose vec3) (vec3, bool) {
	side := s.side.length()
	turned := angle(s.nose, nose) * math.Pi / 180
	if side < 4 || turned*math.Abs(s.along)/2 > 0.3*side {
		return vec3{}, false
	}
	axis := s.side.unit().scale(float64(s.right + s.up))
	if s.right != 0 {
		axis = axis.cross(s.nose)
	}
	return carry(axis.unit(), s.nose, nose), true
}

func rotate(dir, from, to vec3) vec3 {
	axis := from.cross(to)
	k := 1 + from.dot(to)
	if k < 1e-6 {
		return dir
	}
	return dir.add(axis.cross(dir)).add(axis.cross(axis.cross(dir)).scale(1 / k)) // Rodrigues
}

// carry turns a direction across the nose as the nose turns.
func carry(dir, from, to vec3) vec3 {
	out := rotate(dir, from, to)
	return out.sub(to.scale(out.dot(to))).unit()
}

func (a *attitude) ahead(at time.Time) (vec3, bool) {
	return a.course, !a.flown.IsZero() && at.Sub(a.flown) < 500*time.Millisecond && at.Sub(a.bentAt) > settle
}

// basis is how the ship is turned, when it is known.
func (a *attitude) basis(at time.Time) *basis {
	if a.up == (vec3{}) || at.Sub(a.upAt) > upLasts || at.Sub(a.noseAt) > 8*time.Second {
		return nil
	}
	return &basis{Forward: a.nose, Right: a.nose.cross(a.up), Up: a.up}
}
