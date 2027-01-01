package main

import (
	_ "embed"
	"image"
	"image/draw"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed assets/VeraMono.ttf
var veraMono []byte

const (
	debugAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789:_-.,[]()"
	numberChars   = "0123456789.-km"
	subPixels     = 4
	wideStep      = 7.5 / 11.0 // character step of the Zone rows, relative to the font size
	narrowStep    = 6.6 / 11.0 // and of all other rows
	minCharScore  = 0.55
	findScore     = 0.7
)

// gray is a brightness image, 0..255.
type gray struct {
	w, h int
	v    []float32
}

func whiteness(img *image.RGBA) gray {
	b := img.Rect
	g := gray{b.Dx(), b.Dy(), make([]float32, b.Dx()*b.Dy())}
	for y := 0; y < g.h; y++ {
		row := img.Pix[y*img.Stride:]
		for x := 0; x < g.w; x++ {
			p := row[x*4 : x*4+3]
			g.v[y*g.w+x] = float32(min(p[0], p[1], p[2]))
		}
	}
	return g
}

type glyph struct {
	w, h      int
	v         []float32 // zero mean, unit length
	ink, dark []int     // brightest and darkest places, for a quick check
}

type glyphSet struct {
	size    float64
	advance float64
	chars   map[rune][subPixels]glyph
	words   map[string][subPixels]glyph
}

func drawText(face font.Face, advance float64, text string, frac float64, width, height, baseline int) *image.Alpha {
	a := image.NewAlpha(image.Rect(0, 0, width, height))
	for i, r := range []rune(text) {
		d := font.Drawer{Dst: a, Src: image.Opaque, Face: face}
		d.Dot = fixed.Point26_6{X: fixed.Int26_6(math.Round((1 + frac + float64(i)*advance) * 64)), Y: fixed.I(baseline)}
		d.DrawString(string(r))
	}
	return a
}

func makeGlyph(face font.Face, size, advance float64, text string, frac float64) glyph {
	n := len([]rune(text))
	rise := int(math.Ceil(size * 0.78))
	w, h := int(math.Ceil(float64(n)*advance))+2, rise+int(math.Ceil(size*0.25))+1
	if text == "_" { // too faint beside the edge of the next character
		w -= 2
	}
	ink := drawText(face, advance, text, frac, w, h, rise)
	g := glyph{w: w, h: h, v: make([]float32, w*h)}
	const back = 0.3
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			shadow := 0.0
			if x > 0 && y > 0 {
				shadow = float64(ink.AlphaAt(x-1, y-1).A) / 255
			}
			a := float64(ink.AlphaAt(x, y).A) / 255
			g.v[y*w+x] = float32(a + (1-a)*back*(1-shadow))
		}
	}
	order := make([]int, len(g.v))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool { return g.v[order[i]] > g.v[order[j]] })
	k := min(8, len(order)/4)
	g.ink, g.dark = append([]int(nil), order[:k]...), append([]int(nil), order[len(order)-k:]...)
	var mean float32
	for _, v := range g.v {
		mean += v
	}
	mean /= float32(len(g.v))
	var norm float64
	for i := range g.v {
		g.v[i] -= mean
		norm += float64(g.v[i]) * float64(g.v[i])
	}
	scale := float32(1 / math.Sqrt(norm))
	for i := range g.v {
		g.v[i] *= scale
	}
	return g
}

var (
	glyphMu   sync.Mutex
	glyphSets = map[[2]float64]*glyphSet{}
)

func glyphsFor(size, step float64) *glyphSet {
	key := [2]float64{size, step}
	glyphMu.Lock()
	defer glyphMu.Unlock()
	if s := glyphSets[key]; s != nil {
		return s
	}
	parsed, err := opentype.Parse(veraMono)
	if err != nil {
		panic(err) // embedded file
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err)
	}
	s := &glyphSet{size: size, advance: size * step, chars: map[rune][subPixels]glyph{}, words: map[string][subPixels]glyph{}}
	build := func(text string) (out [subPixels]glyph) {
		for k := range out {
			out[k] = makeGlyph(face, size, s.advance, text, float64(k)/subPixels)
		}
		return
	}
	for _, r := range debugAlphabet {
		s.chars[r] = build(string(r))
	}
	for _, w := range []string{"Pos:", "CamDir:", "location", "ShardId:", "VRAM(MB):", "Renderer", "Reflections:"} {
		s.words[w] = build(w)
	}
	glyphSets[key] = s
	return s
}

func (g *glyph) score(img *gray, x, y int) float64 {
	if x < 0 || y < 0 || x+g.w > img.w || y+g.h > img.h {
		return -1
	}
	var sum, sq, dot float32
	for r := 0; r < g.h; r++ {
		a := img.v[(y+r)*img.w+x : (y+r)*img.w+x+g.w]
		b := g.v[r*g.w : r*g.w+g.w]
		for i, p := range a {
			sum += p
			sq += p * p
			dot += p * b[i]
		}
	}
	n := float32(g.w * g.h)
	variance := sq - sum*sum/n
	if variance < n*36 { // almost flat: no text here
		return -1
	}
	return float64(dot) / math.Sqrt(float64(variance))
}

func (g *glyph) plausible(img *gray, x, y int) bool {
	var ink, dark float32
	for i := range g.ink {
		a, b := g.ink[i], g.dark[i]
		ink += img.v[(y+a/g.w)*img.w+x+a%g.w]
		dark += img.v[(y+b/g.w)*img.w+x+b%g.w]
	}
	return ink-dark > 45*float32(len(g.ink))
}

type hit struct {
	x     float64
	y     int
	score float64
}

func (s *glyphSet) find(img *gray, word string) []hit {
	set := s.words[word]
	var hits []hit
	for y := 0; y+set[0].h <= img.h; y++ {
		for x := 0; x+set[0].w <= img.w; x++ {
			best := hit{score: findScore}
			for k := range set {
				if !set[k].plausible(img, x, y) {
					continue
				}
				if v := set[k].score(img, x, y); v > best.score {
					best = hit{float64(x) + float64(k)/subPixels, y, v}
				}
			}
			if best.score > findScore {
				hits = append(hits, best)
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	var out []hit
	for _, h := range hits {
		clear := true
		for _, o := range out {
			if math.Abs(o.x-h.x) < s.advance*2 && abs(o.y-h.y) < int(s.size*0.7) {
				clear = false
				break
			}
		}
		if clear {
			out = append(out, h)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].y < out[j].y })
	return out
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func (s *glyphSet) at(img *gray, x float64, y int, alphabet string) (rune, float64, float64) {
	r, at, score, _ := s.best(img, x, y, alphabet)
	return r, at, score
}

// best gives also how well the next best character does.
func (s *glyphSet) best(img *gray, x float64, y int, alphabet string) (bestRune rune, bestX, best, next float64) {
	bestRune, bestX, best = ' ', x, minCharScore
	first := int(math.Round(x*subPixels)) - 4
	for q := first; q <= first+8; q++ {
		if q < 0 {
			continue
		}
		px, frac := q/subPixels, q%subPixels
		for _, r := range alphabet {
			set := s.chars[r]
			// A small cost for moving away keeps neighbours from being taken.
			v := set[frac].score(img, px, y) - 0.02*math.Abs(float64(q)/subPixels-x)
			if v > best {
				if r != bestRune {
					next = best
				}
				bestRune, bestX, best = r, float64(q)/subPixels, v
			} else if r != bestRune {
				next = max(next, v)
			}
		}
	}
	return
}

func (s *glyphSet) run(img *gray, x float64, y, step, limit int, alphabet string) string {
	return strings.TrimSpace(s.runs(img, x, y, step, limit, alphabet))
}

func (s *glyphSet) runs(img *gray, x float64, y, step, limit int, alphabet string) string {
	var out []rune
	blanks := 0
	for i := 0; i < limit; i++ {
		if x < -1 || x+s.advance > float64(img.w)+1 {
			break
		}
		r, at, _ := s.at(img, x, y, alphabet)
		if r == ' ' {
			blanks++
			if blanks > 5 {
				break
			}
		} else {
			blanks = 0
			x = at
		}
		out = append(out, r)
		x += float64(step) * s.advance
	}
	if step < 0 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return string(out)
}

type debugReading struct {
	OK       bool     `json:"ok"`
	Pos      vec3     `json:"pos"`
	Verified bool     `json:"verified"` // two rows printed the same position
	Local    vec3     `json:"local"`    // position inside the innermost space zone
	Zone     string   `json:"zone"`
	Place    string   `json:"place"`
	View     *vec3    `json:"view,omitempty"` // CamDir angles, when printed
	FOV      float64  `json:"fov,omitempty"`  // of the same row: from the top of the picture to its bottom
	Lines    []string `json:"lines"`
	bottom   int      // under the last position row
	viewRow  int      // where CamDir is printed; 0 when it is not
	shard    string   // "" when it is not printed or not clear
	shardRow int
	whole    bool // all rows were looked for
	printed  bool // any row of r_DisplayInfo is there
}

func zoneName(s string) string {
	if i := strings.LastIndexByte(s, ':'); i >= 0 {
		s = s[i+1:]
	}
	s = strings.Join(strings.Fields(s), "_")
	return numberInName.ReplaceAllStringFunc(s, func(part string) string {
		if !strings.ContainsAny(part, "0123456789") {
			return part
		}
		return strings.NewReplacer("O", "0", "B", "8").Replace(part)
	})
}

var numberInName = regexp.MustCompile(`[0-9OB]{2,}`)

var (
	positionPattern = regexp.MustCompile(`^(-?\d+\.\d+)(km|m) (-?\d+\.\d+)(km|m) (-?\d+\.\d+)(km|m)$`)
	lostPoint       = regexp.MustCompile(`(^|km )(-?\d+) (\d{4}km)`)
	fovPrinted      = regexp.MustCompile(`FOV: *(\d{2,3})(\s|$)`)
	anglePattern    = regexp.MustCompile(`^(-?\d{1,3})\s+(-?\d{1,3})\s+(-?\d{1,3})(\s|$)`)
)

func parsePosition(s string) (vec3, bool) {
	s = lostPoint.ReplaceAllString(strings.TrimRight(s, " "), "$1$2.$3")
	m := positionPattern.FindStringSubmatch(s)
	if m == nil {
		return vec3{}, false
	}
	var p vec3
	for i := range p {
		v, err := strconv.ParseFloat(m[1+i*2], 64)
		if err != nil {
			return vec3{}, false
		}
		decimals := len(m[1+i*2]) - strings.IndexByte(m[1+i*2], '.') - 1
		if m[2+i*2] == "km" {
			v *= 1000
			if decimals != 4 {
				return vec3{}, false
			}
		} else if decimals != 2 {
			return vec3{}, false
		}
		p[i] = v
	}
	return p, true
}

var debugSizes = []float64{11, 12, 13, 14, 15, 16, 18, 20, 22}

// textPrinted looks for the rows that are there outside of a game too.
func textPrinted(img *image.RGBA, size float64) bool {
	g := whiteness(img)
	return len(glyphsFor(size, narrowStep).find(&g, "VRAM(MB):")) > 0 ||
		len(glyphsFor(size, narrowStep).find(&g, "Renderer")) > 0 ||
		len(glyphsFor(size, wideStep).find(&g, "Reflections:")) > 0
}

func readDebugText(img *image.RGBA, size float64, all bool) debugReading {
	g := whiteness(img)
	set := glyphsFor(size, wideStep)
	var r debugReading
	type row struct {
		name string
		pos  vec3
	}
	var rows []row
	var system string // the row of the system: the two of them say the same
	for _, h := range set.find(&g, "Pos:") {
		r.bottom = h.y + int(size*2)
		values := set.runs(&g, h.x+5*set.advance, h.y, 1, 64, numberChars)
		name := set.run(&g, h.x-2*set.advance, h.y, -1, 64, debugAlphabet)
		name = zoneName(name)
		r.Lines = append(r.Lines, name+" Pos: "+values)
		p, ok := parsePosition(values)
		if strings.HasPrefix(name, "SolarSystem") || name == "Root" {
			if system == "" {
				system = values
			} else if !ok || len(rows) == 0 || !strings.HasPrefix(rows[len(rows)-1].name, "SolarSystem") {
				if both, same := together(system, values); same {
					p, ok = parsePosition(both)
				}
			}
		}
		if ok {
			rows = append(rows, row{name, p})
		}
	}
	for i, a := range rows {
		system := strings.HasPrefix(a.name, "SolarSystem") || a.name == "Root"
		if !system {
			r.Zone = a.name
			continue
		}
		for _, b := range rows[i+1:] {
			if (strings.HasPrefix(b.name, "SolarSystem") || b.name == "Root") && a.pos.sub(b.pos).length() < 0.2 {
				r.Verified = true
			}
		}
		if !r.OK || r.Verified {
			r.OK, r.Pos = true, a.pos
		}
		if r.Verified {
			break
		}
	}
	if !all {
		return r
	}
	narrow := glyphsFor(size, narrowStep)
	view, fov, at, text := readView(&g, size)
	if text != "" {
		r.View, r.FOV, r.viewRow = view, fov, at
		r.Lines = append(r.Lines, "CamDir: "+text)
	}
	r.shard, r.shardRow = readShard(&g, size)
	for _, h := range narrow.find(&g, "location") {
		r.Place = strings.Trim(narrow.run(&g, h.x+9*narrow.advance, h.y, 1, 40, debugAlphabet), ": ")
		r.Lines = append(r.Lines, "location: "+r.Place)
	}
	r.whole = true
	return r
}

// together fills what was not read in one row from the other one.
func together(a, b string) (string, bool) {
	a, b = strings.TrimRight(a, " "), strings.TrimRight(b, " ")
	if len(a) != len(b) {
		return "", false
	}
	out := []byte(a)
	for i := range out {
		if out[i] == ' ' {
			out[i] = b[i]
		} else if b[i] != ' ' && b[i] != out[i] {
			return "", false
		}
	}
	return string(out), true
}

// readView reads the CamDir row: which way the player looks.
func readView(g *gray, size float64) (view *vec3, fov float64, row int, text string) {
	for _, step := range []float64{wideStep, narrowStep} {
		set := glyphsFor(size, step)
		for _, h := range set.find(g, "CamDir:") {
			text, row = set.run(g, h.x+7*set.advance, h.y, 1, 18, "0123456789-"), h.y
			m := anglePattern.FindStringSubmatch(text)
			if m == nil {
				continue
			}
			var v vec3
			valid := true
			for i := range v {
				v[i], _ = strconv.ParseFloat(m[i+1], 64)
				valid = valid && math.Abs(v[i]) <= 360
			}
			if !valid {
				continue
			}
			if m := fovPrinted.FindStringSubmatch(set.run(g, h.x+7*set.advance, h.y, 1, 26, "0123456789-FOV:")); m != nil {
				if n, _ := strconv.ParseFloat(m[1], 64); n >= 10 && n <= 120 {
					fov = n
				}
			}
			return &v, fov, row, text
		}
	}
	return nil, 0, row, text
}

// debugArea is the part of the game window that holds the text.
func debugArea(w, h int) image.Rectangle {
	return image.Rect(max(0, w-1000), 0, w, min(h, 460))
}

func cropRGBA(src image.Image, r image.Rectangle) *image.RGBA {
	r = r.Intersect(src.Bounds())
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Rect, src, r.Min, draw.Src)
	return out
}
