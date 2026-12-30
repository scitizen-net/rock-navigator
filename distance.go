package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"math"
	"sync"
)

const (
	thinHigh, thinWide = 17, 10 // a digit with what is around it
	thinM              = 12     // the letter m
	thinPitch          = 9.3    // from digit to digit
	thinPoint          = 3.8    // what the point adds
	thinToM            = 9.2    // from the last digit to the m
)

//go:embed assets/distance-digits.png
var distanceDigits []byte

// thinSamples are the digits and the m, and the m in whole units.
var thinSamples = sync.OnceValues(func() (out [11][]float64, rough []float64) {
	img, err := png.Decode(bytes.NewReader(distanceDigits))
	if err != nil {
		panic(err) // embedded file
	}
	rough = make([]float64, thinHigh*thinM)
	for d := range out {
		wide := thinWide * 2
		if d == 10 {
			wide = thinM * 2
		}
		out[d] = make([]float64, thinHigh*2*wide)
		for i := range out[d] {
			x, y := i%wide, i/wide
			r, _, _, _ := img.At(d*24+x, y).RGBA()
			out[d][i] = float64(r)
			if d == 10 {
				rough[y/2*thinM+x/2] += float64(r)
			}
		}
		level(out[d])
	}
	level(rough)
	return
})

// thin is how white a picture is: the rocks are blue or grey there.
type thin struct {
	m   warmth
	buf [thinHigh * 2 * thinM * 2]float64
}

// cell cuts out what is right of x and below y, w units wide.
func (t *thin) cell(x, y float64, w int) []float64 {
	v := t.buf[:thinHigh*2*w*2]
	for i := range v {
		v[i] = t.m.of(t.m.blue, x-1.5+(float64(i%(w*2))+0.5)/2, y-2.5+(float64(i/(w*2))+0.5)/2)
	}
	level(v)
	return v
}

func (t *thin) digit(x, y float64) (digit int, score, margin float64) {
	samples, _ := thinSamples()
	v := t.cell(x, y, thinWide)
	score, second := -1.0, -1.0
	for d, s := range samples[:10] {
		if k := dot(v, s); k > score {
			digit, score, second = d, k, score
		} else if k > second {
			second = k
		}
	}
	return digit, score, score - second
}

// readThin finds a distance like 271.6m; x and y are its middle.
func readThin(img *image.RGBA) (metres, x, y float64, ok bool) {
	t := &thin{m: warmthOf(img)}
	samples, rough := thinSamples()
	type spot struct{ x, y, score float64 }
	var spots []spot
	v := make([]float64, len(rough))
	for y := 0; y+thinHigh <= t.m.h; y++ {
		for x := 0; x+thinM <= t.m.w; x++ {
			for i := range v {
				v[i] = t.m.blue[(y+i/thinM)*t.m.w+x+i%thinM]
			}
			if level(v) < 60 {
				continue
			}
			if k := dot(v, rough); k > 0.55 {
				spots = append(spots, spot{float64(x) + 1.5, float64(y) + 2.5, k})
			}
		}
	}
	best := 0.0
	for _, s := range spots {
		for _, by := range [][2]float64{{0, 0}, {0.5, 0}, {-0.5, 0}, {0, 0.5}, {0, -0.5}, {0.5, 0.5}, {0.5, -0.5}, {-0.5, 0.5}, {-0.5, -0.5}} {
			mx, my := s.x+by[0], s.y+by[1]
			letter := dot(t.cell(mx, my, thinM), samples[10])
			if letter < 0.65 {
				continue
			}
			tenth, score, _ := t.digit(mx-thinToM, my)
			if score < 0.5 {
				continue
			}
			sum, number, n, sure := letter+score-0.8, float64(tenth)/10, 0, true
			left := mx - thinToM - thinPoint
			for ; n < 4; n++ {
				d, score, margin := t.digit(left-thinPitch, my)
				if score < 0.4 {
					break
				}
				// Units may be off by one, the digits before them may not.
				sure = sure && score >= 0.65 && (n == 0 || margin >= 0.02)
				left -= thinPitch
				number += float64(d) * math.Pow(10, float64(n))
				sum += score - 0.4
			}
			if n > 0 && sum > best {
				best, ok = sum, sure && n < 4 && number >= tooClose
				metres, x, y = math.Round(number*10)/10, (left+mx+10)/2, my+6
			}
		}
	}
	return
}

func readDistance(img *image.RGBA, h float64) (marker, bool) {
	k := h / 1440
	cx, cy := float64(img.Rect.Dx())/2, float64(img.Rect.Dy())/2
	area := image.Rect(int(cx-190*k), int(cy-120*k), int(cx+190*k), int(cy+150*k)).Intersect(img.Rect)
	crop := cropRGBA(img, area)
	if math.Abs(k-1) > 0.01 {
		crop = resize(crop, 1/k)
	}
	d, x, y, ok := readThin(crop)
	return marker{Distance: d, Error: 0.5, X: float64(area.Min.X) + x*k, Y: float64(area.Min.Y) + y*k}, ok
}
