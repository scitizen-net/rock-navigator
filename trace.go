package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const traceSize = 5 << 20

// trace is called with the engine locked, at every position read.
func (e *engine) trace(at time.Time) {
	k, g := e.turned.held, e.guidance()
	defer func() { e.mouse = [2]float64{} }()
	e.traced = fmt.Appendf(e.traced, "%s pos %.1f %.1f %.1f vel %.1f %.1f %.1f strafe %d %d ahead %v back %v roll %v nose %.2f %.2f %.2f side %v up %.2f %.2f %.2f lean %.2f %.2f %.2f mouse %.0f %.0f map %.2f hand %v target %d to %.0f off %.1f view %v radius %.0f\n",
		at.Format("2006-01-02 15:04:05.000"), e.pos[0], e.pos[1], e.pos[2], e.velocity[0], e.velocity[1], e.velocity[2],
		k.Right, k.Up, k.Forward, k.Back, k.Roll, e.turned.nose[0], e.turned.nose[1], e.turned.nose[2], e.turned.up != vec3{}, e.turned.up[0], e.turned.up[1], e.turned.up[2], e.turned.lean.up[0], e.turned.lean.up[1], e.turned.lean.up[2], e.mouse[0], e.mouse[1], e.heading, e.byHand(), e.target, g.Distance, g.Angle, e.view != nil, e.radius)
}

// keepTrace writes what was collected.
func (e *engine) keepTrace() {
	e.mu.Lock()
	lines := e.traced
	e.traced = nil
	e.mu.Unlock()
	if len(lines) == 0 {
		return
	}
	path := filepath.Join(e.dir, "flight.log")
	if i, err := os.Stat(path); err == nil && i.Size() > traceSize {
		os.Rename(path, filepath.Join(e.dir, "flight-old.log"))
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(lines)
}
