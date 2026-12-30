package main

import (
	"fmt"
	"image"
	"testing"
	"time"
)

// White digits over the lit side of a rock, in the real game.
func TestThinDistance(t *testing.T) {
	for _, want := range []float64{271.6, 377.3, 142.8, 209.3, 505.2} {
		img := loadPNG(t, fmt.Sprintf("distance-%.1f.png", want))
		for _, k := range []float64{1, 0.75, 1.5} {
			if m, ok := readDistance(resize(img, k), 1440*k); !ok || m.Distance != want {
				t.Errorf("%.1f at %.2f: %.1f %v", want, k, m.Distance, ok)
			}
		}
	}
	if m, ok := readDistance(image.NewRGBA(image.Rect(0, 0, 380, 270)), 1440); ok {
		t.Fatal(m)
	}
}

func TestScaleMoved(t *testing.T) {
	part := loadPNG(t, "laser-moved-256.png")
	img := image.NewRGBA(image.Rect(0, 0, 3440, 1440))
	for y := range part.Rect.Dy() {
		copy(img.Pix[img.PixOffset(1240, 520+y):], part.Pix[part.PixOffset(0, y):part.PixOffset(0, y)+part.Rect.Dx()*4])
	}
	s := &screenReader{scale: image.Rect(1000, 530, 1144, 1005)} // where it was before
	if m, ok := s.readLaser(img, nil, 1440); !ok || m.Distance != 256+laserToName {
		t.Fatal(m, ok)
	}
}

func TestDistanceWithoutView(t *testing.T) {
	e, c, _ := testEngine(t)
	at := beltOrigin.add(vec3{0, 60000, 0})
	look := camBasis(vec3{174, 3, 96})
	aim := func(seen bool) *rock {
		for range 8 {
			c.step(e, at, "NyxStar")
			e.view = nil
			if seen {
				e.view, e.viewAt = &look, c.t
			}
			m := marker{Distance: 271.6, Error: 0.5}
			e.takeScan(bexalite, &m, &at, true, nil, c.t)
		}
		rocks := e.current().Rocks
		return rocks[len(rocks)-1]
	}
	if r := aim(false); r.Pos.distance(at) < 250 || r.Pos.distance(at) > 300 || r.Err < noSide {
		t.Fatal(r.Pos.distance(at), r.Err)
	}
	c.t = c.t.Add(time.Minute)
	if r := aim(true); r.Pos.distance(at.add(look.Forward.scale(271.6))) > 10 || r.Err > settledErr {
		t.Fatal(r.Pos.distance(at), r.Err)
	}
}
