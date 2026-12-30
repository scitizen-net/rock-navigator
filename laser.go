package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"math"
	"sync"
)

const laserToName, laserError = 12.0, 6.0

func laserScale(words wordList, h float64) (image.Rectangle, bool) {
	for _, l := range words.find("LASER") {
		for _, r := range words.find("RANGE") {
			if math.Abs(l.cy()-r.cy()) > l.H || r.X < l.X || r.X-l.X-l.W > l.H*2 {
				continue
			}
			x, y := (l.X+r.X+r.W)/2, l.cy()
			return image.Rect(int(x-h*0.12), int(y-h*0.36), int(x-h*0.02), int(y-h*0.03)), true
		}
	}
	return image.Rectangle{}, false
}

const (
	leanWide, leanHigh = 18, 26
	leanPitch          = 7.5 // from digit to digit, units
)

//go:embed assets/laser-digits.png
var laserDigits []byte

type leanSample struct{ fine, rough []float64 }

var leanSamples = sync.OnceValue(func() (out [10]leanSample) {
	img, err := png.Decode(bytes.NewReader(laserDigits))
	if err != nil {
		panic(err) // embedded file
	}
	for d := range out {
		fine := make([]float64, leanWide*leanHigh)
		rough := make([]float64, len(fine)/4)
		for i := range fine {
			x, y := i%leanWide, i/leanWide
			r, _, _, _ := img.At(d*leanWide+x, y).RGBA()
			fine[i] = float64(r)
			rough[y/2*(leanWide/2)+x/2] += float64(r)
		}
		level(fine)
		level(rough)
		out[d] = leanSample{fine, rough}
	}
	return
})

func level(v []float64) float64 {
	mean, sum := 0.0, 0.0
	for _, x := range v {
		mean += x
	}
	mean /= float64(len(v))
	for i := range v {
		v[i] -= mean
		sum += v[i] * v[i]
	}
	if sum == 0 {
		return 0
	}
	k := math.Sqrt(sum)
	for i := range v {
		v[i] /= k
	}
	return k
}

type warmth struct {
	w, h int
	pix  []float64
	blue []float64 // how white the white ones are
}

func warmthOf(img *image.RGBA) warmth {
	m := warmth{img.Rect.Dx(), img.Rect.Dy(), make([]float64, img.Rect.Dx()*img.Rect.Dy()), make([]float64, img.Rect.Dx()*img.Rect.Dy())}
	for i := range m.pix {
		p := img.Pix[i/m.w*img.Stride+i%m.w*4:]
		m.pix[i] = math.Max(0, float64(max(p[0], p[1]))-float64(p[2]))
		m.blue[i] = float64(min(p[0], p[1], p[2]))
	}
	return m
}

func (m warmth) at(x, y float64) float64 { return m.of(m.pix, x, y) }

func (m warmth) of(pix []float64, x, y float64) float64 {
	x0, y0 := math.Floor(x), math.Floor(y)
	a, b := int(x0), int(y0)
	if a < 0 || b < 0 || a+1 >= m.w || b+1 >= m.h {
		return 0
	}
	fx, fy, p := x-x0, y-y0, pix[b*m.w+a:]
	return (p[0]*(1-fx)+p[1]*fx)*(1-fy) + (p[m.w]*(1-fx)+p[m.w+1]*fx)*fy
}

type slant struct{ x, y, slope, pitch float64 }

// cell cuts digit i out, k pixels a unit.
func (m warmth) cell(l slant, i int, k, unit float64, out []float64) float64 {
	sin, cos := math.Sincos(l.slope)
	wide := int(leanWide / 2 * k)
	for j := range out {
		u := (float64(j%wide)+0.5)/k - leanWide/4 + float64(i)*l.pitch
		v := (float64(j/wide)+0.5)/k - leanHigh/4
		out[j] = m.at(l.x+(u*cos-v*sin)*unit, l.y+(u*sin+v*cos)*unit)
	}
	return level(out) / k
}

func dot(a, b []float64) (sum float64) {
	for i, x := range a {
		sum += x * b[i]
	}
	return
}

func (m warmth) digitAt(l slant, i int, unit float64) (digit int, score, margin, ink float64) {
	var v [leanWide * leanHigh]float64
	ink = m.cell(l, i, 2, unit, v[:])
	score, second := -1.0, -1.0
	for d, s := range leanSamples() {
		if x := dot(v[:], s.fine); x > score {
			digit, score, second = d, x, score
		} else if x > second {
			second = x
		}
	}
	return digit, score, score - second, ink
}

func surely(score, margin float64) bool {
	return score >= 0.93 && margin >= 0.015 || score >= 0.85 && margin >= 0.035 || score >= 0.8 && margin >= 0.1
}

func readLean(img *image.RGBA, unit float64) (int, bool) {
	m := warmthOf(img)
	samples := leanSamples()
	// What is a digit at all? A rough look everywhere.
	var starts []slant
	middle := float64(m.h)/unit - 253 // the height where the numbers are level
	var rough [leanWide * leanHigh / 4]float64
	for y := 8.0; y*unit < float64(m.h)-8*unit; y++ {
		slope := -math.Asin(math.Max(-0.3, math.Min(0.5, (y-middle)/325))) // as the arc goes
		for x := 8.0; x*unit < float64(m.w)-8*unit; x++ {
			l := slant{x * unit, y * unit, slope, leanPitch}
			if m.cell(l, 0, 1, unit, rough[:]) < 40 {
				continue
			}
			for _, s := range samples {
				if dot(rough[:], s.rough) > 0.7 {
					starts = append(starts, l)
					break
				}
			}
		}
	}
	// The longest and best row of digits.
	row := func(l slant) (sum float64, n int) {
		for n < 4 {
			_, score, _, ink := m.digitAt(l, n, unit)
			if score < 0.6 || ink < 40 {
				break
			}
			sum += score - 0.5
			n++
		}
		return
	}
	var best slant
	most, n := 0.0, 0
	for _, l := range starts {
		if sum, k := row(l); sum > most {
			best, most, n = l, sum, k
		}
	}
	if n < 2 {
		return 0, false
	}
	for range 3 {
		for _, step := range []float64{1, 0.5, 0.25} {
			for again := true; again; {
				again = false
				for _, d := range []slant{{x: step}, {y: step}, {slope: step * 0.05}, {pitch: step * 0.2}} {
					for _, sign := range []float64{-1, 1} {
						l := slant{best.x + sign*d.x*unit, best.y + sign*d.y*unit, best.slope + sign*d.slope, best.pitch + sign*d.pitch}
						if math.Abs(l.pitch-leanPitch) > 0.6 {
							continue
						}
						if sum, k := row(l); sum > most+1e-6 {
							best, most, n, again = l, sum, k, true
						}
					}
				}
			}
		}
		// A digit before it that was not seen at once?
		sin, cos := math.Sincos(best.slope)
		l := slant{best.x - cos*best.pitch*unit, best.y - sin*best.pitch*unit, best.slope, best.pitch}
		sum, k := row(l)
		if sum <= most {
			break
		}
		best, most, n = l, sum, k
	}
	number, mean := 0, 0.0
	for i := range n {
		d, score, margin, ink := m.digitAt(best, i, unit)
		if !surely(score, margin) || i == 0 && d == 0 {
			return 0, false
		}
		number = number*10 + d
		mean += ink / float64(n)
	}
	if _, _, _, after := m.digitAt(best, n, unit); after > 0.6*mean {
		return 0, false
	}
	sin, cos := math.Sincos(best.slope)
	arrow, back := 0.0, 0.0
	for d := -14.0; d <= -11; d++ {
		arrow += m.of(m.blue, best.x+d*cos*unit, best.y+d*sin*unit) / 4
		back += m.of(m.blue, best.x+(d*cos-11*sin)*unit, best.y+(d*sin+11*cos)*unit) / 4
	}
	if arrow < back+20 {
		return 0, false
	}
	return number, number >= 20
}

func (s *screenReader) readLaser(img *image.RGBA, words wordList, h float64) (marker, bool) {
	x, y := float64(img.Rect.Dx())/2, float64(img.Rect.Dy())/2
	by := scaleMoves[s.scaleTry%len(scaleMoves)]
	usual := image.Rect(int(x-h*0.32), int(y-h*0.131), int(x-h*0.18), int(y+h*0.199)).Add(image.Pt(int(by[0]*h), int(by[1]*h)))
	places := []image.Rectangle{s.scale, usual}
	if area, ok := laserScale(words, h); ok {
		places = []image.Rectangle{area, usual}
	}
	for _, area := range places {
		if area.Empty() {
			continue
		}
		if n, ok := readLean(cropRGBA(img, area.Intersect(img.Rect)), h/1440); ok {
			s.scale, s.scaleTry = area, 0
			return marker{Distance: float64(n) + laserToName, Error: laserError}, true
		}
	}
	s.scaleTry++
	return marker{}, false
}

var scaleMoves = [][2]float64{{0, 0}, {0.05, 0}, {-0.05, 0}, {0, 0.05}, {0, -0.05}}
