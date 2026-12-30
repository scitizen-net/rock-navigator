package main

import (
	"cmp"
	"slices"
	"time"
)

const leafLasts = 8 * time.Second // the list keeps its order while it is gone through

func contains(ids []int, id int) bool { return slices.Contains(ids, id) }

func (e *engine) byHand() bool { return e.guiding && !e.routing() }

// routing: the ship is led through all deposits.
func (e *engine) routing() bool { return e.guiding && len(e.route) > 0 }

func (e *engine) leaf(by int) {
	if e.routing() {
		e.advance(by)
		return
	}
	stops, now := slices.Clone(e.plan().Stops), e.now()
	at := -1
	if e.leafs == nil || now.Sub(e.leafAt) > leafLasts || !e.byHand() {
		if e.havePosition() {
			slices.SortStableFunc(stops, func(a, b stop) int { return cmp.Compare(a.Pos.distance(e.pos), b.Pos.distance(e.pos)) })
		}
		e.leafs = nil
		for _, s := range stops {
			e.leafs = append(e.leafs, s.Rocks)
		}
	}
	e.leafAt = now
	if e.byHand() && !e.toBase {
		at = slices.IndexFunc(e.leafs, func(ids []int) bool { return contains(ids, e.target) })
	}
	if at < 0 && by < 0 {
		at = len(e.leafs)
	}
	for at += by; at >= 0 && at < len(e.leafs); at += by {
		if id := e.stillThere(e.leafs[at]); id != 0 {
			e.choose(id)
			return
		}
	}
	e.stopRoute()
}

func (e *engine) stillThere(ids []int) int {
	for _, s := range e.plan().Stops {
		for _, id := range ids {
			if contains(s.Rocks, id) {
				return id
			}
		}
	}
	return 0
}

// goTo leads to one deposit.
func (e *engine) goTo(id int) {
	e.leafs = nil
	e.choose(id)
}

func (e *engine) choose(id int) {
	e.route = nil
	e.aimAt(id)
}

func (e *engine) aimAt(id int) {
	e.guiding, e.toBase, e.target, e.arrived, e.level, e.levelAt = true, false, id, false, levelNone, time.Time{}
	e.cache = nil
}

func (e *engine) startRoute() {
	e.stopRoute()
	for _, s := range e.plan().Stops {
		e.route = append(e.route, s.Rocks)
	}
	if len(e.route) > 0 {
		e.leg = 0
		e.aimAt(e.route[0][0])
		if e.havePosition() && len(e.route) > 1 && e.plan().Stops[0].Pos.distance(e.pos) < arriveMeters {
			e.advance(1)
		}
	}
}

// advance goes on to the next deposit of the route, or back by one.
func (e *engine) advance(by int) {
	for e.leg += by; e.leg >= 0 && e.leg < len(e.route); e.leg += by {
		if id := e.stillThere(e.route[e.leg]); id != 0 {
			e.aimAt(id)
			return
		}
	}
	e.stopRoute()
}

// goOn: the target is reached or gone.
func (e *engine) goOn() {
	if e.routing() {
		e.advance(1)
	} else {
		e.stopRoute()
	}
}

func (e *engine) stopRoute() {
	e.guiding, e.toBase, e.target, e.arrived, e.level = false, false, 0, false, levelNone
	e.route, e.leafs, e.cache = nil, nil, nil
}
