package main

import (
	"image"
	"image/draw"
	"testing"
	"time"
)

var spoiled = [2]wordList{{
	{"MASS:", 139, 148, 44, 12}, {"RESISTANCE:", 139, 168, 92, 16}, {"INSTABILITY:", 138, 200, 90, 12}, {"304.13", 316, 200, 48, 11},
	{"2s.92scU", 293, 262, 72, 18}, {"lø.usyi", 140, 336, 62, 23}, {"27.78%", 139, 366, 52, 14}, {"7.2590", 138, 384, 45, 16}, {"54.49%", 139, 408, 52, 11},
	{"LINDINIUM", 212, 346, 64, 14}, {"CPRE)", 280, 347, 36, 16}, {"585", 336, 348, 26, 12},
	{"LINDINIUM", 212, 368, 64, 11}, {"(ORE)", 280, 368, 36, 12}, {"385", 336, 368, 26, 12},
	{"TUAGSTEN", 212, 384, 67, 15}, {"(ORE)", 284, 388, 36, 12}, {",", 326, 396, 2, 4}, {"530", 336, 388, 26, 12}, {"INEKMATERIALS", 212, 404, 112, 16},
}, {
	{"MASS:", 139, 148, 44, 12}, {"RESISTANCE:", 139, 168, 92, 17}, {"INSTABILITY:", 138, 200, 90, 12}, {"304.13", 316, 200, 49, 12},
	{"LIND\"JUMCPRE)", 212, 348, 104, 15}, {"sss", 336, 347, 26, 12},
	{"27.78%", 138, 366, 54, 14}, {"LINDINIUMCORE'", 212, 368, 104, 12}, {"305", 335, 368, 26, 12},
	{"7.25%", 138, 384, 46, 16}, {"TU'CSTEN", 212, 384, 68, 16}, {"CORE)", 283, 388, 37, 12}, {"530", 335, 388, 26, 12},
	{"54.49%", 138, 408, 52, 11}, {"INERMATERIALS", 212, 404, 112, 17},
}}

// recorded gives those words, and nothing when it is asked again.
type recorded struct {
	corner image.Point
	reads  int
}

func (r *recorded) Read(*image.RGBA) ([]ocrWord, error) {
	r.reads++
	if r.reads > 2 {
		return nil, nil
	}
	out := append([]ocrWord(nil), spoiled[r.reads-1]...)
	for i := range out {
		w := &out[i]
		w.X, w.Y, w.W, w.H = (w.X-float64(r.corner.X))*2, (w.Y-float64(r.corner.Y))*2, w.W*2, w.H*2
	}
	return out, nil
}

func TestSpoiledShareIsReadAgain(t *testing.T) {
	place, ok := findPanel(spoiled[0])
	if !ok {
		t.Fatal("no panel")
	}
	read := func(img *image.RGBA) scanResult {
		s := &screenReader{ocr: &recorded{corner: place.rect().Intersect(img.Rect).Min}}
		r, _, ok := s.readPanel(img, place)
		if !ok || len(r.Parts) != 4 {
			t.Fatalf("%+v", r)
		}
		return r
	}
	img := image.NewRGBA(image.Rect(0, 0, 460, 520))
	draw.Draw(img, img.Rect, image.Black, image.Point{}, draw.Src)
	// Nothing is printed there: what is left to 100 % stands in for it.
	if r := read(img); !r.Parts[0].About || r.Parts[0].Percent != 10.48 || r.Parts[0].Quality != 585 || r.complete() {
		t.Fatalf("%+v", r)
	}
	pic := loadPNG(t, "shares.png")
	draw.Draw(img, pic.Rect.Add(image.Pt(110, 310)), pic, image.Point{}, draw.Src)
	if r := read(img); r.Parts[0] != (part{10.46, "LINDINIUM (ORE)", 585, false}) || r.Parts[1].Quality != 305 || r.Parts[2].Percent != 7.25 || r.SCU != 25.92 || !r.complete() {
		t.Fatalf("%+v", r)
	}
}

func TestSharesThatMayBe(t *testing.T) {
	for _, text := range []string{"10.46%", "10:46%\"", "1046%", "10346%", "10.46yi", "410.46%", "10.4690"} {
		r := shareRow{may: map[float64]int{}}
		if r.hears(text); r.may[10.46] == 0 && text != "410.46%" {
			t.Errorf("%s: %v", text, r.may)
		}
	}
}

// Row by row the shares come, and the rest is divided anew.
func TestSharesAreGuessedUntilRead(t *testing.T) {
	const ore, other = "LINDINIUM (ORE)", "TUNGSTEN (ORE)"
	rows := func(read ...float64) []part {
		in := []shareRow{{part: part{Name: ore, Quality: 585}}, {part: part{Name: ore, Quality: 305}}, {part: part{Name: other, Quality: 530}}, {part: part{Name: inert}}}
		for i, v := range read {
			if v > 0 {
				in[i].sure = []float64{v}
			}
		}
		out, ok := guessShares(in)
		if !ok {
			t.Fatal("not guessed")
		}
		return out
	}
	one := rows(0, 0, 0, 54.49)
	if one[0].Percent != 15.17 || !one[0].About || one[3].About {
		t.Fatalf("%+v", one)
	}
	two := betterParts(one, rows(0, 27.78, 0, 54.49))
	if two[0].Percent != 8.86 || two[1].Percent != 27.78 || two[1].About {
		t.Fatalf("%+v", two)
	}
	if again := betterParts(two, one); again[1].Percent != 27.78 || again[0].Percent != 8.86 {
		t.Fatalf("a read share is lost: %+v", again)
	}
	whole := []part{{10.46, ore, 585, false}, {27.78, ore, 305, false}, {7.25, other, 530, false}, {54.49, inert, 0, false}}
	if all := betterParts(two, whole); total(all) != total(whole) || !(scanResult{Parts: all}).complete() {
		t.Fatalf("%+v", all)
	}
	if kept := betterParts(whole, two); !(scanResult{Parts: kept}).complete() {
		t.Fatalf("%+v", kept)
	}
	// Guessed shares tell nothing about whose rock it is.
	if same, known := alike(scanResult{Parts: one}, scanResult{Parts: one}); same != 0 || known != 0 {
		t.Fatal(same, known)
	}
	if _, ok := guessShares([]shareRow{{part: part{Name: ore}, sure: []float64{10}}, {part: part{Name: ore}}}); ok {
		t.Fatal("rows are missing there")
	}
}

func TestGuessIsPutRight(t *testing.T) {
	e, c, _ := testEngine(t)
	s := scanResult{Name: "LINDINIUM (ORE)", Mass: 22356, Resistance: 37, Instability: 304.13, SCU: 25.92}
	guessed := []part{{10.48, "LINDINIUM (ORE)", 585, true}, {27.78, "LINDINIUM (ORE)", 305, false}, {7.25, "TUNGSTEN (ORE)", 530, false}, {54.49, inert, 0, false}}
	ship := e.plan().Stops[0].Pos.add(vec3{0, 0, 30000})
	c.step(e, ship, "NyxStar")
	before := len(e.current().Rocks)
	look := func(parts []part, n int) *rock {
		for range n {
			c.t = c.t.Add(350 * time.Millisecond)
			e.takeReading(debugReading{OK: true, Verified: true, Pos: ship, Place: "NyxStar"}, c.t)
			s.Parts = append([]part(nil), parts...)
			e.takeScan(s, &marker{Distance: 110, Error: 0.05}, &ship, true, nil, c.t)
		}
		m, i := e.db.find(e.lastScan)
		if m == nil || i < 0 {
			t.Fatal("not recorded")
		}
		return m.Rocks[i]
	}
	if r := look(guessed, 12); len(r.Parts) != 4 || !r.Parts[0].About || r.best() != 585 {
		t.Fatalf("%+v", r.Parts)
	}
	read := append([]part(nil), guessed...)
	read[0].Percent, read[0].About = 10.46, false
	if r := look(read, 4); r.Parts[0].About || r.Parts[0].Percent != 10.46 || len(e.current().Rocks) != before+1 {
		t.Fatalf("%+v", r.Parts)
	}
}

func BenchmarkReadShares(b *testing.B) {
	place, _ := findPanel(spoiled[0])
	img := image.NewRGBA(image.Rect(0, 0, 460, 520))
	pic := loadPNG(b, "shares.png")
	draw.Draw(img, pic.Rect.Add(image.Pt(110, 310)), pic, image.Point{}, draw.Src)
	for b.Loop() {
		s := &screenReader{ocr: &recorded{corner: place.rect().Min}}
		s.readPanel(img, place)
	}
}
