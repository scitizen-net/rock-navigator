package main

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"time"

	xdraw "golang.org/x/image/draw"
)

type screenReader struct {
	engine *engine
	ocr    textReader // nil when Windows has no text recognition

	size      float64 // font size of the r_DisplayInfo text
	sizeTry   int
	textTry   int
	lastText  time.Time
	misses    int
	lastAll   time.Time
	bottom    int // rows with positions end here
	viewRow   int // where the view direction is printed
	shardRow  int // and the shard
	toldMiss  time.Time
	panel     *panelPlace
	lost      int
	lastFind  time.Time
	scale     image.Rectangle // where the LASER RANGE scale was
	scaleTry  int             // pictures in a row without it
	lastLabel time.Time
	labelTry  int
	label     *rockLabel // where the last one was
	unfound   int        // searches in a row without a panel
	lastScan  time.Time
	told      time.Time
	gate      gate
	frames    int // since told
	located   int
	scans     int
}

func (s *screenReader) tell(at time.Time) {
	if s.told.IsZero() {
		s.told = at.Add(-50 * time.Second) // the first time sooner
	}
	if at.Sub(s.told) >= time.Minute {
		logLine(fmt.Sprintf("pictures %d, with coordinates %d, scans %d", s.frames, s.located, s.scans))
		s.told, s.frames, s.located, s.scans = at, 0, 0, 0
	}
}

const (
	positionEvery = 250 * time.Millisecond
	scanEvery     = 350 * time.Millisecond
	searchEvery   = 1500 * time.Millisecond
	allEvery      = 3 * time.Second
	textEvery     = 2 * time.Second
	rushing       = 500.0 // m/s
)

// wantsWhole tells whether this frame should be the whole window.
func (s *screenReader) wantsWhole(at time.Time) bool {
	if s.ocr == nil {
		return false
	}
	if s.panel != nil {
		return at.Sub(s.lastScan) >= scanEvery
	}
	return s.searchDue(at) || s.labelDue(at)
}

func (s *screenReader) searchDue(at time.Time) bool {
	return at.Sub(s.lastFind) >= searchEvery && s.engine.speed() < rushing
}

func (s *screenReader) take(img *image.RGBA, whole bool, at time.Time) {
	text := img
	if whole {
		text = cropRGBA(img, debugArea(img.Rect.Dx(), img.Rect.Dy()))
	}
	r := s.readText(text, at)
	s.frames++
	if r.OK {
		s.located++
	}
	if whole && s.ocr != nil {
		var ship *vec3
		if r.OK && r.Verified {
			ship = &r.Pos
		}
		if s.panel != nil || s.searchDue(at) {
			s.readScanner(img, ship, at)
		}
		if s.labelDue(at) {
			s.readLabels(img, at)
		}
	}
}

func (s *screenReader) readText(img *image.RGBA, at time.Time) debugReading {
	if s.size == 0 {
		s.size = debugSizes[0]
	}
	var r debugReading
	if at.Sub(s.lastAll) < allEvery && s.bottom > 0 {
		// The rows stay where they are, so only they are read.
		r = readDebugText(cropRGBA(img, image.Rect(0, 0, img.Rect.Dx(), s.bottom)), s.size, false)
		if s.viewRow > 0 {
			strip := whiteness(cropRGBA(img, image.Rect(0, s.viewRow-3, img.Rect.Dx(), s.viewRow+int(s.size*1.6)+3)))
			var text string
			if r.View, r.FOV, _, text = readView(&strip, s.size); text == "" {
				s.lastAll = time.Time{} // it moved
			}
		}
		if s.shardRow > 0 && !s.engine.shardSettled() {
			strip := whiteness(cropRGBA(img, image.Rect(0, s.shardRow-3, img.Rect.Dx(), s.shardRow+int(s.size*1.6)+3)))
			r.shard, _ = readShard(&strip, s.size)
		}
	}
	if !r.OK {
		r = readDebugText(img, s.size, true)
		s.lastAll, s.bottom, s.viewRow, s.shardRow = at, r.bottom, r.viewRow, r.shardRow
	}
	if r.OK {
		s.misses = 0
	} else if s.misses++; s.misses > 12 {
		// Nothing for three seconds: perhaps the text is larger here.
		s.sizeTry++
		if other := debugSizes[s.sizeTry%len(debugSizes)]; other != s.size {
			if try := readDebugText(img, other, true); try.OK {
				s.size, s.misses, s.bottom, s.viewRow, s.shardRow, r = other, 0, try.bottom, try.viewRow, try.shardRow, try
			}
		}
	}
	if !r.OK && at.Sub(s.lastText) >= textEvery {
		s.lastText = at
		for _, size := range []float64{s.size, debugSizes[s.textTry%len(debugSizes)]} {
			if r.printed = r.printed || textPrinted(img, size); r.printed {
				break
			}
		}
		if !r.printed {
			s.textTry++
		}
	}
	if r.OK && !s.gate.lets(r.Pos, at) {
		r.OK = false
	}
	if !s.engine.takeReading(r, at) {
		r.OK = false
	}
	return r
}

func enlarge(src *image.RGBA, k int) *image.RGBA { return resize(src, float64(k)) }

func resize(src *image.RGBA, k float64) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, int(math.Round(float64(src.Rect.Dx())*k)), int(math.Round(float64(src.Rect.Dy())*k))))
	xdraw.CatmullRom.Scale(out, out.Rect, src, src.Rect, draw.Src, nil)
	return out
}

// brightest makes coloured text (yellow, red, green) equally visible.
func brightest(src *image.RGBA) *image.RGBA {
	out := image.NewRGBA(src.Rect)
	for i := 0; i+3 < len(src.Pix); i += 4 {
		v := max(src.Pix[i], src.Pix[i+1], src.Pix[i+2])
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = v, v, v, 255
	}
	return out
}

func (s *screenReader) words(img *image.RGBA, area image.Rectangle, k int, plain bool) (wordList, error) {
	if plain {
		return s.wordsOf(img, area, k, brightest)
	}
	return s.wordsOf(img, area, k, nil)
}

func (s *screenReader) wordsOf(img *image.RGBA, area image.Rectangle, k int, filter func(*image.RGBA) *image.RGBA) (wordList, error) {
	area = area.Intersect(img.Rect)
	if area.Dx() < 20 || area.Dy() < 10 {
		return nil, nil
	}
	crop := cropRGBA(img, area)
	if filter != nil {
		crop = filter(crop)
	}
	if k > 1 {
		crop = enlarge(crop, k)
	}
	found, err := s.ocr.Read(crop)
	for i := range found {
		w := &found[i]
		w.X, w.Y = w.X/float64(k)+float64(area.Min.X), w.Y/float64(k)+float64(area.Min.Y)
		w.W, w.H = w.W/float64(k), w.H/float64(k)
	}
	return found, err
}

func (p panelPlace) rect() image.Rectangle {
	return image.Rect(int(p.Left-p.Row), int(p.Top-p.Row), int(p.Right+p.Row), int(p.Bottom+p.Row))
}

func (s *screenReader) readScanner(img *image.RGBA, ship *vec3, at time.Time) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if s.panel == nil {
		s.lastFind = at
		view := image.Rect(w*12/100, h*8/100, w*88/100, h*92/100)
		words, err := s.words(img, view, 1, false)
		if err != nil {
			logLine("ocr: " + err.Error())
			return
		}
		p, ok := findPanel(words)
		if !ok {
			// Failing to read a panel says nothing: small debris flies over it.
			if s.unfound++; s.unfound >= 2 {
				s.engine.panelGone()
			}
			return
		}
		s.panel, s.lost, s.unfound = &p, 0, 0
	}
	s.lastScan = at
	result, place, ok := s.readPanel(img, *s.panel)
	if !ok {
		if s.lost++; s.lost >= 4 {
			s.panel = nil
		}
		return
	}
	s.panel, s.lost = &place, 0
	s.scans++
	cx, cy := float64(w)/2, float64(h)/2
	reach := float64(h) * 0.26
	middle := image.Rect(int(cx-reach*1.4), int(cy-reach), int(cx+reach*1.4), int(cy+reach))
	words, _ := s.words(img, middle, 2, false)
	var found *marker
	centred := false
	laser, pointed := s.readLaser(img, words, float64(h))
	beside := func(m marker) bool { return pointed && math.Abs(m.Distance-laser.Distance) > laserError+10 }
	markers := findMarkers(words)
	_, less := s.ocr.(lessSure)
	if m, ok := readDistance(img, float64(h)); ok && !beside(m) {
		markers = []marker{m} // compared with samples it is read more surely
	} else if less && !pointed {
		x, y := cx, cy+float64(h)*0.025
		if m, ok := rockMarker(markers, result.Name, cx, cy, reach); ok {
			x, y = m.X, m.Y
		}
		markers = s.closer(img, x, y, float64(h)/1440)
	}
	if _, ok := rockMarker(markers, result.Name, cx, cy, reach); !ok && !pointed {
		near := image.Rect(int(cx-reach*0.7), int(cy-reach*0.5), int(cx+reach*0.7), int(cy+reach*0.5))
		for _, plain := range []bool{false, true} {
			if less {
				break
			}
			again, _ := s.words(img, near, 3, plain)
			markers = findMarkers(again)
			if _, ok = rockMarker(markers, result.Name, cx, cy, reach); ok {
				break
			}
		}
		if !ok && !pointed && at.Sub(s.toldMiss) > 30*time.Second {
			s.toldMiss = at
			logLine(fmt.Sprintf("distance to the rock not read: %q", words.text()))
		}
	}
	if m, ok := rockMarker(markers, result.Name, cx, cy, reach); ok && !beside(m) {
		found = &m
		s.engine.mu.Lock()
		focal := cy / math.Tan(s.engine.sees()*math.Pi/360)
		s.engine.mu.Unlock()
		x, y := m.X-cx, cy-m.Y+float64(h)*markerToRock
		m.Off = &[2]float64{math.Atan2(x, focal) * 180 / math.Pi, math.Atan2(y, math.Hypot(x, focal)) * 180 / math.Pi}
		centred = math.Hypot(m.X-cx, m.Y-cy) < float64(h)*0.07
	}
	if found == nil && pointed {
		found, centred = &laser, true // the laser points where the pilot looks
	}
	s.engine.takeScan(result, found, ship, centred, cropRGBA(img, place.rect()), at)
}

func (s *screenReader) closer(img *image.RGBA, x, y, scale float64) []marker {
	seen := map[float64]int{}
	for i, by := range [][2]float64{{0, 0}, {0, 0}, {50, 0}, {-50, 0}, {0, 35}, {0, -35}} {
		px, py := x+by[0]*scale, y+by[1]*scale
		piece := image.Rect(int(px-120*scale), int(py-60*scale), int(px+120*scale), int(py+60*scale))
		words, err := s.words(img, piece, 2, i%2 == 1)
		if err != nil {
			return nil
		}
		for _, m := range findMarkers(words) {
			if seen[m.Distance]++; seen[m.Distance] == 2 && m.Distance > 0 {
				return []marker{m}
			}
		}
	}
	return nil
}

// readPanel reads the panel and looks again at what was missed.
func (s *screenReader) readPanel(img *image.RGBA, near panelPlace) (scanResult, panelPlace, bool) {
	words, err := s.words(img, near.rect(), 2, false)
	if err != nil {
		return scanResult{}, near, false
	}
	p, ok := findPanel(words)
	if !ok {
		return scanResult{}, near, false
	}
	r := parsePanel(words, p)
	if r.Mass < 0 || r.Resistance < 0 || r.Instability < 0 || !exact(total(r.Parts)) || r.qualityMissing() {
		rows := panelShares(words, p)
		second, _ := s.words(img, near.rect(), 2, true)
		if q, ok := findPanel(second); ok {
			r = fillGaps(r, parsePanel(second, q))
			rows = joinRows(img, rows, panelShares(second, q), p.Row)
		}
		if !exact(total(r.Parts)) {
			parts, ok := s.readShares(img, p, rows)
			if all := withLost(rows, p); !ok && len(all) > len(rows) {
				rows = all
				parts, ok = s.readShares(img, p, rows)
			}
			if !ok {
				parts, ok = guessShares(rows)
			}
			if ok {
				r.Parts = parts
			}
		} else if len(rows) == len(r.Parts) {
			for i, x := range rows {
				if x.part.Quality >= 0 {
					r.Parts[i].Quality = x.part.Quality
				}
			}
		}
	}
	if n, sure := readMassAt(img, massArea(p), p.Row); sure > 0.75 && r.Mass > 0 && len(number(float64(n))) > len(number(r.Mass)) {
		r.Mass = s.wholeMass(img, p, len(number(float64(n))))
	}
	if r.Resistance < 0 {
		if v, ok := readPercentAt(img, p.resistanceValue()); ok {
			r.Resistance = float64(v)
		}
	}
	return r, p, true
}

func (s *screenReader) wholeMass(img *image.RGBA, p panelPlace, digits int) float64 {
	for _, k := range []int{2, 3, 4} {
		for _, plain := range []bool{false, true} {
			words, err := s.words(img, massArea(p), k, plain)
			if err != nil {
				return -1
			}
			for _, w := range words {
				if v, ok := parseNumber(w.Text); ok && v == math.Trunc(v) && len(number(v)) == digits {
					return v
				}
			}
		}
	}
	return -1
}

// resistanceValue is the right end of the resistance row.
func (p panelPlace) resistanceValue() image.Rectangle {
	return image.Rect(int(p.Left+p.Row*6.3), int(p.MassY+p.Row*0.5), int(p.Right-p.Row*0.6), int(p.MassY+p.Row*1.5))
}

func (s scanResult) qualityMissing() bool {
	for _, p := range s.Parts {
		if p.Quality < 0 {
			return true
		}
	}
	return false
}

func fillGaps(a, b scanResult) scanResult {
	if a.Name == "" {
		a.Name = b.Name
	}
	a.Extraction = a.Extraction || b.Extraction
	if a.Mass < 0 {
		a.Mass = b.Mass
	}
	if a.Resistance < 0 {
		a.Resistance = b.Resistance
	}
	if a.Instability < 0 {
		a.Instability = b.Instability
	}
	if a.SCU < 0 {
		a.SCU = b.SCU
	}
	if !a.complete() && (b.complete() || len(b.Parts) > len(a.Parts)) {
		a.Parts = b.Parts
	}
	for i, p := range a.Parts {
		for _, q := range b.Parts {
			if p.Quality < 0 && q.key() == p.key() {
				a.Parts[i].Quality = q.Quality
			}
		}
	}
	return a
}
