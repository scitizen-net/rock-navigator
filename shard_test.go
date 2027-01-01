package main

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMapsBelongToTheirShard(t *testing.T) {
	e, c, _ := testEngine(t)
	nyx := e.mapID
	c.step(e, beltOrigin, "NyxStar")
	e.run(command{Do: "start"})
	if e.mapID != nyx || !e.guiding {
		t.Fatal("the points of this shard are here")
	}
	// The same place on another shard: an empty map, no route.
	e.setShard("pub_use1b_13459838_2")
	c.step(e, beltOrigin, "NyxStar")
	if e.current() != nil || e.guiding {
		t.Fatal("the map of another shard is still shown")
	}
	for i := range 6 {
		scanFrom(e, c, bexalite, beltOrigin.add(vec3{200, 0, 0}), beltOrigin.add(vec3{float64(i) * 6, 0, 0}))
	}
	other := e.current()
	if other == nil || other.ID == nyx || other.Shard != "pub_use1b_13459838_2" || len(other.Rocks) != 1 {
		t.Fatalf("%+v", other)
	}
	// Opened by hand it can be looked at, but not flown.
	e.run(command{Do: "map_open", ID: nyx})
	if v := e.overlay(); !v.Foreign || len(v.Plan.Stops) != 0 {
		t.Fatal("shown in the game")
	}
	if e.run(command{Do: "start"}) == nil {
		t.Fatal("no route on another shard")
	}
	// Back again: the old map, and new rocks go into it.
	e.setShard(nyxShard)
	c.step(e, beltOrigin, "NyxStar")
	if e.mapID != nyx {
		t.Fatal("the old map must open")
	}
	rocks := len(e.current().Rocks)
	s := bexalite
	s.Mass, s.Parts = 9100, []part{{70, "GOLD (ORE)", 500, false}, {30, "INERT MATERIALS", 0, false}}
	for i := range 6 {
		scanFrom(e, c, s, beltOrigin.add(vec3{4000, 0, 0}), beltOrigin.add(vec3{3900 + float64(i)*6, 0, 0}))
	}
	if e.mapID != nyx || len(e.current().Rocks) != rocks+1 {
		t.Fatalf("map %d, %d rocks", e.mapID, len(e.current().Rocks))
	}
}

// An old base keeps its rocks.
func TestOldBaseIsKept(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "rocks.json"), []byte(`{"seq":9,"maps":[{"id":1,"name":"Nyx · 15 точек","system":"Nyx","rocks":[{"id":2,"name":"GOLD (ORE)","pos":[1,2,3],"err":5},{"id":9,"name":"BERYL (RAW)","pos":[4,5,6],"err":5}]}],"bases":[],"settings":{"cluster_meters":1500,"margin_percent":15,"map_radius_km":100,"arrive_meters":500,"sound":true,"overlay":true}}`), 0600)
	e, err := newEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m := e.current(); len(m.Rocks) != 2 || e.db.Settings.MapSize != defaultMapSize {
		t.Fatalf("%+v %+v", m, e.db.Settings)
	}
}

func TestShardName(t *testing.T) {
	e, _, _ := testEngine(t)
	m := e.current()
	note, name := e.about(m), "eastern_cosmology"
	if err := e.run(command{Do: "map_rename", ID: m.ID, Name: m.Name, Note: &note, Shard: &name}); err != nil {
		t.Fatal(err)
	}
	if e.shardLabel(m.Shard) != name || m.Note != "" || !strings.Contains(e.about(m), name) || m.Shard != nyxShard {
		t.Fatalf("%q %q", e.about(m), m.Note)
	}
}

// A row as the game prints it, with an invented number.
func TestReadsShard(t *testing.T) {
	img := loadPNG(t, "shard.png")
	g := whiteness(img)
	if s, row := readShard(&g, 11); s != "pub_use1b_13459838_581" || row == 0 {
		t.Fatalf("%q %d", s, row)
	}
	// With its end hidden it is not another shard.
	for x := 238; x < img.Rect.Dx(); x++ {
		for y := range img.Rect.Dy() {
			img.SetRGBA(x, y, img.RGBAAt(2, 14))
		}
	}
	g = whiteness(img)
	if s, row := readShard(&g, 11); s != "" || row == 0 {
		t.Fatalf("%q %d", s, row)
	}
}

func TestShardFromTheScreen(t *testing.T) {
	e, c, _ := testEngine(t)
	other := nyxShard + "7"
	read := func(shard string, times int) {
		for range times {
			c.t = c.t.Add(400 * time.Millisecond)
			e.takeReading(debugReading{shard: shard, shardRow: 110}, c.t)
		}
	}
	e.newGame()
	if e.shard != "" {
		t.Fatal("a new game can be on any shard")
	}
	if read("", 1); !e.shardComes(c.t) {
		t.Fatal("it is printed and has to be waited for")
	}
	if read(nyxShard, 2); e.shard != "" {
		t.Fatal("too soon")
	}
	if read(nyxShard, 1); e.shard != nyxShard || e.shardComes(c.t) || !e.shardSettled() {
		t.Fatalf("%q", e.shard)
	}
	read(other, 5)
	read("", 3)
	read(nyxShard, 1)
	if read(other, 9); e.shard != nyxShard || e.shardSettled() {
		t.Fatalf("%q", e.shard)
	}
	if read(other, 1); e.shard != other {
		t.Fatalf("%q", e.shard)
	}
	e.newGame()
	if read("", 24); !e.shardComes(c.t) {
		t.Fatal("waits")
	}
	if read("", 4); e.shardComes(c.t) {
		t.Fatal("waits for ever")
	}
}

func TestReadsShardWithZero(t *testing.T) {
	g := whiteness(loadPNG(t, "shard-zero.png"))
	if s, _ := readShard(&g, 11); s != "pub_use1b_13459838_025" {
		t.Fatalf("%q", s)
	}
}

func TestNoMapBeforeTheShardIsKnown(t *testing.T) {
	e, c, _ := testEngine(t)
	nyx := e.mapID
	e.newGame()
	c.step(e, beltOrigin, "NyxStar")
	if v := e.overlay(); !v.Hidden || v.Plan.Cube != nil {
		t.Fatal("it may be the map of another shard")
	}
	if e.mapNear(beltOrigin) != nil || e.mapID != nyx {
		t.Fatal("no map can be chosen yet")
	}
	e.setShard("pub_use1b_13459838_040")
	c.step(e, beltOrigin, "NyxStar")
	if e.current() != nil {
		t.Fatal("the map of another shard is shown")
	}
	e.newGame()
	e.setShard(nyxShard)
	c.step(e, beltOrigin, "NyxStar")
	if v := e.overlay(); e.mapID != nyx || v.Hidden || v.Plan.Cube == nil {
		t.Fatal("this shard's map must open")
	}
	// In the menu coordinates are printed too, but no shard.
	menu := func(times int) overlayView {
		for range times {
			c.t = c.t.Add(3 * time.Second)
			e.takeReading(debugReading{OK: true, Verified: true, Pos: beltOrigin, whole: true}, c.t)
		}
		return e.overlay()
	}
	if menu(1); e.shard != nyxShard {
		t.Fatal("once is not enough")
	}
	if v := menu(3); e.shard != "" || !v.Hidden || v.Status != "Не в игре" {
		t.Fatalf("%q %q", e.shard, v.Status)
	}
	c.t = c.t.Add(time.Minute)
	if v := e.overlay(); v.Status != "Нет координат: r_DisplayInfo 2" {
		t.Fatalf("%q", v.Status)
	}
	e.endGame()
	if e.unsure(nyxShard) {
		t.Fatal("without the game every map can be looked at")
	}
}

func TestDisplayInfoIsOn(t *testing.T) {
	img := loadPNG(t, "debug-5.0-3440x1440.png")
	if !textPrinted(img, 11) {
		t.Fatal("its rows are there")
	}
	if textPrinted(image.NewRGBA(image.Rect(0, 0, 600, 300)), 11) {
		t.Fatal("nothing is there")
	}
}
