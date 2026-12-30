package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
	"time"
)

func TestOwnOverlayIsNotRead(t *testing.T) {
	crop := loadPNG(t, "debug-5.0-3440x1440.png")
	full := image.NewRGBA(image.Rect(0, 0, 3440, 1440))
	draw.Draw(full, image.Rect(2440, 0, 3440, 460), crop, crop.Rect.Min, draw.Src)
	if f, err := os.Open(os.Getenv("ROCK_FRAME")); err == nil { // a whole screenshot, for the Windows reader
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		draw.Draw(full, full.Rect, img, img.Bounds().Min, draw.Src)
	}
	clean := readDebugText(cropRGBA(full, debugArea(3440, 1440)), debugSizes[0], true)

	e, c, _ := testEngine(t)
	pos := e.plan().Stops[0].Pos.add(vec3{-9000, -16000, 3000})
	c.step(e, pos, "NyxStar")
	e.startRoute()
	e.setBase(pos.add(vec3{2000, 3000, 0}))
	var own ownPictures
	now := time.Now()
	for i := range 3 { // the last one shown is not yet, or no longer, the only one on the screen
		for range 12 {
			pos = pos.add(vec3{20, 35, float64(i * 10)})
			c.step(e, pos, "NyxStar")
		}
		v := e.overlay()
		m, g := drawMap(v, overlayScale(1440)), drawGuide(v, overlayScale(1440))
		at, over := image.Pt(3440-m.Rect.Dx(), 389), image.Pt((3440-g.Rect.Dx())/2, 461)
		own.put(1, m, at, now)
		own.put(2, g, over, now)
		if i == 1 {
			draw.Draw(full, m.Rect.Add(at), m, image.Point{}, draw.Over)
			draw.Draw(full, g.Rect.Add(over), g, image.Point{}, draw.Over)
		}
		now = now.Add(200 * time.Millisecond)
	}
	seen := cropRGBA(full, full.Rect)
	own.hide(seen, image.Point{}, now)
	if dir := os.Getenv("ROCK_PICTURES"); dir != "" {
		for name, img := range map[string]image.Image{"seen": full, "read": seen} {
			f, _ := os.Create(dir + "/own-" + name + ".png")
			png.Encode(f, img)
			f.Close()
		}
	}
	part := cropRGBA(full, debugArea(3440, 1440))
	own.hide(part, debugArea(3440, 1440).Min, now)
	for name, img := range map[string]*image.RGBA{"whole": cropRGBA(seen, debugArea(3440, 1440)), "part": part} {
		r := readDebugText(img, debugSizes[0], true)
		if !r.OK || r.Pos != clean.Pos || r.Zone != clean.Zone || r.Place != clean.Place || r.Verified != clean.Verified {
			t.Fatalf("%s: %+v instead of %+v", name, r, clean)
		}
	}
	// Long gone pictures leave the screen alone.
	own.put(1, nil, image.Point{}, now)
	own.put(2, nil, image.Point{}, now)
	later := cropRGBA(full, full.Rect)
	own.hide(later, image.Point{}, now.Add(2*time.Second))
	if string(later.Pix) != string(full.Pix) {
		t.Fatal("still blacked out")
	}
}
