package main

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
)

const (
	labelEvery   = 700 * time.Millisecond
	labelLasts   = 2200 * time.Millisecond // debris hides the name now and then
	labelTurn    = 1.8                     // degrees the view may turn before the mark is in a wrong place
	knownFrom    = 3000.0                  // metres; closer the player sees for himself
	knownWithin  = 1000.0                  // metres, along the way there and beside it
	markerToRock = 0.0306                  // the distance is printed so much of the height under the mark itself
)

// rockLabel is one such name on the picture, in pixels.
type rockLabel struct {
	ore      string // its key
	distance float64
	x, y     float64 // of the distance
	right    float64 // where the name ends
	row      float64 // and its middle
}

type knownMark struct {
	X, Y float64
	at   time.Time
	view basis
}

func oreIn(name string) string {
	word := strings.TrimLeft(strings.ToUpper(name), " .,:;-_+*'\"«»")
	if i := strings.IndexFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && r != ' ' }); i >= 0 {
		word = word[:i] // "RAWICE.+3"
	}
	if word = strings.TrimSpace(word); len(word) < 3 {
		return ""
	}
	var found []string
	for _, m := range minerals {
		key := oreKey(m)
		if key == word {
			return key
		}
		if len(word) >= 4 && strings.Contains(key, word) && !slices.Contains(found, key) {
			found = append(found, key)
		}
	}
	if len(found) > 0 {
		if len(found) == 1 {
			return found[0]
		}
		return ""
	}
	if m, ok := mineralName(word); ok {
		return oreKey(m)
	}
	return ""
}

// findLabels gives the ores with a distance under them.
func findLabels(words wordList) (out []rockLabel) {
	for _, m := range findMarkers(words) {
		if m.Distance <= 0 {
			continue
		}
		var row wordList
		for _, w := range words {
			if dy := m.Y - w.cy(); dy > w.H*0.6 && dy < w.H*3.2 && w.X < m.X+w.H*8 && w.X+w.W > m.X-w.H*8 {
				row = append(row, w)
			}
		}
		slices.SortFunc(row, func(a, b ocrWord) int { return int(math.Copysign(1, a.X-b.X)) })
		best, off := rockLabel{}, math.Inf(1)
		for _, w := range row {
			ore := oreIn(w.Text)
			if ore == "" || math.Abs(w.cx()-m.X) >= off {
				continue
			}
			off = math.Abs(w.cx() - m.X)
			best = rockLabel{ore, m.Distance, m.X, m.Y, w.X + w.W, w.cy()}
			for _, next := range row { // "+ 3"
				if strings.Trim(next.Text, "+0123456789") == "" && next.X >= best.right && next.X-best.right < w.H*1.5 && math.Abs(next.cy()-w.cy()) < w.H {
					best.right = next.X + next.W
				}
			}
		}
		if best.ore != "" {
			out = append(out, best)
		}
	}
	return out
}

// labelDue tells whether it is time to look for such a name.
func (s *screenReader) labelDue(at time.Time) bool {
	return s.ocr != nil && s.panel == nil && at.Sub(s.lastLabel) >= labelEvery && s.engine.wantsLabel()
}

func (s *screenReader) readLabels(img *image.RGBA, at time.Time) {
	s.lastLabel = at
	s.labelTry++
	w, h := float64(img.Rect.Dx()), float64(img.Rect.Dy())
	x, y := w/2, h/2+h*0.03
	if s.label != nil {
		x, y = s.label.x, s.label.y
	}
	area := func(left, up, down float64) image.Rectangle {
		return image.Rect(int(x-left*h), int(y-up*h), int(x+left*h), int(y+down*h))
	}
	words, _ := s.words(img, area(0.16, 0.06, 0.06), 2, false)
	labels := findLabels(words)
	if len(labels) == 0 && s.labelTry%2 == 0 { // not where the player looks: wider
		k := 2
		_, less := s.ocr.(lessSure)
		if less {
			k = 1
		}
		x, y = w/2, h/2
		words, _ = s.words(img, area(0.36, 0.22, 0.26), k, less)
		labels = findLabels(words)
	}
	s.label = nil
	if len(labels) > 0 {
		l := slices.MinFunc(labels, func(a, b rockLabel) int {
			return int(math.Copysign(1, math.Hypot(a.x-w/2, a.y-h/2)-math.Hypot(b.x-w/2, b.y-h/2)))
		})
		s.label = &l
		s.engine.takeLabel(l, w, h, at)
	}
}

func (e *engine) wantsLabel() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return !e.guiding && e.view != nil && e.havePosition() && e.db.Settings.Overlay
}

// takeLabel compares what the scanner names with the map.
func (e *engine) takeLabel(l rockLabel, w, h float64, at time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.known = nil
	if e.view == nil || !e.havePosition() || l.distance < knownFrom {
		return
	}
	focal := h / 2 / math.Tan(e.sees()*math.Pi/360)
	x, y := l.x-w/2, h/2-l.y+h*markerToRock
	way := e.view.toOffset(math.Atan2(x, focal)*180/math.Pi, math.Atan2(y, math.Hypot(x, focal))*180/math.Pi)
	if e.recorded(l.ore, way, l.distance) {
		e.known = &knownMark{l.right - w/2, l.row - h/2, at, *e.view}
	}
}

func (e *engine) recorded(ore string, way vec3, distance float64) bool {
	for _, m := range e.db.Maps {
		if e.foreign(m.Shard) {
			continue
		}
		for _, r := range m.Rocks {
			to := r.Pos.sub(e.pos)
			along := to.dot(way)
			if r.Done || along <= 0 || math.Abs(to.length()-distance) > knownWithin || to.sub(way.scale(along)).length() > knownWithin {
				continue
			}
			if oreKey(r.Name) == ore {
				return true
			}
			for name := range r.resources() {
				if oreKey(name) == ore {
					return true
				}
			}
		}
	}
	return false
}

// knownNow is the mark while it is in its place.
func (e *engine) knownNow() *knownMark {
	k := e.known
	if k == nil || e.guiding || e.view == nil || e.now().Sub(k.at) > labelLasts || e.view.turnedFrom(k.view) > labelTurn {
		return nil
	}
	return k
}

func drawKnown(scale float64) *image.RGBA {
	const size, height = 13.0, 64.0
	word := tr("Разведан")
	width := math.Ceil(newCanvas(1, 1, scale).measure(size, true, word) + 20)
	c := newCanvas(int(width), height, scale)
	x, y, green := width/2, height/2-10, levelColor[levelGood]
	c.disc(x, y, 12, color.NRGBA{0, 0, 0, 130})
	c.ring(x, y, 10, 2.2, green)
	c.line(x-4.6, y+0.4, x-1.2, y+3.9, 2.4, green)
	c.line(x-1.2, y+3.9, x+5, y-3.6, 2.4, green)
	c.label(x, y+27, size, true, 1, green, word)
	return c.img
}

// beside is where the middle of that picture goes: right of the name.
func (k knownMark) beside(pic *image.RGBA, scale float64) image.Point {
	return image.Pt(int(math.Round(k.X+6*scale))+pic.Rect.Dx()/2, int(math.Round(k.Y+10*scale)))
}
