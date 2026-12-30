package main

import "math"

// levelBasis looks along a direction with the system's Z axis up.
func levelBasis(forward vec3) basis {
	f := forward.unit()
	r := f.cross(vec3{0, 0, 1})
	if r.length() < 1e-3 {
		r = vec3{1, 0, 0}
	}
	r = r.unit()
	return basis{f, r, r.cross(f)}
}

func (e *engine) setShard(shard string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.changeShard(shard)
}

func (k mapCamera) holds(p vec3, margin float64) bool {
	x, y, _ := k.view(p)
	return math.Abs(x-k.midX) <= (k.halfW-margin)*k.extent && math.Abs(y-k.midY) <= (k.halfH-margin)*k.extent
}
