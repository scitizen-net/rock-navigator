package main

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"sort"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

var (
	colorPanel = color.NRGBA{6, 14, 22, 150}
	colorText  = color.NRGBA{236, 244, 250, 255}
	colorDim   = color.NRGBA{150, 176, 196, 255}
	colorShip  = color.NRGBA{255, 255, 255, 255}
	colorBase  = color.NRGBA{190, 160, 255, 255}
	colorStop  = color.NRGBA{101, 227, 207, 255}
	levelColor = [4]color.NRGBA{{150, 190, 215, 255}, {77, 230, 120, 255}, {255, 205, 70, 255}, {255, 84, 76, 255}}
)

type canvas struct {
	img   *image.RGBA
	scale float64
}

func newCanvas(w, h int, scale float64) *canvas {
	return &canvas{image.NewRGBA(image.Rect(0, 0, int(float64(w)*scale), int(float64(h)*scale))), scale}
}

func (c *canvas) polygon(col color.Color, pts ...[2]float64) {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		x, y := p[0]*c.scale, p[1]*c.scale
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}
	if math.IsNaN(minX+maxX+minY+maxY) || math.IsInf(minX+maxX+minY+maxY, 0) {
		return
	}
	box := image.Rect(int(minX)-1, int(minY)-1, int(maxX)+2, int(maxY)+2)
	if !box.Overlaps(c.img.Rect) || box.Dx() > 8000 || box.Dy() > 8000 {
		return
	}
	r := vector.NewRasterizer(box.Dx(), box.Dy())
	for i, p := range pts {
		x, y := float32(p[0]*c.scale-float64(box.Min.X)), float32(p[1]*c.scale-float64(box.Min.Y))
		if i == 0 {
			r.MoveTo(x, y)
		} else {
			r.LineTo(x, y)
		}
	}
	r.ClosePath()
	mask := image.NewAlpha(image.Rect(0, 0, box.Dx(), box.Dy()))
	r.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	draw.DrawMask(c.img, box, image.NewUniform(col), image.Point{}, mask, image.Point{}, draw.Over)
}

func (c *canvas) line(x0, y0, x1, y1, w float64, col color.Color) {
	dx, dy := x1-x0, y1-y0
	n := math.Hypot(dx, dy)
	if n < 1e-6 {
		return
	}
	dx, dy = dx/n*w/2, dy/n*w/2
	c.polygon(col, [2]float64{x0 - dy, y0 + dx}, [2]float64{x1 - dy, y1 + dx}, [2]float64{x1 + dy, y1 - dx}, [2]float64{x0 + dy, y0 - dx})
}

func (c *canvas) edged(x0, y0, x1, y1, w float64, col color.NRGBA) {
	if w > 0 {
		c.line(x0, y0, x1, y1, w+2, color.NRGBA{0, 0, 0, col.A / 2})
		c.line(x0, y0, x1, y1, w, col)
	}
}

func (c *canvas) disc(x, y, r float64, col color.Color) {
	pts := make([][2]float64, 24)
	for i := range pts {
		s, k := math.Sincos(float64(i) * math.Pi / 12)
		pts[i] = [2]float64{x + r*k, y + r*s}
	}
	c.polygon(col, pts...)
}

func (c *canvas) ring(x, y, r, w float64, col color.Color) {
	const n = 32
	for i := range n {
		s0, k0 := math.Sincos(float64(i) * 2 * math.Pi / n)
		s1, k1 := math.Sincos(float64(i+1) * 2 * math.Pi / n)
		c.line(x+r*k0, y+r*s0, x+r*k1, y+r*s1, w, col)
	}
}

type faceKey struct {
	size float64
	bold bool
}

var (
	faceMu sync.Mutex
	faces  = map[faceKey]font.Face{}
)

// Faces are not safe for use from two places at once: hold faceMu.
func face(size float64, bold bool) font.Face {
	k := faceKey{size, bold}
	if f := faces[k]; f != nil {
		return f
	}
	data := goregular.TTF
	if bold {
		data = gobold.TTF
	}
	parsed, err := opentype.Parse(data)
	if err != nil {
		panic(err) // built into the program
	}
	f, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	faces[k] = f
	return f
}

func (c *canvas) text(x, y, size float64, bold bool, align int, col color.Color, s string) float64 {
	faceMu.Lock()
	defer faceMu.Unlock()
	f := face(math.Round(size*c.scale), bold)
	w := font.MeasureString(f, s)
	at := fixed.Point26_6{X: fixed.Int26_6(x * c.scale * 64), Y: fixed.Int26_6(y * c.scale * 64)}
	at.X -= w * fixed.Int26_6(align) / 2
	shadow := font.Drawer{Dst: c.img, Src: image.NewUniform(color.NRGBA{0, 0, 0, 200}), Face: f, Dot: at.Add(fixed.P(1, 1))}
	shadow.DrawString(s)
	d := font.Drawer{Dst: c.img, Src: image.NewUniform(col), Face: f, Dot: at}
	d.DrawString(s)
	return float64(w) / 64 / c.scale
}

// measure is the width text would take.
func (c *canvas) measure(size float64, bold bool, s string) float64 {
	faceMu.Lock()
	defer faceMu.Unlock()
	return float64(font.MeasureString(face(math.Round(size*c.scale), bold), s)) / 64 / c.scale
}

// plate is the dark background with round corners under one element.
func (c *canvas) plate(x, y, w, h float64) {
	const r = 5.0
	var pts [][2]float64
	for i, at := range [][2]float64{{x + w - r, y + h - r}, {x + r, y + h - r}, {x + r, y + r}, {x + w - r, y + r}} {
		for k := range 5 {
			s, k := math.Sincos((float64(i) + float64(k)/4) * math.Pi / 2)
			pts = append(pts, [2]float64{at[0] + k*r, at[1] + s*r})
		}
	}
	c.polygon(colorPanel, pts...)
}

func (c *canvas) frame(x, y, w, h, width float64, col color.Color) {
	k := width / 2
	c.line(x-k, y, x+w+k, y, width, col)
	c.line(x-k, y+h, x+w+k, y+h, width, col)
	c.line(x, y, x, y+h, width, col)
	c.line(x+w, y, x+w, y+h, width, col)
}

// label is text of the map on its own plate. It returns the width.
func (c *canvas) label(x, y, size float64, bold bool, align int, col color.Color, s string) float64 {
	w := c.measure(size, bold, s)
	c.plate(x-w*float64(align)/2-4, y-size, w+8, size+4)
	return c.text(x, y, size, bold, align, col, s)
}

func (c *canvas) fit(s string, size float64, bold bool, width float64) string {
	faceMu.Lock()
	defer faceMu.Unlock()
	f := face(math.Round(size*c.scale), bold)
	r := []rune(s)
	for len(r) > 1 && float64(font.MeasureString(f, string(r)))/64 > width*c.scale {
		r = r[:len(r)-1]
	}
	if len(r) < len([]rune(s)) {
		r = append(r[:max(0, len(r)-1)], '…')
	}
	return string(r)
}

// overlayView is everything the overlay shows at one moment.
type overlayView struct {
	Guide  guide
	Plan   *plan
	Pos    *vec3 // of the ship on the map, moving evenly
	Read   vec3  // as it was read last: distances are not to flicker
	Look   *basis
	Course *vec3 // where the ship flies; nil while it stands
	Nose   *vec3 // where it looks while it stands, if known
	Only   bool  // the player chose the target: no other way is shown
	Base   *base
	Scan   *rock
	Told   int    // what to say about it
	News   string // what was put right about it
	Filter string // what is shown only, "" is everything
	Busy   bool   // the panel is being read
	Note   *note
	Status string
	Now    time.Time

	Wide     float64 // of the map
	Near     float64 // 0: the whole route, 1: only what is around the ship
	Aim      int     // the point the ship flies to; -1 when there is none
	AimColor color.NRGBA
	Scanning bool
	Close    []closeRock // rocks right beside the ship, the nearest first
	Radius   float64     // of the map around the ship, metres
	Leafs    [][]int     // the order of the list while it is gone through

	Foreign bool // the open map belongs to another shard
}

func (e *engine) overlay() overlayView {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := *e.plan()
	p.Stops = append([]stop(nil), p.Stops...)
	v := overlayView{Guide: e.guidance(), Plan: &p, Now: e.now(), Status: e.statusText(), Aim: -1}
	if e.now().Sub(e.leafAt) <= leafLasts {
		v.Leafs = e.leafs
	}
	if m := e.current(); m != nil && e.foreign(m.Shard) {
		// Opened in the control panel; its rocks are not here.
		v.Plan, v.Guide, v.Foreign = &plan{}, guide{}, true
		return v
	}
	if e.havePosition() {
		pos := e.pos
		if e.posSource == "r_DisplayInfo" {
			velocity := vec3{}
			if e.moving {
				velocity = e.velocity
			}
			pos = e.glide.move(e.pos, velocity, e.posAt, e.now())
		}
		v.Pos, v.Read = &pos, e.pos
	}
	v.Look = e.turnMap()
	if e.moving && v.Pos != nil {
		d := e.velocity.unit()
		if e.posSource == "r_DisplayInfo" && e.glide.course.length() > 1 {
			d = e.glide.course.unit()
		}
		v.Course = &d
	} else if e.view != nil {
		v.Nose = &v.Look.Forward
	}
	if v.Wide = mapWidth; e.narrow > 0 {
		v.Wide = e.narrow
	}
	e.wide = v.Wide
	v.Only = v.Guide.Active && e.byHand()
	v.Filter = e.db.Settings.Filter.String()
	v.Near, v.Radius = e.zoom()
	v.Aim, v.AimColor = e.aim(v.Guide)
	if v.Close = e.closeRocks(); v.Only && !e.beside {
		v.Close = nil // on the way to another one
	}
	if b := e.base(); b != nil {
		c := *b
		v.Base = &c
	}
	e.showScan(&v)
	v.Note = e.noteNow()
	return v
}

// aim is the chosen point on the map.
func (e *engine) aim(g guide) (int, color.NRGBA) {
	if !g.Active || g.Base {
		return -1, courseColor(g)
	}
	return e.plan().Target, courseColor(g)
}

func (e *engine) showScan(v *overlayView) {
	const pause = 6 * time.Second // the reading may break off for so long
	now := e.now()
	e.endScan(now)
	var last *rock
	if m, i := e.db.find(e.lastScan); m != nil && e.lastScan != 0 {
		r := *m.Rocks[i]
		last = &r
	}
	if last != nil && e.scanTold != toldScanning && now.Sub(e.toldAt) < toldFor {
		v.Scan, v.Told = last, e.scanTold
	}
	if s := e.shown; last != nil && s.line != "" && s.id == last.ID && e.scanTold != toldScanning && !s.at.Before(e.toldAt) {
		// After the word that it is saved or known has been read.
		from := s.at
		if t := e.toldAt.Add(toldFor / 2); from.Before(t) {
			from = t
		}
		if d := now.Sub(from); d >= 0 && d < toldFor {
			v.Scan, v.Told, v.News = last, toldNews, s.line
		}
	}
	o := e.obs
	if o == nil || now.Sub(o.last) > pause {
		return
	}
	v.Scanning = now.Sub(o.last) < 3*time.Second
	if o.rock == 0 && o.quiet != "" {
		return
	}
	if o.rock == 0 { // compared with the base first, told afterwards
		if o.missed < 2 && now.Sub(o.started) < 3*time.Second {
			return
		}
		last = nil
	}
	switch {
	case last == nil: // nothing is known about it yet
		v.Busy, v.Scan = true, nil
	case e.scanTold == toldScanning:
		v.Scan, v.Told = last, toldScanning
	}
}

type closeRock struct {
	pos     vec3
	away    float64
	title   string
	quality int
	unsure  bool // it is known too roughly to tell the side
	aimed   bool // it is the one on the scanner
	id      int
}

const (
	closeFrom  = 2000.0
	aimedLasts = 12 * time.Second // reading the panel fails for 6 s at times; when it is gone it is told
)

func (e *engine) closeRocks() (out []closeRock) {
	m := e.current()
	if m == nil || !e.havePosition() {
		return nil
	}
	aimed := 0
	if e.now().Sub(e.aimedAt) < aimedLasts {
		aimed = e.aimed
	}
	for _, s := range e.plan().Stops {
		if s.Pos.distance(e.pos) >= closeFrom {
			continue
		}
		for _, r := range m.Rocks {
			if contains(s.Rocks, r.ID) {
				d := r.Pos.distance(e.pos)
				title, best := e.stopTitle(m, []int{r.ID}), r.best()
				if e.db.Settings.Filter != (filter{}) {
					if wanted, q := e.wantedTitle(m, []int{r.ID}); len(q) > 0 {
						title, best = wanted, q[0]
					} else if r.ID != aimed {
						continue
					}
				}
				out = append(out, closeRock{r.Pos, d, title, best, r.Err > 0.6*d, r.ID == aimed, r.ID})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].away < out[j].away })
	return out
}

func (e *engine) turnMap() *basis {
	at := e.now()
	dt := math.Min(0.5, at.Sub(e.headingAt).Seconds())
	e.headingAt = at
	if e.view != nil { // in whole degrees: in two steps it neither jerks nor lags much
		if e.viewMap == nil {
			e.viewMap, e.viewMid = e.view, e.view
		}
		k := 1 - math.Exp(-dt/0.07)
		mid := e.viewMid.toward(*e.seen(), k)
		b := e.viewMap.toward(mid, k)
		e.viewMid, e.viewMap = &mid, &b
		return e.viewMap
	}
	e.viewMap = nil
	if e.guiding && e.havePosition() {
		if p, _, ok := e.targetPoint(); ok {
			to := p.sub(e.pos)
			// Right above, below or beside it any movement would turn the map.
			if flat := math.Hypot(to[0], to[1]); flat > corridorNear && flat > 0.2*to.length() {
				by := math.Remainder(math.Atan2(to[0], to[1])-e.heading, 2*math.Pi)
				e.heading += by * (1 - math.Exp(-dt/0.4))
			}
		}
	}
	s, k := math.Sincos(e.heading)
	return &basis{Forward: vec3{s, k, 0}, Right: vec3{k, -s, 0}, Up: vec3{0, 0, 1}}
}

func (e *engine) zoom() (near, radius float64) {
	const room, roomForTwo = 1.6, 2.6 // for what is high above the ship or low behind it
	at := e.now()
	since := math.Min(0.5, at.Sub(e.zoomAt).Seconds())
	e.zoomAt = at
	target, _, chosen := e.targetPoint()
	chosen = chosen && e.guiding
	var show []vec3
	for _, s := range e.plan().Stops {
		show = append(show, s.Pos)
	}
	slices.SortFunc(show, func(a, b vec3) int { return cmp.Compare(a.distance(e.pos), b.distance(e.pos)) })
	k, most := roomForTwo, aroundRadius
	if chosen {
		show, k, most = []vec3{target}, room, math.Inf(1)
	}
	if !e.havePosition() || len(show) == 0 {
		e.radius = 0
		return 0, nearRadius
	}
	// A little wider on the way out, or the map would jump at the border.
	closest := show[0].distance(e.pos)
	e.beside = closest < closeFrom || e.beside && closest < closeFrom+300
	want, look := nearRadius, e.turnMap()
	for _, p := range show[:min(2, len(show))] {
		if e.beside {
			break
		}
		if e.view != nil {
			want = math.Max(want, p.distance(e.pos)*k)
			continue
		}
		want = math.Max(want, p.distance(e.pos)*1.1)
		for !shipCamera(e.pos, want, *look, e.wide/2-15, 195).holds(p, 30) { // it stands still, so this fits exactly
			want *= 1.03
		}
	}
	want = math.Min(want, most)
	if e.radius == 0 {
		e.radius = want
	}
	grow := math.Log(want/e.radius) * (1 - math.Exp(-since/0.8)) // about 2.5 s
	e.radius *= math.Exp(math.Max(-since, math.Min(since, grow)))
	return 1, e.radius
}

func (e *engine) statusText() string {
	switch {
	case e.game != "":
		return e.game
	case !e.havePosition():
		return tr("Нет координат: r_DisplayInfo 2")
	case e.reader != "":
		return e.reader
	}
	return ""
}

const (
	mapWidth, mapHeight = 690, 420
	listHeight          = 330 // the list of rocks lies under the map, at the edge of the screen
	listWidth           = 228
	nearRadius          = 5000.0  // of the map next to a deposit
	aroundRadius        = 50000.0 // the most while nothing is chosen
)

type mapCamera struct {
	center       vec3
	away         float64 // how far the camera stands: nearer things are larger
	midX, midY   float64
	extent       float64 // metres in one unit of the picture
	look         basis
	up, ahead    vec3
	halfW, halfH float64
}

func newMapCamera(center vec3, size float64, look basis, halfW, halfH float64, show []vec3) mapCamera {
	const height = 38 * math.Pi / 180 // looking down
	k := mapCamera{center: center, away: math.Max(1, size) * 0.95, look: look, halfW: halfW, halfH: halfH, extent: 1,
		up:    look.Forward.scale(math.Sin(height)).add(look.Up.scale(math.Cos(height))),
		ahead: look.Forward.scale(math.Cos(height)).sub(look.Up.scale(math.Sin(height)))}
	left, right, high, low := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, p := range show {
		x, y, _ := k.view(p)
		left, right, high, low = math.Min(left, x), math.Max(right, x), math.Min(high, y), math.Max(low, y)
	}
	k.midX, k.midY = (left+right)/2, (high+low)/2
	k.extent = math.Max(1, math.Max((right-left)/halfW, (low-high)/halfH)/2)
	return k
}

func (k mapCamera) view(p vec3) (x, y, size float64) {
	d := p.sub(k.center)
	size = k.away / math.Max(k.away*0.2, k.away+d.dot(k.ahead))
	return d.dot(k.look.Right) * size, -d.dot(k.up) * size, size
}

// between goes smoothly from one camera (t = 0) to another (t = 1).
func (k mapCamera) between(to mapCamera, t float64) mapCamera {
	mix := func(a, b float64) float64 { return a + (b-a)*t }
	grow := func(a, b float64) float64 { return a * math.Pow(b/a, t) }
	s := t
	if math.Abs(to.extent-k.extent) > 1e-3*k.extent {
		s = (grow(k.extent, to.extent) - k.extent) / (to.extent - k.extent)
	}
	out := k
	out.center = k.center.add(to.center.sub(k.center).scale(s))
	out.away, out.extent = grow(k.away, to.away), grow(k.extent, to.extent)
	out.midX, out.midY = mix(k.midX/k.extent, to.midX/to.extent)*out.extent, mix(k.midY/k.extent, to.midY/to.extent)*out.extent
	return out
}

// clipBall leaves the part of a line that is inside a ball.
func clipBall(a, b, center vec3, r float64) (vec3, vec3, bool) {
	d, f := b.sub(a), a.sub(center)
	A, B, C := d.dot(d), 2*f.dot(d), f.dot(f)-r*r
	disc := B*B - 4*A*C
	if A == 0 || disc <= 0 {
		return a, b, false
	}
	s := math.Sqrt(disc)
	t0, t1 := math.Max(0, (-B-s)/(2*A)), math.Min(1, (-B+s)/(2*A))
	if t0 >= t1 {
		return a, b, false
	}
	return a.add(d.scale(t0)), a.add(d.scale(t1)), true
}

func (k mapCamera) holds(p vec3, margin float64) bool {
	x, y, _ := k.view(p)
	return math.Abs(x-k.midX) <= (k.halfW-margin)*k.extent && math.Abs(y-k.midY) <= (k.halfH-margin)*k.extent
}

var northUp = basis{Forward: vec3{0, 1, 0}, Right: vec3{1, 0, 0}, Up: vec3{0, 0, 1}}

func circleAround(p vec3, r float64, look basis) []vec3 {
	out := make([]vec3, 48)
	for i := range out {
		s, k := math.Sincos(float64(i) * 2 * math.Pi / 48)
		out[i] = p.add(look.Right.scale(r * s)).add(look.Forward.scale(r * k))
	}
	return out
}

// shipCamera shows what is within the radius of the ship.
func shipCamera(ship vec3, radius float64, look basis, halfW, halfH float64) mapCamera {
	return newMapCamera(ship, radius*3.4, look, halfW, halfH, circleAround(ship, radius, look))
}

func faded(col color.NRGBA, k float64) color.NRGBA {
	col.A = uint8(float64(col.A) * math.Min(1, math.Max(0, k)))
	return col
}

func drawMap(v overlayView, scale float64) *image.RGBA {
	wide := v.Wide
	if wide == 0 {
		wide = mapWidth
	}
	c := newCanvas(int(wide), mapHeight+listHeight, scale)
	y := float64(mapHeight - 12)
	if v.Status != "" {
		c.label(12, y, 12, false, 0, color.NRGBA{255, 205, 120, 255}, c.fit(v.Status, 12, false, wide-24))
		y -= 20
	}
	if v.Plan.Cube == nil {
		hint := tr("Депозитов нет")
		if v.Foreign {
			hint = tr("Карта другого шарда")
		} else if v.Filter != "" {
			hint += ": " + v.Filter
		}
		c.label(wide/2, mapHeight/2, 14, false, 1, colorDim, hint)
		return c.img
	}
	if s, col := v.Guide.offCourse(); v.Guide.Active {
		length := c.label(wide/2, y, 13, true, 1, col, s)
		if g := v.Guide; g.HasTurn && !g.Arrived && g.Level != levelGood && !(g.ByView && math.Hypot(g.Right, g.Up) < 3) { // where to turn, on the screen
			x, y := wide/2-length/2-20, y-5
			c.plate(x-12, y-12, 24, 24)
			sn, cs := math.Sincos(math.Atan2(g.Right, g.Up))
			at := func(a, b float64) [2]float64 { return [2]float64{x + a*cs - b*sn, y + a*sn + b*cs} }
			c.polygon(col, at(0, -10), at(7, 1), at(-7, 1))
			c.polygon(col, at(-2, 0), at(2, 0), at(2, 9), at(-2, 9))
		}
		y -= 20
	}
	top, bottom := 14.0, y-4
	const left = 12.0
	halfW, halfH := (wide-16-left)/2, (bottom-top)/2
	midX, midY := (left+wide-16)/2, (top+bottom)/2

	look := northUp
	if v.Look != nil {
		look = *v.Look
	}
	// foot is the place under or above a point at the ship's own level.
	foot := func(p vec3) vec3 { return p.sub(look.Up.scale(p.sub(*v.Pos).dot(look.Up))) }
	var show []vec3
	for _, p := range v.Plan.Stops {
		show = append(show, p.Pos)
	}
	if v.Base != nil {
		show = append(show, v.Base.Pos)
	}
	box, _ := boundingCube(show, 0)
	whole := math.Max(3000, box.Max.sub(box.Min).length())
	if v.Pos != nil && v.Pos.distance(box.Min.add(box.Max).scale(0.5)) < whole*1.5+nearRadius {
		show = append(show, *v.Pos) // the ship is on the picture, unless it is far away
		box, _ = boundingCube(show, 0)
		whole = math.Max(3000, box.Max.sub(box.Min).length())
		for _, p := range show {
			show = append(show, foot(p))
		}
	}
	cam := newMapCamera(box.Min.add(box.Max.sub(box.Min).scale(0.5)), whole, look, halfW-20, halfH-20, show)
	near, reach := 0.0, math.Inf(1) // reach: farther things are not drawn
	circle := func(r float64) []vec3 { return circleAround(*v.Pos, r, look) }
	radius := math.Max(nearRadius, v.Radius)
	if v.Pos != nil && v.Near > 0 {
		near = v.Near * v.Near * (3 - 2*v.Near)
		cam = cam.between(shipCamera(*v.Pos, radius, look, halfW, halfH), near)
		reach = radius * math.Pow(math.Max(2, 3*whole/radius), 1-near)
	}
	at := func(p vec3) (float64, float64) {
		x, y, _ := cam.view(p)
		return midX + (x-cam.midX)/cam.extent, midY + (y-cam.midY)/cam.extent
	}
	sizeAt := func(p vec3) float64 { _, _, k := cam.view(p); return math.Min(1.6, math.Max(0.65, k)) }
	edge := func(p vec3) (float64, float64) {
		x, y := at(p)
		if near < 0.5 {
			return x, y
		}
		x0, y0 := at(*v.Pos)
		k := 1.0
		for _, d := range [][3]float64{{x - x0, left + 12 - x0, wide - 28 - x0}, {y - y0, top + 12 - y0, bottom - 12 - y0}} {
			if d[0] < d[1] {
				k = math.Min(k, d[1]/d[0])
			} else if d[0] > d[2] {
				k = math.Min(k, d[2]/d[0])
			}
		}
		return x0 + (x-x0)*k, y0 + (y-y0)*k
	}
	line := func(a, b vec3, w float64, col color.NRGBA) {
		if near > 0 {
			var ok bool
			if a, b, ok = clipBall(a, b, *v.Pos, reach); !ok {
				return
			}
		}
		x0, y0 := at(a)
		x1, y1 := at(b)
		c.edged(x0, y0, x1, y1, w, col)
	}
	visible := func(p vec3) bool { return near == 0 || p.distance(*v.Pos) <= reach }

	if v.Pos != nil { // the ship's level
		for _, r := range []float64{1000, 2000, 5000, 10000, 20000, 50000, 100000, 200000, 500000} {
			k := r / radius // the rings are where they are: the map grows and shrinks around them
			if k < 0.24 || k > 1.01 {
				continue
			}
			ring, seen := circle(r), math.Min(1, (k-0.24)/0.08)*(0.4+0.6*near)
			for i := range ring {
				x0, y0 := at(ring[i])
				x1, y1 := at(ring[(i+1)%len(ring)])
				c.edged(x0, y0, x1, y1, 1, faded(color.NRGBA{140, 185, 215, 230}, seen*(0.4+0.5*k)))
			}
			if near == 0 {
				continue
			}
			x, y := at(ring[18]) // behind and to the right
			c.text(x+4, y, 11, false, 0, faded(colorText, near*seen), fmt.Sprintf(tr("%.0f км"), r/1000))
		}
	}
	target := func(i int) bool { return i == v.Aim }
	var last *vec3
	if v.Pos != nil {
		last = v.Pos
	}
	for i := range v.Plan.Stops {
		s := &v.Plan.Stops[i]
		if last != nil && i < v.Plan.Way {
			col := color.NRGBA{160, 200, 230, 210}
			w := 1.4
			if target(i) && i == 0 {
				w = 0 // drawn below
			}
			line(*last, s.Pos, w, col)
		}
		last = &s.Pos
	}
	if v.Pos != nil {
		// From the ship to the point it flies to.
		var to *vec3
		if v.Aim >= 0 && v.Aim < len(v.Plan.Stops) {
			to = &v.Plan.Stops[v.Aim].Pos
		} else if v.Guide.Active && v.Guide.Base && v.Base != nil {
			to = &v.Base.Pos
		}
		if to != nil {
			x0, y0 := at(*v.Pos)
			x1, y1 := edge(*to)
			c.edged(x0, y0, x1, y1, 2.6, v.AimColor)
		}
	}
	type spot struct{ x, y, w float64 }
	var labels []spot
	name := func(x, y, half float64, bold, rock, framed bool, col color.NRGBA, s string) {
		w := c.measure(12, bold || rock, s) // aiming at a rock moves no name
		const row = 18.0
		places := [][2]float64{{x + half + 7, y - 4}, {x - half - 7 - w, y - 4}, {x + half + 7, y + 14}, {x - half - 7 - w, y + 14}}
		if rock {
			for k := 1.0; k < 12; k++ {
				for _, up := range []float64{-4 - k*row, 14 + k*row} {
					places = append(places, [2]float64{x + half + 16, y + up}, [2]float64{x - half - 16 - w, y + up})
				}
			}
		}
		for i, place := range places {
			clear := place[0]+w < wide-4 && place[0] > left-6 && (i < 4 || place[1] > top+4 && place[1] < bottom)
			for _, l := range labels {
				if place[0] < l.x+l.w+4 && place[0]+w > l.x-4 && math.Abs(place[1]-l.y) < 17 {
					clear = false
				}
			}
			if !clear {
				continue
			}
			labels = append(labels, spot{place[0], place[1], w})
			if i >= 4 {
				end := place[0] - 5
				if place[0] < x {
					end = place[0] + w + 5
				}
				c.edged(x+math.Copysign(half, end-x)*0.7, y+math.Copysign(half, place[1]-y)*0.7, end, place[1]-4, 1, faded(col, 0.7))
			}
			c.label(place[0], place[1], 12, bold, 0, col, s)
			if framed {
				c.frame(place[0]-5, place[1]-13, w+10, 18, 1.8, levelColor[levelGood])
			}
			return
		}
	}
	beside := func(p vec3) bool {
		return len(v.Close) > 0 && v.Pos != nil && near > 0.5 && p.distance(*v.Pos) < closeFrom
	}
	ship := func() {
		if v.Pos == nil {
			return
		}
		x, y := at(*v.Pos)
		to, long := v.Nose, 25.0
		if v.Course != nil {
			to, long = v.Course, 90
		}
		if to == nil { // where it looks is not known
			c.ring(x, y, 5, 4, color.NRGBA{0, 0, 0, 200})
			c.ring(x, y, 5, 2, colorShip)
			return
		}
		// The arrow is the course, a long one: it is to be laid over the way.
		x1, y1 := at(v.Pos.add(to.scale(cam.extent * long)))
		if v.Course != nil {
			c.edged(x, y, x1, y1, 1.6, colorShip)
		}
		s, k := math.Sincos(math.Atan2(x1-x, y-y1))
		shape := func(p ...[2]float64) [][2]float64 {
			for i, q := range p {
				p[i] = [2]float64{x + q[0]*k - q[1]*s, y + q[0]*s + q[1]*k}
			}
			return p
		}
		c.polygon(color.NRGBA{0, 0, 0, 200}, shape([2]float64{0, -12}, [2]float64{9, 9}, [2]float64{0, 4}, [2]float64{-9, 9})...)
		c.polygon(colorShip, shape([2]float64{0, -7}, [2]float64{5, 5}, [2]float64{0, 2}, [2]float64{-5, 5})...)
	}
	if len(v.Close) > 0 && near > 0.5 {
		ship() // the rocks lie over its sign, not under it
	}
	if v.Pos != nil && near > 0.5 {
		x, y := at(*v.Pos)
		labels = append(labels, spot{x - 9, y + 4, 18})
		places := make([]vec3, len(v.Close))
		for i, r := range v.Close {
			places[i] = r.pos
			x, y := at(places[i])
			x1, y1 := at(foot(places[i]))
			c.edged(x, y, x1, y1, 1.2, color.NRGBA{120, 165, 195, 190})
			c.edged(x1-4, y1, x1+4, y1, 1.2, color.NRGBA{120, 165, 195, 220})
			labels = append(labels, spot{x - 5, y + 4, 10})
		}
		rock := func(i int) {
			r := v.Close[i]
			x, y := at(places[i])
			col := qualityColor(r.quality)
			const half = 12.0
			if r.aimed {
				c.ring(x, y, 10, 4, color.NRGBA{0, 0, 0, 160})
				c.ring(x, y, 10, 2.2, levelColor[levelGood])
			}
			if r.unsure {
				c.ring(x, y, 5, 1.6, faded(col, 0.6)) // somewhere here
				if !r.aimed {
					col = faded(col, 0.7)
				}
				name(x, y, half, r.aimed, true, r.aimed, col, r.title+" · ≈"+formatDistance(r.away))
				return
			}
			c.pebbles(x, y, 5, []int{r.quality})
			name(x, y, half, r.aimed, true, r.aimed, col, r.title+" · "+formatDistance(r.away))
		}
		order := make([]int, len(v.Close))
		for i := range order {
			order[i] = i
		}
		slices.SortFunc(order, func(a, b int) int { return v.Close[a].id - v.Close[b].id })
		for _, i := range order {
			rock(i)
		}
		aimed := slices.IndexFunc(v.Close, func(r closeRock) bool { return r.aimed })
		if aimed >= 0 && !v.Close[aimed].unsure { // the others lie under it
			x, y := at(places[aimed])
			c.pebbles(x, y, 6, []int{v.Close[aimed].quality})
		}
	}
	if b := v.Base; b != nil {
		if visible(b.Pos) {
			x, y := at(b.Pos)
			c.house(x, y, colorBase)
			if x > wide-130 {
				w := c.label(x-10, y+4, 12, true, 2, colorBase, b.title())
				labels = append(labels, spot{x - 10 - w, y + 4, w})
			} else {
				w := c.label(x+10, y+4, 12, true, 0, colorBase, b.title())
				labels = append(labels, spot{x + 10, y + 4, w})
			}
		}
	}
	for i := range v.Plan.Stops {
		if s := v.Plan.Stops[i]; visible(s.Pos) && !beside(s.Pos) {
			x, y := at(s.Pos)
			if x1, y1 := edge(s.Pos); target(i) && (x1 != x || y1 != y) {
				labels = append(labels, spot{x1 - 5, y1 + 4, 10})
				continue
			}
			labels = append(labels, spot{x - 5, y + 4, 10}) // names stay off the points
			if v.Pos != nil {                               // how far above or below the ship
				x1, y1 := at(foot(s.Pos))
				c.edged(x, y, x1, y1, 1.2, color.NRGBA{120, 165, 195, 190})
				c.edged(x1-4, y1, x1+4, y1, 1.2, color.NRGBA{120, 165, 195, 220})
			}
		}
	}
	for i := range v.Plan.Stops {
		s := v.Plan.Stops[i]
		if !visible(s.Pos) && !target(i) || beside(s.Pos) {
			continue
		}
		x, y := at(s.Pos)
		if target(i) {
			x, y = edge(s.Pos)
		}
		half := c.pebbles(x, y, 4.3*sizeAt(s.Pos)*(1+0.4*near), s.Quality)
		if target(i) {
			c.ring(x, y, half+4, 1.8, v.AimColor)
			half += 5
		}
		if !v.Only || target(i) {
			name(x, y, half, target(i), false, false, qualityColor(s.best()), s.Title)
		}
	}
	if len(v.Close) == 0 || near <= 0.5 {
		ship()
	}
	drawList(c, v, mapHeight+8, mapHeight+listHeight-6)
	return c.img
}

func qualityColor(q int) color.NRGBA {
	switch {
	case q <= 0:
		return color.NRGBA{236, 244, 250, 255}
	case q < 500:
		return color.NRGBA{212, 106, 100, 255}
	case q < 700:
		return color.NRGBA{172, 182, 190, 255}
	case q < 1000:
		return color.NRGBA{112, 222, 104, 255}
	}
	return color.NRGBA{255, 208, 50, 255}
}

func (s stop) best() int {
	if len(s.Quality) == 0 {
		return 0
	}
	return slices.Max(s.Quality)
}

func (c *canvas) pebbles(x, y, r float64, quality []int) float64 {
	n := min(len(quality), 9)
	for i := range n {
		dx, dy, around, k := 0.0, 0.0, n, i
		if n >= 6 {
			around, k = n-1, i-1
		}
		if n > 1 && k >= 0 {
			away := r * 1.12 / math.Sin(math.Pi/float64(max(2, around)))
			sn, cs := math.Sincos(2*math.Pi*float64(k)/float64(around) - math.Pi/2)
			if n == 2 {
				sn, cs = 0, float64(2*k-1)
			}
			dx, dy = away*cs, away*sn
		}
		col := qualityColor(quality[i])
		dark := color.NRGBA{col.R / 2, col.G / 2, col.B / 2, 255}
		shape := func(size, ox, oy float64) [][2]float64 {
			pts := make([][2]float64, 7)
			for j := range pts {
				sn, cs := math.Sincos(2*math.Pi*float64(j)/7 + float64(i))
				q := size * (0.86 + 0.24*float64((j*3+i*2)%5)/4)
				pts[j] = [2]float64{x + dx + ox + q*cs, y + dy + oy + q*sn}
			}
			return pts
		}
		c.polygon(color.NRGBA{0, 0, 0, 150}, shape(r+1, 0, 0)...)
		c.polygon(dark, shape(r, 0, 0)...)
		if quality[i] <= 0 {
			c.polygon(col, shape(r, 0, 0)...)
			c.polygon(color.NRGBA{16, 24, 32, 255}, shape(r*0.62, 0, 0)...)
			continue
		}
		c.polygon(col, shape(r*0.72, -r*0.16, -r*0.18)...)
	}
	switch {
	case n <= 1:
		return r
	case n == 2:
		return r * 2.2
	case n >= 6:
		return r + r*1.12/math.Sin(math.Pi/float64(n-1))
	}
	return r + r*1.12/math.Sin(math.Pi/float64(n))
}

func listRows(count, chosen, fit int) (from, to, below int) {
	if count <= fit {
		return 0, count, 0
	}
	if from = max(0, chosen-fit+2); from+fit >= count { // no line needed for the rest
		return count - fit, count, 0
	}
	to = from + fit - 1
	return from, to, count - to
}

// drawList names all points under the map, the nearest first.
func drawList(c *canvas, v overlayView, top, bottom float64) {
	type row struct {
		title  string
		best   int
		away   float64
		target bool
		rank   int // while the list is gone through it keeps its order
	}
	var rows []row
	for i, s := range v.Plan.Stops {
		r := row{title: s.Title, best: s.best(), target: i == v.Aim}
		if r.rank = slices.IndexFunc(v.Leafs, func(ids []int) bool { return contains(ids, s.Rocks[0]) }); r.rank < 0 {
			r.rank = len(v.Leafs)
		}
		if v.Pos != nil {
			r.away = s.Pos.distance(v.Read)
		}
		rows = append(rows, r)
	}
	if v.Pos != nil {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].away < rows[j].away })
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].rank < rows[j].rank })
	const step = 20.0
	from, to, more := listRows(len(rows), slices.IndexFunc(rows, func(r row) bool { return r.target }), max(2, int((bottom-top)/step)))
	rows = rows[from:to]
	height := float64(len(rows)) * step
	if more > 0 {
		height += step
	}
	width := 0.0
	for _, r := range rows {
		w := 19 + c.measure(12, r.target, r.title) + 6
		if v.Pos != nil {
			w += 12 + c.measure(12, r.target, formatDistance(r.away))
		}
		width = math.Max(width, w)
	}
	width = math.Min(listWidth, 10*math.Ceil(width/10)) // steps, so that it does not tremble
	right := float64(c.img.Rect.Dx())/c.scale - 4
	left := right - width
	c.plate(left, top-4, width, height+6)
	y := top + 12
	for _, r := range rows {
		col := qualityColor(r.best)
		if r.target { // the colour of the course is the stripe, not the text
			c.polygon(faded(v.AimColor, 0.22), [2]float64{left, y - 14}, [2]float64{right, y - 14}, [2]float64{right, y + 5}, [2]float64{left, y + 5})
			c.polygon(v.AimColor, [2]float64{left, y - 14}, [2]float64{left + 3, y - 14}, [2]float64{left + 3, y + 5}, [2]float64{left, y + 5})
		}
		c.pebbles(left+10, y-4, 4, []int{r.best})
		room := width - 26
		if v.Pos != nil {
			room -= 6 + c.text(right-6, y, 12, r.target, 2, col, formatDistance(r.away))
		}
		c.text(left+19, y, 12, r.target, 0, col, c.fit(r.title, 12, r.target, room))
		y += step
	}
	if more > 0 {
		c.text(left+6, y, 12, false, 0, colorDim, fmt.Sprintf(tr("и ещё %d"), more))
	}
}

func (g guide) offCourse() (string, color.NRGBA) {
	switch {
	case g.Lost || !g.Moving && !g.Arrived && !g.Aiming:
		return tr("Курс неизвестен"), colorDim
	case g.Arrived:
		return tr("На месте"), courseColor(g)
	case g.Away:
		return fmt.Sprintf(tr("Удаляешься, %.0f°"), g.Angle), courseColor(g)
	}
	s := fmt.Sprintf(tr("Отклонение %s, %.0f°"), formatDistance(g.Miss), g.Angle)
	if g.Level == levelGood {
		s = fmt.Sprintf(tr("Курс верный, %.0f°"), g.Angle)
	}
	return s, courseColor(g)
}

func courseColor(g guide) color.NRGBA { return levelColor[g.Level] }

const corridorWidth, corridorHeight = 1440, 600

// The largest frame, from its middle to its sides.
const corridorOuterX, corridorOuterY = 710.0, 395.0

type corridor struct {
	at     time.Time
	phase  float64 // how far the frames have come, 1 is the place of the next one
	tx, ty float64 // where they come from
	level  int
	target vec3
	strong float64 // 0 is gone, 1 is there
	exact  bool    // the course is
	turn   float64 // where the arrow is, radians: 0 is right, a quarter is down
	arrow  float64 // 0 is gone, 1 is there
	turned bool    // it is to be there
	run    float64 // how far its echo has run, 1 is the end
}

const (
	corridorNear   = 3000 // metres: no getting lost any more
	corridorExact  = 1.5  // degrees, what is written as 1°
	corridorSlow   = 30   // m/s: here one looks for rocks, not for the way
	corridorFrames = 3
	corridorArc    = 5   // frames of the arc to a place that is seen
	corridorStep   = 0.7 // every frame is so much smaller than the one before it
)

func (w *corridor) draw(g guide, now time.Time, focal, scale float64) *image.RGBA {
	stands := !g.Moving || g.Speed < corridorSlow
	if !g.Active || g.Lost || g.Arrived || stands && !g.Aiming || g.Distance < corridorNear {
		*w = corridor{}
		return nil
	}
	level := g.Level
	if limit := map[int]float64{levelClose: offAngle, levelWrong: wrongAngle}[w.level]; level < w.level && g.Angle > limit-1 {
		level = w.level // no trembling between two colours
	}
	d := math.Min(now.Sub(w.at).Seconds(), 0.5)
	if g.Pos.distance(w.target) > 3000 {
		w.exact, w.strong = false, 1
	}
	w.level, w.target = level, g.Pos
	w.exact = g.Angle < corridorExact || w.exact && g.Angle < corridorExact+1
	if w.exact || g.behind() { // looking away from it there is nothing to lead to
		w.strong = math.Max(0, w.strong-d*2)
	} else {
		w.strong = math.Min(1, w.strong+d*4)
	}
	w.point(g, d)
	strong := w.strong
	if strong == 0 && w.arrow == 0 {
		w.at = now
		return nil
	}
	const cx, cy = corridorWidth / 2.0, corridorHeight / 2.0
	var tx, ty float64
	frames := corridorFrames
	if g.HasTurn {
		x, y := math.Tan(math.Min(math.Abs(g.Right), 85)*math.Pi/180), math.Tan(math.Min(math.Abs(g.Up), 85)*math.Pi/180)
		y *= math.Sqrt(1 + x*x) // Up is measured from the turned plane
		tx, ty = math.Copysign(x*focal, g.Right), math.Copysign(y*focal, -g.Up)
		least := math.Pow(corridorStep, corridorFrames) * 0.75
		mostX, mostY := corridorOuterX*least, corridorOuterY*least
		if g.ByView {
			frames, mostX, mostY = corridorArc, corridorWidth/2-140, corridorHeight/2-60
		}
		if k := math.Max(math.Abs(tx)/mostX, math.Abs(ty)/mostY); k > 1 {
			tx, ty = tx/k, ty/k
		}
	}
	if w.at.IsZero() {
		w.tx, w.ty = tx, ty
	} else {
		// The place is read four times a second, the picture moves evenly.
		k := 1 - math.Exp(-d/0.25)
		w.tx, w.ty = w.tx+(tx-w.tx)*k, w.ty+(ty-w.ty)*k
		if on := d * math.Max(0.5, math.Min(1.6, g.Speed/250)); !stands {
			w.phase += on
			w.phase -= math.Floor(w.phase)
		} else if w.phase > 0 { // to the place of the next one, and there they rest
			if w.phase += on; w.phase >= 1 {
				w.phase = 0
			}
		}
	}
	w.run += d * 0.9
	w.run -= math.Floor(w.run)
	w.at = now
	c := newCanvas(corridorWidth, corridorHeight, scale)
	col := levelColor[level]
	for i := frames - 1; i >= 0; i-- { // the far ones first
		away := float64(i) + 1 - w.phase // 0 is at the ship
		size := math.Pow(corridorStep, away)
		width, height := corridorOuterX*size, corridorOuterY*size*0.6
		t := away / float64(frames)
		bend := t * t * (3 - 2*t)
		if g.ByView {
			bend = t * t // straight ahead at first
		}
		x, y := cx+w.tx*bend, cy+w.ty*bend
		// Out of the distance they come slowly, past the ship they melt away.
		seen := math.Min(1, (1-t)*4) * math.Min(1, away/0.8) * strong
		shade := func(k float64) color.NRGBA { s := col; s.A = uint8(255 * k * seen); return s }
		// Thin brackets left and right, the middle stays free.
		lip := width * 0.07
		for _, side := range []float64{-1, 1} {
			edge := x + side*width
			c.line(edge, y-height, edge, y+height, 1.8, shade(0.75))
			for _, end := range []float64{y - height, y + height} {
				c.line(edge, end, edge-side*lip, end, 1.8, shade(0.75))
			}
		}
	}
	if w.arrow > 0 {
		sn, cs := math.Sincos(w.turn)
		way := math.Pow(math.Pow(math.Abs(cs)/arrowX, 4)+math.Pow(math.Abs(sn)/arrowY, 4), -0.25)
		c.arrow(cx+cs*way, cy+sn*way, cs, sn, w.run, faded(col, w.arrow))
	}
	return c.img
}

const arrowX, arrowY = corridorOuterX*corridorStep + 28, corridorOuterY*corridorStep*0.6 + 34

func (w *corridor) point(g guide, d float64) {
	sr, cr := math.Sincos(g.Right * math.Pi / 180)
	su, cu := math.Sincos(g.Up * math.Pi / 180)
	x, y := sr*cu, -su
	off := math.Atan2(math.Hypot(x, y), cr*cu) * 180 / math.Pi
	w.turned = g.HasTurn && (off > corridorExact+0.5 || w.turned && off > corridorExact-0.5)
	if !w.turned {
		w.arrow = math.Max(0, w.arrow-d*4)
		return
	}
	if math.Hypot(x, y) > 0.01 { // right behind there is no side: it stays where it was
		to := math.Atan2(y, x)
		if w.arrow == 0 {
			w.turn = to
		}
		w.turn += math.Remainder(to-w.turn, 2*math.Pi) * (1 - math.Exp(-d/0.3))
	}
	w.arrow = math.Min(1, w.arrow+math.Max(d*4, 0.05))
}

func (c *canvas) arrow(x, y, dx, dy, run float64, col color.NRGBA) {
	const half, bulge, reach = 34.0, 17.0, 26.0
	arc := func(on, size, thick, seen float64) {
		shape := func(thick float64) [][2]float64 {
			var out [][2]float64
			at := func(along, side float64) {
				out = append(out, [2]float64{x + along*dx - side*dy, y + along*dy + side*dx})
			}
			const n = 14
			for i := range 4*n + 2 {
				t, edge := float64(i-n)/n, thick
				if i > 2*n {
					t, edge = float64(3*n+1-i)/n, -thick
				}
				at(on+(bulge*(0.5-t*t)+edge*(1-0.6*t*t))*size, t*half*size) // thinner to its ends
			}
			return out
		}
		c.polygon(faded(color.NRGBA{0, 0, 0, uint8(130 * float64(col.A) / 255)}, seen), shape(thick+1.4)...)
		c.polygon(faded(col, seen), shape(thick)...)
	}
	arc(run*reach, 1-0.25*run, 1.3, math.Min(1, run*4)*(1-run)*0.8)
	arc(0, 1, 2.2, 1)
}

// house is the sign of the base.
func (c *canvas) house(x, y float64, col color.NRGBA) {
	shape := func(size float64) (out [][2]float64) {
		for _, p := range [][2]float64{{0, -1}, {1.1, 0}, {0.75, 0}, {0.75, 0.95}, {0.25, 0.95}, {0.25, 0.35}, {-0.25, 0.35}, {-0.25, 0.95}, {-0.75, 0.95}, {-0.75, 0}, {-1.1, 0}} {
			out = append(out, [2]float64{x + p[0]*size, y + p[1]*size})
		}
		return out
	}
	c.polygon(color.NRGBA{0, 0, 0, 170}, shape(10.5)...)
	c.polygon(col, shape(8.5)...)
}

type spotter struct {
	at   time.Time
	x, y float64
	seen bool
}

func (s *spotter) place(g guide, now time.Time, focal float64, size image.Point) (x, y int, ok bool) {
	right, up := g.Right*math.Pi/180, g.Up*math.Pi/180
	edge := float64(size.Y) / 40
	if ahead := math.Cos(right) * math.Cos(up); g.Active && !g.Lost && !g.Arrived && g.HasTurn && g.ByView && g.Distance > corridorNear && ahead > 0.1 {
		tx, ty := math.Tan(right)*focal, -math.Tan(up)/math.Cos(right)*focal
		if !s.seen {
			s.x, s.y = tx, ty
		}
		k := 1 - math.Exp(-math.Min(now.Sub(s.at).Seconds(), 0.5)/0.12)
		s.x, s.y = s.x+(tx-s.x)*k, s.y+(ty-s.y)*k
		s.at, s.seen = now, true
		return int(math.Round(s.x)), int(math.Round(s.y)), math.Abs(s.x) < float64(size.X)/2-edge && math.Abs(s.y) < float64(size.Y)/2-edge
	}
	*s = spotter{}
	return 0, 0, false
}

func drawSpot(title string, scale float64) *image.RGBA {
	const size, most, height = 13.0, 260.0, 88
	c := newCanvas(1, 1, scale)
	title = c.fit(title, size, true, most)
	width := math.Ceil(math.Max(44, c.measure(size, true, title)+20))
	c = newCanvas(int(width), height, scale)
	c.ring(width/2, height/2, 16, 5, color.NRGBA{0, 0, 0, 130})
	c.ring(width/2, height/2, 16, 2.4, levelColor[levelGood])
	if title != "" {
		c.label(width/2, height/2+34, size, true, 1, levelColor[levelGood], title)
	}
	return c.img
}

// behind: the player looks away from it, there is nothing to lead to.
func (g guide) behind() bool {
	return g.ByView && math.Cos(g.Right*math.Pi/180)*math.Cos(g.Up*math.Pi/180) <= 0
}

const guideWidth, guideHeight = 560, 100

func (c *canvas) panel(width float64, col color.Color, paint func(c *canvas, width float64)) {
	width = math.Min(guideWidth, 20*math.Ceil(width/20)) // steps, so that it does not tremble
	in := newCanvas(int(width), guideHeight, c.scale)
	in.plate(0, 0, width, guideHeight)
	in.line(4, 10, 4, guideHeight-10, 3, col)
	paint(in, width)
	at := image.Pt(int((guideWidth-width)/2*c.scale), 0)
	draw.Draw(c.img, in.img.Rect.Add(at), in.img, image.Point{}, draw.Src)
}

// drawScan says what became of the rock the player looks at.
func drawScan(c *canvas, v overlayView) {
	col, head := levelColor[levelClose], tr("Сканирую депозит...")
	switch {
	case v.Busy:
	case v.Told == toldSaved:
		col, head = levelColor[levelGood], tr("Депозит сохранён!")
	case v.Told == toldKnown:
		col, head = colorStop, tr("Депозит уже есть в базе!")
	case v.Told == toldNews:
		col, head = levelColor[levelGood], tr("Обновляю параметры:")
	}
	r := v.Scan
	if r == nil {
		c.panel(68+c.measure(24, true, head)+20, col, func(c *canvas, _ float64) {
			c.pebbles(36, guideHeight/2, 13, []int{0}) // the same places as with a name
			c.text(68, 45, 24, true, 0, col, head)
		})
		return
	}
	name := mineralKey(r.Name)
	if q := r.best(); q > 0 {
		name += fmt.Sprintf(" Q%d", q)
	}
	if r.Mass > 0 {
		name += fmt.Sprintf(tr(" · масса %.0f"), r.Mass)
	}
	if v.Told == toldNews {
		name = v.News
	}
	name = c.fit(name, 16, false, guideWidth-88)
	c.panel(68+math.Max(c.measure(24, true, head), c.measure(16, false, name))+20, col, func(c *canvas, _ float64) {
		c.pebbles(36, guideHeight/2, 13, []int{r.best()})
		c.text(68, 45, 24, true, 0, col, head)
		c.text(68, 75, 16, false, 0, qualityColor(r.best()), name)
	})
}

// message is two lines about what a key did.
func (c *canvas) message(col color.Color, head, line string) {
	line = c.fit(line, 16, false, guideWidth-88)
	size, y := 24.0, 45.0
	for size > 14 && c.measure(size, true, head) > guideWidth-88 {
		size--
	}
	if line == "" { // alone it stands in the middle
		y = guideHeight/2 + size*0.35
	}
	c.panel(68+math.Max(c.measure(size, true, head), c.measure(16, false, line))+20, col, func(c *canvas, _ float64) {
		c.pebbles(36, guideHeight/2, 13, []int{0})
		c.text(68, y, size, true, 0, col, head)
		c.text(68, 75, 16, false, 0, colorStop, line)
	})
}

// drawGuide shows the message about a scan or a key.
func drawGuide(v overlayView, scale float64) *image.RGBA {
	c := newCanvas(guideWidth, guideHeight, scale)
	if v.Note != nil {
		c.message(colorStop, v.Note.Head, v.Note.Rock)
	} else if v.Scan != nil || v.Busy {
		drawScan(c, v)
	}
	return c.img
}

func overlayScale(height int) float64 { return min(2, max(0.75, float64(height)/1270)) }

func narrowMap(w, h int) float64 {
	free := (float64(w)/2 - 0.57*float64(h) - float64(h)/45) / overlayScale(h)
	return math.Floor(max(260, min(mapWidth, free)))
}
