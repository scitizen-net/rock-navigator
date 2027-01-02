package main

import (
	"slices"
	"testing"
)

func TestSearch(t *testing.T) {
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ore := func(id int, x float64, parts ...part) *rock {
		return &rock{ID: id, Name: parts[0].Name, Parts: parts, Pos: vec3{x, 0, 0}, Err: 5}
	}
	e.shard = "here"
	e.db.Maps = []*place{
		{ID: 1, Name: "first", Shard: "here", Rocks: []*rock{
			ore(10, 0, part{10, "GOLD (ORE)", 600, false}, part{20, "BEXALITE (RAW)", 710, false}, part{70, "INERT MATERIALS", 0, false}),
			ore(11, 50, part{10, "GOLD (ORE)", 900, false}),
			{ID: 13, Name: "BORASE (ORE)", Pos: vec3{3e5, 0, 0}},
		}},
		{ID: 2, Name: "second", Shard: "there", Rocks: []*rock{ore(20, 0, part{10, "GOLD (ORE)", 950, false})}},
	}
	e.mapID = 1
	for _, c := range []struct {
		query string
		want  []int // rocks
	}{
		{"gold", []int{11}}, {"GOL", []int{11}}, {"gold 920", nil}, {"q700", []int{11, 10}}, {"700+ bex", []int{10}},
		{"borase", []int{13}}, {"borase 1", nil}, {"inert", nil}, {"", nil}, {"  ", nil}, {"gold bexalite", nil}, {"0", nil},
	} {
		got := e.search(c.query)
		ok := len(got) == len(c.want)
		for i := range got {
			ok = ok && got[i].Rock == c.want[i]
		}
		if !ok {
			t.Errorf("%q: %+v", c.query, got)
		}
	}
	if g := e.search("gold"); g[0].Count != 2 {
		t.Errorf("%+v", g)
	}
	if r := e.resources(); !slices.Equal(r, []string{"BEXALITE", "BORASE", "GOLD"}) {
		t.Error(r)
	}
	e.run(command{Do: "map_open", ID: 2})
	if g := e.search("gold"); len(g) != 1 || g[0].Rock != 20 || g[0].Away != -1 {
		t.Errorf("%+v", g)
	}
	if r := e.resources(); !slices.Equal(r, []string{"GOLD"}) {
		t.Error(r)
	}
	e.mapID = 0
	if len(e.search("gold")) != 0 || len(e.resources()) != 0 {
		t.Error("no map is chosen")
	}
}

func TestSearchByMass(t *testing.T) {
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ore := func(id int, x, mass float64, name string, q int) *rock {
		return &rock{ID: id, Name: name, Mass: mass, Parts: []part{{50, name, q, false}}, Pos: vec3{x, 0, 0}, Err: 5}
	}
	e.db.Maps = []*place{{ID: 1, Rocks: []*rock{
		ore(10, 0, 24618, "GOLD (ORE)", 600), ore(11, 100, 5200, "GOLD (ORE)", 900),
		ore(12, 9e4, 30000, "TIN (ORE)", 500), ore(13, 2e5, -1, "TIN (ORE)", 990),
	}}}
	e.mapID = 1
	for query, want := range map[string][]int{
		"5000": nil, "gold 20000": {11}, "gold 700 25000": {11}, "29000": {10}, "25000+": {10}, "tin 30000 kg": {12}, "5200кг": {11},
		"800 kg": nil, "1000": nil, "900": {13, 11}, "gold 25000 кг": {10},
	} {
		got := e.search(query)
		ok := len(got) == len(want)
		for i := range got {
			ok = ok && got[i].Rock == want[i]
		}
		if !ok {
			t.Errorf("%q: %+v", query, got)
		}
		shown := map[int]bool{}
		for _, r := range e.db.Maps[0].Rocks {
			shown[r.ID] = filter{Find: query}.passes(r)
		}
		for id, mass := range map[int]float64{10: 24618, 11: 5200, 12: 30000} {
			if at := lookFor(query).mass; at > 0 && shown[id] && mass > at {
				t.Errorf("%q: %d is too heavy", query, id)
			}
		}
		for _, id := range want {
			if !shown[id] {
				t.Errorf("%q: %d is not shown in the game", query, id)
			}
		}
	}
	if g := e.search("gold 25000"); g[0].Mass != 24618 || g[0].Count != 2 {
		t.Errorf("%+v", g)
	}
}
