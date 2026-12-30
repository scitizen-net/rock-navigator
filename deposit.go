package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	closesAfter   = 5 * time.Minute  // from then on a deposit takes no new rocks
	depositWithin = 1000.0           // metres around its rocks
	smallestRock  = 9.0              // SCU: of 64 whole rocks none had less than 12.8, no piece more than 5.1
	undoFor       = 10 * time.Second // the key pressed again brings the deposit back
)

var errNoDeposit = told("рядом нет месторождений")

type removed struct {
	At    time.Time
	Map   *place
	Title string
	Rocks []*rock
}

// deposits groups rocks into stops.
func (e *engine) deposits(rocks []*rock) []cluster {
	apart, order := map[int][]spot{}, []int{}
	for _, r := range rocks {
		if apart[r.Apart] == nil {
			order = append(order, r.Apart)
		}
		apart[r.Apart] = append(apart[r.Apart], spot{r.ID, r.Pos, r.Err, r.title()})
	}
	var out []cluster
	for _, k := range order {
		out = append(out, groupSpots(apart[k], clusterMeters)...)
	}
	return out
}

func (e *engine) closed(m *place, at time.Time) map[int]bool {
	first := map[int]time.Time{}
	for _, r := range m.Rocks {
		if r.Mass > 0 || len(r.Parts) > 0 {
			first[r.ID] = r.First
		}
	}
	out := map[int]bool{}
	for _, c := range e.deposits(m.Rocks) {
		if slices.ContainsFunc(c.Rocks, func(id int) bool { t, ok := first[id]; return ok && at.Sub(t) >= closesAfter }) {
			for _, id := range c.Rocks {
				out[id] = true
			}
		}
	}
	return out
}

func (e *engine) notNew(o *observation, s scanResult, at time.Time) string {
	if o.extracted*4 > o.reads {
		return "extraction mode" // small enough to be sucked in
	}
	p, err := o.place()
	m := e.mapNear(p)
	if m == nil {
		return ""
	}
	away := func(r *rock) float64 { return r.Pos.distance(p) }
	if good := agreeing(o.samples); len(good) > 0 && err > 150 {
		// It is known how far it is but not on which side.
		x := good[len(good)-1]
		away = func(r *rock) float64 { return math.Abs(r.Pos.distance(x.From) - x.Distance) }
	}
	var nearest *rock
	for _, r := range m.Rocks {
		if nearest == nil || away(r) < away(nearest) {
			nearest = r
		}
	}
	if nearest != nil && away(nearest) <= depositWithin && e.closed(m, at)[nearest.ID] {
		return "the deposit is closed"
	}
	for _, r := range m.Rocks {
		if (r.Pos.distance(p) <= depositWithin || r.Pos.distance(o.from) <= depositWithin) && s.pieceOf(r) {
			return fmt.Sprintf("a piece of rock %d", r.ID)
		}
	}
	return ""
}

func (s scanResult) pieceOf(r *rock) bool {
	if s.Mass <= 0 || s.Mass >= r.Mass {
		return false
	}
	size := s.SCU
	if size < 0 && r.SCU > 0 { // not read: they are about equally dense
		size = s.Mass * r.SCU / r.Mass
	}
	if size < 0 || size >= smallestRock {
		return false
	}
	ores := 0
	for _, p := range s.Parts {
		if p.Name == "INERT MATERIALS" {
			continue
		}
		if ores++; !slices.ContainsFunc(r.Parts, func(q part) bool {
			return mineralKey(q.Name) == mineralKey(p.Name) && (q.Quality == p.Quality || q.Quality < 0 || p.Quality < 0)
		}) {
			return false
		}
	}
	return ores > 0 || s.Name != "" && mineralKey(s.Name) == mineralKey(r.Name)
}

func (e *engine) keepApart(m *place, r *rock, at time.Time) {
	closed, limit := e.closed(m, at), clusterMeters
	beside, open := false, (*rock)(nil)
	for _, x := range m.Rocks {
		if d := x.Pos.distance(r.Pos); d >= limit {
			continue
		} else if closed[x.ID] {
			beside = true
		} else if open == nil || d < open.Pos.distance(r.Pos) {
			open = x
		}
	}
	switch {
	case open != nil && (open.Apart != 0 || !beside):
		r.Apart = open.Apart
	case beside:
		r.Apart = r.ID
		if open == nil {
			return
		}
		for _, c := range e.deposits(m.Rocks) {
			for _, x := range m.Rocks {
				if contains(c.Rocks, open.ID) && contains(c.Rocks, x.ID) {
					x.Apart = r.ID
				}
			}
		}
	}
}

func (e *engine) takeOff() error {
	at := e.now()
	if u := e.undo; u != nil && at.Sub(u.At) < undoFor && slices.Contains(e.db.Maps, u.Map) {
		u.Map.Rocks = append(u.Map.Rocks, u.Rocks...)
		e.undo, e.noteAt, e.note = nil, at, note{tr("Удаление отменено"), u.Title}
		e.obs = nil
		e.changed()
		e.sound("saved")
		logLine(fmt.Sprintf("deposit of %d rocks brought back", len(u.Rocks)))
		return nil
	}
	if !e.havePosition() {
		return errNoPosition
	}
	m := e.mapNear(e.pos)
	if m == nil {
		return errNoDeposit
	}
	var nearest *rock
	for _, r := range m.Rocks { // only of those the map shows
		if e.db.Settings.Filter.passes(r) && (nearest == nil || r.Pos.distance(e.pos) < nearest.Pos.distance(e.pos)) {
			nearest = r
		}
	}
	if nearest == nil || nearest.Pos.distance(e.pos) > depositWithin {
		return errNoDeposit
	}
	e.dropUndo()
	d := &removed{At: at, Map: m}
	var left []*rock
	for _, c := range e.deposits(m.Rocks) {
		if !contains(c.Rocks, nearest.ID) {
			continue
		}
		d.Title = e.stopTitle(m, c.Rocks)
		for _, r := range m.Rocks {
			if contains(c.Rocks, r.ID) {
				d.Rocks = append(d.Rocks, r)
			} else {
				left = append(left, r)
			}
		}
	}
	m.Rocks = left
	if e.guiding && slices.ContainsFunc(d.Rocks, func(r *rock) bool { return r.ID == e.target }) {
		e.cache = nil
		e.goOn()
	}
	e.undo, e.noteAt, e.obs, e.lastScan = d, at, nil, 0
	e.note = note{tr("Месторождение удалено"), tr("нажмите ещё раз для отмены")}
	e.changed()
	e.sound("done")
	logLine(fmt.Sprintf("deposit of %d rocks removed", len(d.Rocks)))
	return nil
}

func (e *engine) dropImages(rocks ...*rock) {
	for _, r := range rocks {
		if imageName.MatchString(r.Image) {
			os.Remove(filepath.Join(e.dir, "images", r.Image))
		}
	}
}

func (e *engine) dropUndo() {
	if e.undo != nil {
		e.dropImages(e.undo.Rocks...)
		e.undo = nil
	}
}

func (e *engine) endUndo() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.undo != nil && e.now().Sub(e.undo.At) >= undoFor {
		e.dropUndo()
	}
}

func (e *engine) close() {
	e.mu.Lock()
	e.dropUndo()
	e.mu.Unlock()
	e.save()
}

// note is what the overlay says about a key.
type note struct{ Head, Rock string }

// refuse tells over the game why a key did nothing.
func (e *engine) refuse(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var n note
	n.Head, n.Rock, _ = strings.Cut(err.Error(), ": ")
	if errors.Is(err, errNoPosition) {
		n = note{tr("Нет координат"), "r_DisplayInfo 2"}
	} else if first := []rune(n.Head); len(first) > 0 {
		n.Head = strings.ToUpper(string(first[:1])) + string(first[1:])
	}
	e.note, e.noteAt = n, e.now()
}

func (e *engine) noteNow() *note {
	lasts := toldFor
	if e.undo != nil && e.undo.At.Equal(e.noteAt) {
		lasts = undoFor
	}
	if e.note.Head == "" || e.now().Sub(e.noteAt) >= lasts {
		return nil
	}
	n := e.note
	return &n
}
