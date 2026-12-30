package main

import (
	"fmt"
	"image"
	"testing"
)

func TestLaserScale(t *testing.T) {
	words := wordList{
		{Text: "LASER", X: 984, Y: 560, W: 54, H: 16}, {Text: "INTENSITY", X: 946, Y: 588, W: 90, H: 16},
		{Text: "LASER", X: 238, Y: 701, W: 46, H: 12}, {Text: "RANGE", X: 289, Y: 701, W: 47, H: 12},
	}
	area, ok := laserScale(words, 1440)
	if !ok || !image.Pt(191, 490).In(area) || image.Pt(285, 419).In(area) || image.Pt(302, 228).In(area) {
		t.Fatal(area, ok)
	}
}

// The scale of the real game, also as a smaller window would show it.
func TestLeaningNumber(t *testing.T) {
	for _, want := range []int{492, 127, 366, 181, 158, 161, 160, 303, 214, 196, 55, 498, 338, 278, 128} {
		img := loadPNG(t, fmt.Sprintf("laser-%d.png", want))
		if n, ok := readLean(img, 1); !ok || n != want {
			t.Errorf("%d: %d %v", want, n, ok)
		}
		for _, k := range []float64{0.75, 0.9, 1.5} {
			n, ok := readLean(resize(img, k), k)
			if ok && n != want {
				t.Errorf("%d at %.2f: %d", want, k, n)
			}
			t.Log(want, k, ok)
		}
	}
}
