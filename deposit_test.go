package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const inert = "INERT MATERIALS"

// A deposit and the pieces it broke into, as scanned.
var (
	whole = scanResult{Name: "BEXALITE (RAW)", Mass: 21005, Resistance: 30, Instability: 793.01, SCU: 21.52,
		Parts: []part{{11.38, "BEXALITE (RAW)", 632, false}, {76.83, "BEXALITE (RAW)", 302, false}, {2.75, "GOLD (ORE)", 553, false}, {3.45, "BORASE (ORE)", 584, false}, {5.56, inert, 0, false}}}
	pieces = []scanResult{
		{Name: "BEXALITE (RAW)", Mass: 2067, Resistance: 43, Instability: 38.59, SCU: 2.09, Parts: []part{{2.12, "BEXALITE (RAW)", 632, false}, {97.87, "BEXALITE (RAW)", 302, false}}},
		{Name: "BEXALITE (RAW)", Mass: 2556, Resistance: 44, Instability: 47.73, SCU: 2.59, Parts: []part{{18.71, "BEXALITE (RAW)", 632, false}, {81.28, "BEXALITE (RAW)", 302, false}}},
		{Name: "BEXALITE (RAW)", Mass: 2916, Resistance: 34, Instability: 24.11, SCU: 3.23, Parts: []part{{7.07, "BEXALITE (RAW)", 632, false}, {16.21, "BEXALITE (RAW)", 302, false}, {17.12, "GOLD (ORE)", 553, false}, {22.83, "BORASE (ORE)", 584, false}, {36.75, inert, 0, false}}},
		{Name: "BEXALITE (RAW)", Mass: 2279, Resistance: 42, Instability: 42.55, SCU: 2.31, Parts: []part{{0.29, "BEXALITE (RAW)", 632, false}, {99.70, "BEXALITE (RAW)", 302, false}}},
		{Name: "BEXALITE (RAW)", Mass: 2563, Resistance: 43, Instability: 47.86, SCU: 2.60, Parts: []part{{7.61, "BEXALITE (RAW)", 632, false}, {92.38, "BEXALITE (RAW)", 302, false}}},
		{Name: "BEXALITE (RAW)", Mass: 5008, Resistance: 44, Instability: 92.32, SCU: 5.01, Parts: []part{{17.64, "BEXALITE (RAW)", 632, false}, {81.66, "BEXALITE (RAW)", 302, false}, {0.69, "GOLD (ORE)", 553, false}, {0, inert, 0, false}}},
	}
	last = scanResult{Name: "BEXALITE (RAW)", Mass: 592, Resistance: 42, Instability: 11.05, SCU: -1, Extraction: true, Parts: []part{{100, "BEXALITE (RAW)", 302, false}}}
	// A true neighbour with the same qualities, as they are found too.
	neighbour = scanResult{Name: "BEXALITE (RAW)", Mass: 14507, Resistance: 27, Instability: 219.36, SCU: 19.44,
		Parts: []part{{8.21, "BEXALITE (RAW)", 632, false}, {33.05, "BEXALITE (RAW)", 302, false}, {58.74, inert, 0, false}}}
)

// far from the points of the map, on the same map.
var alone = beltOrigin.add(vec3{40000, 40000, 40000})

func (l *look) scan(s scanResult, at vec3, distance bool) {
	for i := range 24 {
		ship := l.ship.add(vec3{float64(i%6) * 6, float64(i%4) * 5, float64(i%5) * 4})
		if distance {
			scanFrom(l.e, l.c, s, at, ship)
		} else {
			l.c.step(l.e, ship, "NyxStar")
			l.e.takeScan(s, nil, &ship, false, nil, l.c.t)
		}
		l.see()
	}
	l.pause(7 * time.Second)
}

func start(t *testing.T) (*look, *place, vec3) {
	l := newLook(t, 1)
	l.ship = alone
	at := alone.add(vec3{60, 0, 0})
	l.scan(whole, at, true)
	m := l.e.current()
	if n := len(m.Rocks); n != 31 || !slices.Equal(l.took(), []string{"scanning", "saved"}) {
		t.Fatalf("%d rocks", n)
	}
	return l, m, at
}

// The rock is broken right after it was found.
func TestPiecesAreNoRocks(t *testing.T) {
	for _, distance := range []bool{true, false} {
		l, m, at := start(t)
		for i, s := range append(slices.Clone(pieces), last) {
			l.scan(s, at.add(vec3{float64(i * 10), 30, -20}), distance)
		}
		if said := l.took(); len(m.Rocks) != 31 || len(said) != 0 {
			t.Fatalf("distance %v: %d rocks, said %q", distance, len(m.Rocks), said)
		}
	}
}

func TestNeighbourIsNoPiece(t *testing.T) {
	l, m, at := start(t)
	l.scan(neighbour, at.add(vec3{0, 400, 0}), true)
	if len(m.Rocks) != 32 || !slices.Equal(l.took(), []string{"scanning", "saved"}) {
		t.Fatalf("%d rocks", len(m.Rocks))
	}
}

func TestDepositCloses(t *testing.T) {
	l, m, at := start(t)
	l.c.t = l.c.t.Add(closesAfter)
	for _, distance := range []bool{true, false} {
		l.scan(neighbour, at.add(vec3{0, 700, 0}), distance)
	}
	if said := l.took(); len(m.Rocks) != 31 || len(said) != 0 {
		t.Fatalf("%d rocks, said %q", len(m.Rocks), said)
	}
	l.scan(whole, at, true)
	if said := l.took(); !slices.Equal(said, []string{"known"}) {
		t.Fatalf("its own rock: %q", said)
	}
	// Seen from the closed one, but 1.2 km from it: a deposit of its own.
	stops := len(l.e.plan().Stops)
	l.scan(neighbour, at.add(vec3{0, 1200, 0}), true)
	if len(m.Rocks) != 32 || len(l.e.plan().Stops) != stops+1 {
		t.Fatalf("%d rocks, %d stops, were %d", len(m.Rocks), len(l.e.plan().Stops), stops)
	}
	// One more beside that joins it.
	x := neighbour
	x.Mass, x.Instability, x.Resistance, x.SCU = 30100, 400.5, 12, 40.4
	x.Parts = []part{{20, "BEXALITE (RAW)", 700, false}, {80, inert, 0, false}}
	l.scan(x, at.add(vec3{0, 1350, 0}), true)
	if len(m.Rocks) != 33 || len(l.e.plan().Stops) != stops+1 {
		t.Fatalf("%d rocks, %d stops", len(m.Rocks), len(l.e.plan().Stops))
	}
}

func TestPiecesWithoutSize(t *testing.T) {
	l, m, at := start(t)
	for _, s := range pieces {
		s.SCU = -1
		l.scan(s, at.add(vec3{40, 0, 0}), false)
	}
	if said := l.took(); len(m.Rocks) != 31 || len(said) != 0 {
		t.Fatalf("%d rocks, said %q", len(m.Rocks), said)
	}
}

func TestRocksOfOneDeposit(t *testing.T) {
	rock := func(name string, mass, resistance, instability, scu float64, parts ...part) scanResult {
		return scanResult{Name: name, Mass: mass, Resistance: resistance, Instability: instability, SCU: scu, Parts: parts}
	}
	const iron, ice, torite = "IRON (ORE)", "RAW ICE", "TORITE (ORE)"
	for _, rocks := range [][]scanResult{{
		rock(iron, 36094, 0, 48.44, 35.55, part{15.62, iron, 521, false}, part{73.22, iron, 325, false}, part{11.15, inert, 0, false}),
		rock(iron, 20489, 0, 27.23, 21.34, part{14.84, iron, 521, false}, part{68.33, iron, 325, false}, part{16.81, inert, 0, false}),
		rock(iron, 17016, 0, 22.33, 19.03, part{13.18, iron, 521, false}, part{63.29, iron, 325, false}, part{23.51, inert, 0, false}),
		rock(iron, 16734, 0, 22.63, 15.68, part{10.64, iron, 521, false}, part{83.44, iron, 325, false}, part{5.91, inert, 0, false}),
	}, {
		rock(ice, 7294, 0, 0, 51.06, part{10.96, ice, 561, false}, part{37.54, ice, 322, false}, part{51.49, inert, 0, false}),
		rock(ice, 4495, 0, 0, 31.46, part{12.81, ice, 659, false}, part{64.20, ice, 322, false}, part{22.98, inert, 0, false}),
		rock(ice, 2846, 0, 0, 19.92, part{15.68, ice, 561, false}, part{62.76, ice, 322, false}, part{21.54, inert, 0, false}),
		rock(ice, 2130, 0, 0, 14.91, part{14.61, ice, 561, false}, part{37.66, ice, 322, false}, part{47.71, inert, 0, false}),
	}, {
		rock(torite, 6798, 22, 217.44, 22.06, part{10.62, torite, 528, false}, part{53.61, torite, -1, false}, part{35.76, inert, 0, false}),
		rock(torite, 6028, 23, 198.03, -1, part{12.45, torite, 661, false}, part{55.63, torite, 262, false}, part{31.90, inert, 0, false}),
		rock(torite, 5560, 23, 182.04, 17.56, part{11.44, torite, 661, false}, part{56.13, torite, -1, false}, part{32.41, inert, 0, false}),
	}} {
		for _, distance := range []bool{true, false} {
			l := newLook(t, 1)
			l.ship = alone
			before := 0
			for i, s := range rocks {
				l.scan(s, alone.add(vec3{60, float64(i * 40), 0}), distance)
				if n := len(l.e.current().Rocks); i == 0 {
					before = n
				} else if n != before+i {
					t.Errorf("%s, distance %v: rock %d is not recorded", s.Name, distance, i)
				}
			}
			// The ship's laser heads change what is printed beside the mass.
			again := rocks[len(rocks)-1]
			again.Resistance, again.Instability = 16, again.Instability*1.1+1
			l.pause(lookLasts)
			l.took()
			l.scan(again, alone.add(vec3{60, 80, 0}), false)
			if n := len(l.e.current().Rocks); n != before+len(rocks)-1 || !slices.Equal(l.took(), []string{"known"}) {
				t.Errorf("%s: recorded twice", again.Name)
			}
		}
	}
}

// A point entered by hand waits for its scan, however old it is.
func TestPointStaysOpen(t *testing.T) {
	l := newLook(t, 1)
	l.ship = alone
	l.pause(time.Second)
	if err := l.e.run(command{Do: "point"}); err != nil {
		t.Fatal(err)
	}
	l.c.t = l.c.t.Add(time.Hour)
	l.scan(whole, alone.add(vec3{60, 0, 0}), true)
	if n := len(l.e.current().Rocks); n != 32 {
		t.Fatalf("%d rocks", n)
	}
}

func TestMinedDeposit(t *testing.T) {
	l, m, at := start(t)
	key := func(want, line string) {
		t.Helper()
		if err := l.e.run(command{Do: "mined"}); err != nil {
			t.Fatal(err)
		}
		if n := l.e.overlay().Note; n == nil || n.Head != want || n.Rock != line {
			t.Fatalf("%+v", n)
		}
	}
	stops := len(l.e.plan().Stops)
	key("Месторождение удалено", "нажмите ещё раз для отмены")
	if len(m.Rocks) != 30 || len(l.e.plan().Stops) != stops-1 {
		t.Fatal(len(m.Rocks))
	}
	l.pause(5 * time.Second)
	key("Удаление отменено", "BEXALITE Q632")
	if len(m.Rocks) != 31 || len(l.e.plan().Stops) != stops {
		t.Fatal(len(m.Rocks))
	}
	l.pause(time.Second)
	key("Месторождение удалено", "нажмите ещё раз для отмены")
	l.pause(undoFor)
	if l.e.overlay().Note != nil {
		t.Fatal("still said")
	}
	l.e.dirty = true
	l.e.save()
	raw, err := os.ReadFile(l.e.dir + "/rocks.json")
	if err != nil || strings.Contains(string(raw), "mined") || strings.Contains(string(raw), "21005") {
		t.Fatal("still in the file", err)
	}
	l.took()
	l.scan(last, at, true) // while extracting nothing is recorded
	if said := l.took(); len(m.Rocks) != 30 || len(said) != 0 {
		t.Fatalf("%d rocks, said %q", len(m.Rocks), said)
	}
	l.scan(neighbour, at.add(vec3{20, 30, 0}), true)
	l.scan(whole, at, true)
	said := slices.DeleteFunc(l.took(), func(s string) bool { return s == "scanning" })
	if len(m.Rocks) != 32 || !slices.Equal(said, []string{"saved", "saved"}) || len(l.e.plan().Stops) != stops {
		t.Fatalf("%d rocks, said %q", len(m.Rocks), said)
	}
	// Its own five minutes.
	l.c.t = l.c.t.Add(closesAfter)
	x := neighbour
	x.Mass, x.Instability, x.Resistance, x.SCU = 30100, 400.5, 12, 40.4
	x.Parts = []part{{20, "BEXALITE (RAW)", 700, false}, {80, inert, 0, false}}
	l.scan(x, at.add(vec3{0, 300, 0}), true)
	if len(m.Rocks) != 32 {
		t.Fatal("not closed")
	}
	// The key takes nothing far away.
	l.ship = alone.add(vec3{0, 0, 5000})
	l.pause(time.Second)
	if err := l.e.run(command{Do: "mined"}); err != errNoDeposit || len(m.Rocks) != 32 {
		t.Fatal(err)
	}
}

func TestMinedAndScannedAtOnce(t *testing.T) {
	l, m, at := start(t)
	l.e.run(command{Do: "mined"})
	l.scan(neighbour, at, true)
	if len(m.Rocks) != 31 {
		t.Fatal(len(m.Rocks))
	}
	l.e.run(command{Do: "mined"})
	if len(m.Rocks) != 30 {
		t.Fatal(len(m.Rocks))
	}
}

// The only deposit of a map: the map stays the map of this place.
func TestMinedLastDeposit(t *testing.T) {
	l, m, at := start(t)
	m.Rocks = m.Rocks[30:]
	l.e.changed()
	if err := l.e.run(command{Do: "mined"}); err != nil {
		t.Fatal(err)
	}
	l.pause(time.Second)
	if len(m.Rocks) != 0 || l.e.current() != m {
		t.Fatal("the map is lost")
	}
	l.scan(neighbour, at, true)
	if len(m.Rocks) != 1 || len(l.e.db.Maps) != 1 {
		t.Fatal("another map")
	}
}

func TestExtractionIsNeverRecorded(t *testing.T) {
	for _, missed := range []int{0, 4} {
		l := newLook(t, 1)
		l.ship = alone
		s := neighbour
		s.Extraction = true
		n := 30
		for i := range 40 {
			x := s
			x.Extraction = missed == 0 || i%missed != missed-1
			ship := l.ship.add(vec3{float64(i%6) * 6, 0, 0})
			scanFrom(l.e, l.c, x, alone.add(vec3{60, 0, 0}), ship)
			l.see()
		}
		if m := l.e.db.Maps[0]; len(m.Rocks) != n || len(l.took()) != 0 {
			t.Fatalf("missed every %d: %d rocks", missed, len(m.Rocks))
		}
	}
}

func TestPoorReadingsMakeNoTwin(t *testing.T) {
	l, m, at := start(t)
	poor := whole
	poor.Mass, poor.SCU, poor.Resistance, poor.Instability = whole.Mass, -1, -1, -1
	poor.Parts = []part{{17.38, "BEXALITE (RAW)", 632, false}, {76.23, "BEXALITE (RAW)", 302, false}, {6.39, inert, 0, false}}
	poor.Instability = 88.41
	l.pause(lookLasts)
	l.took()
	for i := range 30 {
		s := whole
		if i < 4 {
			s = poor
		}
		scanFrom(l.e, l.c, s, at, l.ship.add(vec3{float64(i) * 6, 0, 0}))
		l.see()
		if i == 3 && len(m.Rocks) != 32 {
			t.Fatal("the poor ones make no rock: nothing is tested")
		}
	}
	if len(m.Rocks) != 31 {
		t.Fatalf("%d rocks", len(m.Rocks))
	}
}

func TestImagesGoWithTheRocks(t *testing.T) {
	l, m, _ := start(t)
	e := l.e
	picture := func(r *rock) string {
		r.Image = fmt.Sprintf("rock-%d.png", r.ID)
		path := filepath.Join(e.dir, "images", r.Image)
		if err := savePNG(path, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		return path
	}
	there := func(path string) bool { _, err := os.Stat(path); return err == nil }
	do := func(c command) {
		t.Helper()
		if err := e.run(c); err != nil {
			t.Fatal(err)
		}
	}
	other := picture(m.Rocks[0])
	first := picture(m.Rocks[1])
	do(command{Do: "delete", ID: m.Rocks[1].ID})
	if there(first) || !there(other) {
		t.Fatal("deleted in the window")
	}
	last := picture(m.Rocks[len(m.Rocks)-1])
	do(command{Do: "mined"})
	l.pause(undoFor / 2)
	if e.endUndo(); !there(last) {
		t.Fatal("it can still be brought back")
	}
	do(command{Do: "mined"})
	l.pause(undoFor * 2)
	if e.endUndo(); !there(last) {
		t.Fatal("it was brought back")
	}
	do(command{Do: "mined"})
	l.pause(undoFor * 2)
	if e.endUndo(); there(last) || !there(other) {
		t.Fatal("the deposit is gone for good")
	}
	do(command{Do: "map_clear", ID: m.ID})
	if there(other) {
		t.Fatal("the map is cleared")
	}
}

func TestOldBaseKeepsItsRocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rocks.json")
	raw := `{"seq":3,"maps":[{"id":1,"rocks":[
		{"id":2,"tag":"GOL-01","name":"GOLD (ORE)","mass":9000,"pos":[1000,2000,3000],"err":40,"done":true,
		 "samples":[{"from":[1000,1500,3000],"distance":500,"error":1,"dir":[0,1,0],"loose":true}]}]}],"settings":{"map_size":[1000,1000,1000]}}`
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := loadDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	r := db.Maps[0].Rocks[0]
	if r.Tag != "GOL-01" || r.Pos != (vec3{1000, 2000, 3000}) || r.Err != 40 || len(r.Samples) != 1 || r.Samples[0].Dir != nil {
		t.Fatalf("%+v", r)
	}
	e, err := newEngine(filepath.Dir(path))
	if err != nil || len(e.plan().Stops) != 1 {
		t.Fatal(err, "not on the map")
	}
}
