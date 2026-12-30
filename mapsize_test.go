package main

import (
	"os"
	"testing"
)

func at(km ...float64) *rock { return &rock{Pos: vec3{km[0] * 1000, km[1] * 1000, km[2] * 1000}} }

// A map is a volume; what doesn't fit into it is on another one.
func TestMapSize(t *testing.T) {
	size := defaultMapSize
	m := &place{Rocks: []*rock{at(0, 0, 0), at(600, 0, 0)}}
	box, _ := m.box()
	for _, c := range []struct {
		p    *rock
		want bool
	}{{at(999, 0, 0), true}, {at(1001, 0, 0), false}, {at(-399, 999, -999), true}, {at(-401, 0, 0), false}, {at(300, 0, 1001), false}} {
		if box.takes(c.p.Pos, size) != c.want {
			t.Error(c.p.Pos)
		}
	}
	// A map that is larger keeps all it has, and doesn't grow.
	m.Rocks = append(m.Rocks, at(1500, 0, 0))
	box, _ = m.box()
	if !box.takes(at(1400, 900, 0).Pos, size) || box.takes(at(1501, 0, 0).Pos, size) {
		t.Fatal("large map")
	}
	for _, c := range []struct {
		o    *place
		want bool
	}{
		{&place{Rocks: []*rock{at(1400, 10, 0), at(1700, 10, 0)}}, false},  // beside it, too long together
		{&place{Rocks: []*rock{at(1400, 0, 0), at(1700, 0, 0)}}, true},     // over it
		{&place{Rocks: []*rock{at(200, 100, 0), at(900, 900, 0)}}, true},   // fits
		{&place{Rocks: []*rock{at(200, 100, 0), at(900, 1100, 0)}}, false}, // does not
		{&place{Base: &base{Pos: vec3{1e5, 1e5, 0}}}, true}, {&place{}, false},
	} {
		if m.meets(c.o, size) != c.want {
			t.Errorf("%v", c.o)
		}
	}
	// The old settings are gone, the rocks are not.
	path := t.TempDir()
	os.WriteFile(path+"/rocks.json", []byte(`{"seq":9,"maps":[{"id":1,"rocks":[{"id":2,"pos":[1,2,3]},{"id":3,"pos":[3000000,2,3]}]}],"settings":{"cluster_meters":9,"margin_percent":15,"map_radius_km":5000,"arrive_meters":50}}`), 0600)
	e, err := newEngine(path)
	if err != nil || e.db.Settings.MapSize != defaultMapSize || len(e.current().Rocks) != 2 || e.mapNear(vec3{3e6, 2, 3}) == nil {
		t.Fatal(err, e.db.Settings)
	}
	s := e.db.Settings
	s.MapSize = vec3{0, 1000, 1000}
	if e.run(command{Do: "settings", Values: &s}) == nil {
		t.Fatal("no size")
	}
	s.MapSize = vec3{2000, 300, 300}
	if err := e.run(command{Do: "settings", Values: &s}); err != nil || e.db.Settings.MapSize != s.MapSize {
		t.Fatal(err)
	}
}

func TestMapAround(t *testing.T) {
	e, c, _ := testEngine(t)
	first := e.plan().Stops[0]
	settle := func() float64 {
		for range 100 {
			c.step(e, first.Pos.add(vec3{0, 0, 120e3}), "NyxStar")
			e.overlay()
		}
		return e.overlay().Radius
	}
	if r := settle(); r > aroundRadius*1.01 || r < aroundRadius*0.95 {
		t.Fatalf("%.0f", r)
	}
	e.goTo(first.Rocks[0])
	if r := settle(); r < 120e3 {
		t.Fatalf("%.0f", r)
	}
}
