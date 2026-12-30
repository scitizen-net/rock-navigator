package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"math"
	"sync"
)

//go:embed assets/panel-digits.png
var panelDigits []byte

const (
	sampleHeight  = 24
	digitWidth    = 17
	percentWidth  = 28
	digitAdvance  = 18.5
	percentSample = 10
	minValueScore = 0.72
)

// sample pictures of 0..9 and %, zero mean and unit length.
var digitSamples = sync.OnceValue(func() (out [11][]float64) {
	img, err := png.Decode(bytes.NewReader(panelDigits))
	if err != nil {
		panic(err) // embedded file
	}
	for i := range out {
		w := digitWidth
		if i == percentSample {
			w = percentWidth
		}
		v := make([]float64, 0, w*sampleHeight)
		for y := 0; y < sampleHeight; y++ {
			for x := 0; x < w; x++ {
				r, _, _, _ := img.At(i*digitWidth+x, y).RGBA()
				v = append(v, float64(r))
			}
		}
		normalize(v)
		out[i] = v
	}
	return
})

func normalize(v []float64) bool {
	mean, sum := 0.0, 0.0
	for _, x := range v {
		mean += x
	}
	mean /= float64(len(v))
	for i := range v {
		v[i] -= mean
		sum += v[i] * v[i]
	}
	if sum < float64(len(v))*200 { // flat: nothing is printed here
		return false
	}
	k := 1 / math.Sqrt(sum)
	for i := range v {
		v[i] *= k
	}
	return true
}

// matchAt compares the picture at x, y with the samples from..to.
func matchAt(img *image.RGBA, x, y, w, from, to int) (best int, score float64) {
	best = -1
	if x < 0 || y < 0 || x+w > img.Rect.Dx() || y+sampleHeight > img.Rect.Dy() {
		return
	}
	cell := make([]float64, 0, w*sampleHeight)
	for r := 0; r < sampleHeight; r++ {
		row := img.Pix[(y+r)*img.Stride+x*4:]
		for c := 0; c < w; c++ {
			cell = append(cell, float64(row[c*4]))
		}
	}
	if !normalize(cell) {
		return
	}
	samples := digitSamples()
	for i := from; i <= to; i++ {
		v := 0.0
		for k, s := range samples[i] {
			v += s * cell[k]
		}
		if v > score {
			best, score = i, v
		}
	}
	return
}

func readPercentAt(img *image.RGBA, area image.Rectangle) (int, bool) {
	area = area.Intersect(img.Rect)
	if area.Empty() {
		return 0, false
	}
	g := brightest(cropRGBA(img, area))
	top := byte(0)
	for i := 0; i < len(g.Pix); i += 4 {
		top = max(top, g.Pix[i])
	}
	if top < 110 {
		return 0, false
	}
	var ink image.Rectangle
	for y := 0; y < g.Rect.Dy(); y++ {
		for x := 0; x < g.Rect.Dx(); x++ {
			if g.Pix[y*g.Stride+x*4] > top/10*7 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	const margin = 4
	// The space around the ink keeps the picture's background.
	value := cropRGBA(img, ink.Inset(-margin).Add(area.Min))
	value = brightest(value)
	best, result := minValueScore, -1
	for _, stretch := range []float64{0.9, 1, 1.1} {
		scaled := resize(value, sampleHeight/float64(ink.Dy())*stretch)
		for y := 0; y+sampleHeight <= scaled.Rect.Dy(); y++ {
			for right := scaled.Rect.Dx(); right > scaled.Rect.Dx()-24; right-- {
				x := right - percentWidth
				_, score := matchAt(scaled, x, y, percentWidth, percentSample, percentSample)
				if score < minValueScore {
					continue
				}
				number, digits, unit, at := 0, 0, 1, float64(x)
				for digits < 3 {
					digit, digitScore, digitX := -1, 0.55, 0
					for shift := -2; shift <= 2; shift++ {
						px := int(math.Round(at-digitAdvance*stretch)) + shift
						if d, v := matchAt(scaled, px, y, digitWidth, 0, 9); d >= 0 && v > digitScore {
							digit, digitScore, digitX = d, v, px
						}
					}
					if digit < 0 {
						break
					}
					number += digit * unit
					unit *= 10
					digits++
					score += digitScore
					at = float64(digitX)
				}
				if score /= float64(digits + 1); digits > 0 && number <= 100 && score > best {
					best, result = score, number
				}
			}
		}
	}
	return result, result >= 0
}

func readMassAt(img *image.RGBA, area image.Rectangle, row float64) (number int, sure float64) {
	area = area.Intersect(img.Rect)
	if area.Empty() {
		return 0, 0
	}
	value := brightest(cropRGBA(img, area))
	most := 0.0
	for _, stretch := range []float64{0.92, 1, 1.08} {
		scaled := resize(value, sampleHeight/(row*0.45)*stretch)
		for y := 0; y+sampleHeight <= scaled.Rect.Dy(); y += 2 {
			for x := scaled.Rect.Dx() - digitWidth; x > scaled.Rect.Dx()-digitWidth*8; x -= 2 {
				if _, v := matchAt(scaled, x, y, digitWidth, 0, 9); v < 0.6 {
					continue
				}
				n, digits, unit, sum, worst := 0, 0, 1, 0.0, 1.0
				px, py := x, y
				for digits < 6 {
					digit, best, bx, by := -1, 0.65, 0, 0
					for dx := -2; dx <= 2; dx++ {
						for dy := -1; dy <= 1; dy++ {
							if d, v := matchAt(scaled, px+dx, py+dy, digitWidth, 0, 9); d >= 0 && v > best {
								digit, best, bx, by = d, v, px+dx, py+dy
							}
						}
					}
					if digit < 0 {
						break
					}
					n += digit * unit
					unit *= 10
					digits++
					sum += best - 0.5
					worst = math.Min(worst, best)
					px, py = int(math.Round(float64(bx)-digitAdvance*stretch)), by
				}
				if sum > most {
					most, number, sure = sum, n, worst
				}
			}
		}
	}
	return number, sure
}

// massArea is the right side of the mass row.
func massArea(p panelPlace) image.Rectangle {
	return image.Rect(int(p.Left+p.Row*4), int(p.MassY-p.Row*0.55), int(p.Right+p.Row*0.4), int(p.MassY+p.Row*0.55))
}
