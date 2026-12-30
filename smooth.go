package main

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"time"
)

const viewEvery = 50 * time.Millisecond

type gaze struct {
	view    *basis
	at      time.Time
	doubt   *basis // far from the last one
	doubtAt time.Time
}

func (g *gaze) take(b basis, at time.Time) {
	const leap, holds = 40.0, 200 * time.Millisecond
	if g.view != nil && at.Sub(g.at) < time.Second && b.turnedFrom(*g.view) > leap {
		if g.doubt == nil || b.turnedFrom(*g.doubt) > leap {
			g.doubt, g.doubtAt = &b, at
		}
		if at.Sub(g.doubtAt) < holds { // a digit misread, as a rule
			return
		}
	}
	g.view, g.at, g.doubt = &b, at, nil
}

// seen is the view for drawing: the newest one there is.
func (e *engine) seen() *basis {
	if e.view != nil && e.gaze.view != nil && e.gaze.at.After(e.viewAt) {
		return e.gaze.view
	}
	return e.view
}

type glide struct {
	pos    vec3
	course vec3 // where it flies, without steps
	at     time.Time
}

func (g *glide) move(pos, velocity vec3, posAt, now time.Time) vec3 {
	const leap = 3000 // metres: not flown, but read anew
	age := math.Max(0, math.Min(1, now.Sub(posAt).Seconds()))
	to := pos.add(velocity.scale(age))
	dt := now.Sub(g.at).Seconds()
	if g.at.IsZero() || dt < 0 || dt > 1 || to.distance(g.pos) > leap {
		*g = glide{to, velocity, now}
		return to
	}
	g.pos = g.pos.add(velocity.scale(dt))
	g.pos = g.pos.add(to.sub(g.pos).scale(1 - math.Exp(-dt/0.25)))
	g.course = g.course.add(velocity.sub(g.course).scale(1 - math.Exp(-dt/0.2)))
	g.at = now
	return g.pos
}

func (p *program) watchView() {
	var screen screenCopy
	var spent time.Duration
	reads, told := 0, time.Now()
	for ; ; time.Sleep(viewEvery) {
		guard("view", func() {
			g := p.currentGame()
			p.mu.Lock()
			row := p.viewRow
			p.mu.Unlock()
			if !g.active || g.area.Empty() || row.size == 0 {
				return
			}
			at, area := time.Now(), row.area.Add(g.area.Min)
			img, err := screen.take(area)
			if err != nil {
				return // told by watchScreen
			}
			p.own.hide(img, area.Min, at)
			strip := whiteness(img)
			if angles, _, _, _ := readView(&strip, row.size); angles != nil {
				p.engine.mu.Lock()
				p.engine.gaze.take(camBasis(*angles), at)
				p.engine.mu.Unlock()
			}
			reads, spent = reads+1, spent+time.Since(at)
			if at.Sub(told) >= time.Minute {
				logLine(fmt.Sprintf("view read %d times, %.1f ms each", reads, spent.Seconds()*1000/float64(reads)))
				reads, spent, told = 0, 0, at
			}
		})
	}
}

// textRow is a row of the game's text in its window; size 0 is none.
type textRow struct {
	area image.Rectangle
	size float64
}

// viewStrip is where the view is printed in a window of this size.
func (s *screenReader) viewStrip(window image.Point) textRow {
	if s.viewRow == 0 || s.size == 0 {
		return textRow{}
	}
	all := debugArea(window.X, window.Y)
	return textRow{image.Rect(all.Min.X, all.Min.Y+s.viewRow-3, all.Max.X, all.Min.Y+s.viewRow+int(s.size*1.6)+3).Intersect(all), s.size}
}

func unchanged(now, before *image.RGBA) *image.RGBA {
	if now != nil && before != nil && now.Rect == before.Rect && bytes.Equal(now.Pix, before.Pix) {
		return before
	}
	return now
}
