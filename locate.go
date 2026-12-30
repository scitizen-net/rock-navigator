package main

import "math"

// sample is one distance measured from a known ship position.
type sample struct {
	From     vec3    `json:"from"`
	Distance float64 `json:"distance"`
	Error    float64 `json:"error"`
	Dir      *vec3   `json:"dir,omitempty"`   // where the player looked, when known
	Loose    bool    `json:"loose,omitempty"` // Dir is only the ship's course
	Sure     bool    `json:"sure,omitempty"`  // another picture gave the same place
}

func locate(samples []sample) (vec3, float64) {
	samples = agreeing(samples)
	if len(samples) == 0 {
		return vec3{}, math.Inf(1)
	}
	var seen []sample
	for _, s := range samples {
		if s.Dir != nil {
			seen = append(seen, s)
		}
	}
	byDistance, distanceErr := multilaterate(samples)
	if len(seen) == 0 {
		return byDistance, distanceErr
	}
	// CamDir is printed in whole degrees: up to 0.5° off on each axis.
	var sum vec3
	weights, best := 0.0, math.Inf(1)
	for _, s := range seen {
		e := math.Max(2, s.Distance*0.015+s.Error)
		if s.Loose {
			e = math.Max(10, s.Distance*0.07+s.Error)
		}
		sum = sum.add(s.From.add(s.Dir.scale(s.Distance)).scale(1 / (e * e)))
		weights += 1 / (e * e)
		best = math.Min(best, e)
	}
	if distanceErr < best {
		return byDistance, distanceErr
	}
	return sum.scale(1 / weights), best
}

func (s sample) confirms(o sample) bool {
	if s.Distance < tooClose || o.Distance < tooClose {
		return false
	}
	slack := 5 + s.Error + o.Error
	if s.Dir != nil && o.Dir != nil && !s.Loose && !o.Loose {
		// The view is printed in whole degrees.
		p, q := s.From.add(s.Dir.scale(s.Distance)), o.From.add(o.Dir.scale(o.Distance))
		return p.distance(q) <= slack+0.025*math.Max(s.Distance, o.Distance)
	}
	way := s.From.distance(o.From)
	return math.Abs(s.Distance-o.Distance) <= way+slack && s.Distance+o.Distance >= way-slack
}

func elsewhere(a, b []sample) bool {
	apart := false
	for _, s := range a {
		for _, o := range b {
			if !s.Sure || s.Dir == nil || o.Dir == nil || s.Loose || o.Loose || s.From.distance(o.From) > 30 || min(s.Distance, o.Distance) < tooClose {
				continue
			}
			p, q := s.From.add(s.Dir.scale(s.Distance)), o.From.add(o.Dir.scale(o.Distance))
			if p.distance(q) <= 50+0.05*max(s.Distance, o.Distance) || angle(*s.Dir, *o.Dir) < 5 {
				return false // a distance is misread more often than a view
			}
			apart = true
		}
	}
	return apart
}

const tooClose = 20.0

func agreeing(samples []sample) []sample {
	var left []sample
	for _, s := range samples {
		if s.Distance >= tooClose {
			left = append(left, s)
		}
	}
	for len(left) > 1 {
		clashes, most := make([]int, len(left)), 0
		for i, a := range left {
			for j, b := range left[:i] {
				way, slack := a.From.distance(b.From), 25+a.Error+b.Error
				if math.Abs(a.Distance-b.Distance) > way+slack || a.Distance+b.Distance < way-slack {
					clashes[i]++
					clashes[j]++
					most = max(most, clashes[i], clashes[j])
				}
			}
		}
		if most == 0 {
			break
		}
		kept := left[:0:0] // two that clash equally are both in doubt
		for i, s := range left {
			if clashes[i] < most {
				kept = append(kept, s)
			}
		}
		left = kept
	}
	return left
}

func multilaterate(samples []sample) (vec3, float64) {
	n := float64(len(samples))
	origin := samples[0].From // keeps numbers small: coordinates reach 1e10 m
	var c vec3
	meanSq, noise := 0.0, 0.0
	for _, s := range samples {
		c = c.add(s.From.sub(origin).scale(1 / n))
		meanSq += s.Distance * s.Distance / n
		noise = math.Max(noise, s.Error)
	}
	noise += 0.5 // the position and the distance are not printed in the same instant
	var cov [3][3]float64
	spread := 0.0
	for _, s := range samples {
		p := s.From.sub(origin).sub(c)
		spread += p.dot(p) / n
		for i := range p {
			for j := range p {
				cov[i][j] += p[i] * p[j] / n
			}
		}
	}
	values, axes := eigen(cov)
	var along vec3
	known, errSq := 0, noise*noise
	mean := math.Sqrt(meanSq)
	for k := range axes {
		sigma := math.Sqrt(math.Max(0, values[k]))
		// Error of the coordinate along this axis.
		e := mean * noise / math.Max(sigma*math.Sqrt(n), 1e-9)
		if sigma < 3 || e > mean*0.4 {
			continue
		}
		top := 0.0
		for _, s := range samples {
			p := s.From.sub(origin).sub(c)
			top += p.dot(axes[k]) * (p.dot(p) - s.Distance*s.Distance)
		}
		along = along.add(axes[k].scale(top / (2 * n * values[k])))
		errSq += e * e
		known++
	}
	rest := meanSq - spread - along.dot(along)
	if known < 3 && rest > 0 {
		errSq += rest
	}
	return origin.add(c).add(along), math.Max(1, math.Sqrt(errSq))
}

// eigen decomposes a symmetric 3x3 matrix by Jacobi rotations.
func eigen(a [3][3]float64) (values [3]float64, axes [3]vec3) {
	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for step := 0; step < 60; step++ {
		p, q := 0, 1
		for _, pair := range [][2]int{{0, 2}, {1, 2}} {
			if math.Abs(a[pair[0]][pair[1]]) > math.Abs(a[p][q]) {
				p, q = pair[0], pair[1]
			}
		}
		if math.Abs(a[p][q]) < 1e-12*(1+math.Abs(a[0][0])+math.Abs(a[1][1])+math.Abs(a[2][2])) {
			break
		}
		theta := 0.5 * math.Atan2(2*a[p][q], a[q][q]-a[p][p])
		s, c := math.Sincos(theta)
		for k := 0; k < 3; k++ {
			x, y := a[k][p], a[k][q]
			a[k][p], a[k][q] = c*x-s*y, s*x+c*y
		}
		for k := 0; k < 3; k++ {
			x, y := a[p][k], a[q][k]
			a[p][k], a[q][k] = c*x-s*y, s*x+c*y
		}
		for k := 0; k < 3; k++ {
			x, y := v[k][p], v[k][q]
			v[k][p], v[k][q] = c*x-s*y, s*x+c*y
		}
	}
	for k := 0; k < 3; k++ {
		values[k] = a[k][k]
		axes[k] = vec3{v[0][k], v[1][k], v[2][k]}
	}
	return
}
