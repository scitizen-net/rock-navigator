package main

import "math"

type vec3 [3]float64

func (a vec3) add(b vec3) vec3         { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec3) sub(b vec3) vec3         { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec3) scale(k float64) vec3    { return vec3{a[0] * k, a[1] * k, a[2] * k} }
func (a vec3) dot(b vec3) float64      { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec3) length() float64         { return math.Sqrt(a.dot(a)) }
func (a vec3) distance(b vec3) float64 { return a.sub(b).length() }
func (a vec3) cross(b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func (a vec3) unit() vec3 {
	n := a.length()
	if n == 0 {
		return vec3{}
	}
	return a.scale(1 / n)
}

// angle between two directions in degrees.
func angle(a, b vec3) float64 {
	return math.Atan2(a.cross(b).length(), a.dot(b)) * 180 / math.Pi
}

type basis struct {
	Forward vec3 `json:"forward"`
	Right   vec3 `json:"right"`
	Up      vec3 `json:"up"`
}

func camBasis(angles vec3) basis {
	sa, ca := math.Sincos(angles[0] * math.Pi / 180)
	sb, cb := math.Sincos(angles[1] * math.Pi / 180)
	sc, cc := math.Sincos(angles[2] * math.Pi / 180)
	return basis{
		Right:   vec3{cc * cb, sc * cb, -sb},
		Forward: vec3{cc*sb*sa - sc*ca, sc*sb*sa + cc*ca, cb * sa},
		Up:      vec3{cc*sb*ca + sc*sa, sc*sb*ca - cc*sa, cb * ca},
	}
}

// turnedFrom is how far one is turned from the other, in degrees.
func (b basis) turnedFrom(o basis) float64 {
	trace := b.Forward.dot(o.Forward) + b.Right.dot(o.Right) + b.Up.dot(o.Up)
	return math.Acos(math.Max(-1, math.Min(1, (trace-1)/2))) * 180 / math.Pi
}

// toward is part k of the way from one to the other.
func (b basis) toward(o basis, k float64) basis {
	f := b.Forward.scale(1 - k).add(o.Forward.scale(k)).unit()
	r := b.Right.scale(1 - k).add(o.Right.scale(k))
	r = r.sub(f.scale(r.dot(f))).unit()
	if f == (vec3{}) || r == (vec3{}) {
		return o
	}
	return basis{f, r, r.cross(f)}
}

// offset gives how far right and up a direction is, in degrees.
func (b basis) offset(dir vec3) (right, up float64) {
	d := dir.unit()
	x, y, z := d.dot(b.Right), d.dot(b.Forward), d.dot(b.Up)
	return math.Atan2(x, y) * 180 / math.Pi, math.Atan2(z, math.Hypot(x, y)) * 180 / math.Pi
}

func (b basis) toOffset(right, up float64) vec3 {
	sr, cr := math.Sincos(right * math.Pi / 180)
	su, cu := math.Sincos(up * math.Pi / 180)
	return b.Forward.scale(cu * cr).add(b.Right.scale(cu * sr)).add(b.Up.scale(su))
}
