package main

import (
	"image"
	"testing"
)

func TestReadPercent(t *testing.T) {
	src := loadPNG(t, "panel-5.0-3440x1440.png")
	panel := cropRGBA(src, src.Bounds())
	place := panelPlace{Left: 0.8, Top: 0, Right: 276.4, Bottom: 503, Row: 26.5, MassY: 106}
	for _, size := range []float64{0.7, 0.75, 0.8, 1, 1.5} { // 1080p to 4K
		img := resize(panel, size)
		at := func(r image.Rectangle) image.Rectangle {
			k := func(v int) int { return int(float64(v) * size) }
			return image.Rect(k(r.Min.X), k(r.Min.Y), k(r.Max.X), k(r.Max.Y))
		}
		cases := []struct {
			area image.Rectangle
			want int
		}{{place.resistanceValue(), 55}}
		for i, want := range []int{89, 34, 98, 80, 97} {
			x := 40 // after the point
			if want == 34 || want == 97 {
				x = 49
			}
			y := 295 + int(float64(i)*20.2)
			cases = append(cases, struct {
				area image.Rectangle
				want int
			}{image.Rect(x-6, y, 82, y+20), want})
		}
		for _, c := range cases {
			if got, ok := readPercentAt(img, at(c.area)); !ok || got != c.want {
				t.Errorf("size %v: %d (%v), want %d", size, got, ok, c.want)
			}
		}
		if got, ok := readPercentAt(img, at(image.Rect(180, 92, 262, 120))); ok {
			t.Errorf("size %v: the mass is not a percentage: %d", size, got)
		}
	}
}

func TestDigitsOfMass(t *testing.T) {
	for name, want := range map[string]int{"panel-5.0-3440x1440.png": 5, "mass-12083.png": 5} {
		img := loadPNG(t, name)
		p := panelPlace{Left: 0.8, Top: 0, Right: 276.4, Bottom: 503, Row: 26.5, MassY: 106}
		if name == "mass-12083.png" {
			p = panelPlace{Left: 42, Top: 25, Right: 306, Bottom: 500, Row: 25.4, MassY: 127}
		}
		n, sure := readMassAt(img, massArea(p), p.Row)
		if len(number(float64(n))) != want || sure < 0.75 {
			t.Errorf("%s: %d %.2f", name, n, sure)
		}
	}
}
