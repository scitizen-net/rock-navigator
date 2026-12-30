package main

import (
	"image"
	"math"
	"strings"
)

func readPanelNumber(img *image.RGBA, box image.Rectangle) (string, bool) {
	best, result := 0.0, ""
	panelNumbers(img, box, func(text string, score float64) {
		if score > best {
			best, result = score, text
		}
	})
	return result, best >= minValueScore
}

func panelNumbers(img *image.RGBA, box image.Rectangle, tell func(text string, score float64)) {
	if box.Dy() < 8 || box.Dx() < 4 {
		return
	}
	const room = 4
	for _, stretch := range []float64{0.92, 1, 1.08} {
		k := sampleHeight * stretch / float64(box.Dy())
		margin := int(math.Ceil(room / k))
		around := box.Inset(-margin)
		end := float64(around.Dx()) * k
		around.Max.X += int(percentWidth * 1.3 / k)
		around = around.Intersect(img.Rect)
		tell(digitsIn(resize(brightest(cropRGBA(img, around)), k), int(end)))
	}
}

type digitAt struct {
	x, digit int
	score    float64
}

func digitsIn(img *image.RGBA, end int) (string, float64) {
	const least = 0.55
	highest := func(x, w, from, to int) (best int, score float64) {
		best = -1
		for y := 0; y+sampleHeight <= img.Rect.Dy(); y++ {
			if d, s := matchAt(img, x, y, w, from, to); s > score {
				best, score = d, s
			}
		}
		return
	}
	sign, signScore := "", 0.65
	for x := digitWidth; x+percentWidth <= img.Rect.Dx(); x++ {
		if _, s := highest(x, percentWidth, percentSample, percentSample); s > signScore {
			sign, signScore, end = "%", s, min(end, x+3) // what follows is not part of the number
		}
	}
	var all []digitAt
	for x := 0; x+digitWidth <= min(end, img.Rect.Dx()); x++ {
		if d, s := highest(x, digitWidth, 0, 9); s >= least {
			all = append(all, digitAt{x, d, s})
		}
	}
	var found []digitAt
	for _, a := range all {
		peak := true
		for _, b := range all {
			if d := math.Abs(float64(a.x - b.x)); d > 0 && d < digitAdvance*0.7 && (b.score > a.score || b.score == a.score && b.x < a.x) {
				peak = false
			}
		}
		if peak {
			found = append(found, a)
		}
	}
	if len(found) == 0 {
		return "", 0
	}
	var text strings.Builder
	sum := 0.0
	for i, f := range found {
		if i > 0 {
			switch gap := float64(f.x - found[i-1].x); {
			case gap > digitAdvance*1.75:
				return "", 0 // something else stands between
			case gap > digitAdvance*1.2:
				text.WriteByte('.')
			}
		}
		text.WriteByte(byte('0' + f.digit))
		sum += f.score
	}
	return text.String() + sign, sum / float64(len(found))
}
