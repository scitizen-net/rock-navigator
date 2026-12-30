package main

import (
	"image"
	"image/draw"
	"testing"
	"time"
)

func TestReaderFollowsText(t *testing.T) {
	crop := loadPNG(t, "debug-5.0-3440x1440.png")
	full := image.NewRGBA(image.Rect(0, 0, 3440, 1440))
	draw.Draw(full, image.Rect(2440, 0, 3440, 460), crop, crop.Rect.Min, draw.Src)
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	e.now = func() time.Time { return at }
	s := &screenReader{engine: e}
	var spent time.Duration
	for i := 0; i < 5; i++ {
		start := time.Now()
		if i == 0 {
			s.take(full, true, at)
		} else {
			s.take(cropRGBA(full, debugArea(3440, 1440)), false, at)
			spent += time.Since(start)
		}
		if i == 0 && e.havePosition() {
			t.Fatal("a single reading is taken")
		} else if i > 0 && (!e.havePosition() || e.posAt != at || e.system != "Nyx") {
			t.Fatalf("frame %d: %v system %q", i, e.pos, e.system)
		}
		at = at.Add(positionEvery)
	}
	t.Log("one frame:", spent/4)
}

func TestSearchRestsInFastFlight(t *testing.T) {
	for _, c := range []struct{ step, want float64 }{{0, 1}, {60, 1}, {200, 0}} { // four steps a second
		e, clock, _ := testEngine(t)
		e.db.Settings.Overlay = false // no names to look for
		p := beltOrigin
		for range 20 {
			p = p.add(vec3{c.step, 0, 0})
			clock.step(e, p, "NyxStar")
		}
		s := &screenReader{engine: e, ocr: noWords{}}
		at := clock.t
		s.lastFind, s.lastScan = at.Add(-2*time.Second), at.Add(-2*time.Second)
		if got := s.wantsWhole(at); got != (c.want == 1) {
			t.Errorf("%.0f m/s: %v", c.step*4, got)
		}
		s.panel = &panelPlace{}
		if !s.wantsWhole(at) {
			t.Errorf("%.0f m/s: the panel is not read", c.step*4)
		}
	}
}

type noWords struct{}

func (noWords) Read(*image.RGBA) ([]ocrWord, error) { return nil, nil }
