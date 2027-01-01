package main

import (
	"slices"
	"testing"
	"time"
)

func TestFilter(t *testing.T) {
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &testClock{time.Date(2026, 12, 28, 7, 0, 0, 0, time.UTC)}
	e.now = func() time.Time { return c.t }
	ore := func(id int, x float64, parts ...part) *rock {
		return &rock{ID: id, Name: parts[0].Name, Parts: parts, Pos: vec3{x * 1000, 0, 0}, Err: 5, First: c.t, Last: c.t}
	}
	e.db.Seq = 100
	e.db.Maps = []*place{{ID: 1, Rocks: []*rock{
		ore(10, 10, part{50, "BEXALITE (RAW)", 600, false}, part{5, "GOLD (ORE)", 810, false}), ore(11, 10.2, part{50, "BEXALITE (RAW)", 650, false}),
		ore(12, 40, part{30, "GOLD (ORE)", 500, false}, part{70, inert, 900, false}),
		ore(13, 90, part{30, "BORASE (ORE)", 720, false}),
	}}}
	e.mapID = 1
	c.step(e, vec3{0, 2000, 0}, "NyxStar")
	titles := func() (out []string) {
		for _, s := range e.plan().Stops {
			out = append(out, s.Title)
		}
		return
	}
	for _, x := range []struct {
		f    filter
		want []string
	}{
		{filter{}, []string{"BEXALITE Q650 ×2", "GOLD Q500", "BORASE Q720"}},
		{filter{Good: true}, []string{"GOLD Q810", "BORASE Q720"}},
		{filter{Ore: "GOLD"}, []string{"GOLD Q810", "GOLD Q500"}},
		{filter{Ore: "GOLD", Good: true}, []string{"GOLD Q810"}},
		{filter{Ore: "TIN"}, nil},
	} {
		if err := e.run(command{Do: "filter", Text: x.f.Ore, On: x.f.Good}); err != nil || !slices.Equal(titles(), x.want) {
			t.Errorf("%+v: %q %v", x.f, titles(), err)
		}
		e.overlay()
	}
	if got := e.allResources(); !slices.Equal(got, []string{"BEXALITE", "BORASE", "GOLD"}) {
		t.Error(got)
	}
	e.run(command{Do: "filter"})
	e.run(command{Do: "start"})
	if len(e.route) != 3 {
		t.Fatal(e.route)
	}
	if e.run(command{Do: "filter", On: true}); len(e.route) != 2 || e.plan().Way != 2 {
		t.Fatal(e.route)
	}
	e.run(command{Do: "stop"})
	e.run(command{Do: "go", ID: 13})
	if e.run(command{Do: "filter", Text: "gold"}); e.guiding {
		t.Fatal("led to what is hidden")
	}
	if e.run(command{Do: "go", ID: 13}); !e.guiding || e.db.Settings.Filter != (filter{}) || e.plan().Target < 0 {
		t.Fatal("what is chosen from the search has to be shown")
	}
	// Other settings leave it alone, and it is not lost.
	e.run(command{Do: "filter", Text: "GOLD"})
	s := e.db.Settings
	s.Filter = filter{}
	e.run(command{Do: "settings", Values: &s})
	e.save()
	if again, err := newEngine(e.dir); err != nil || again.db.Settings.Filter.Ore != "GOLD" {
		t.Fatal(err)
	}
	// Recording doesn't ask it.
	for i := range 6 {
		scanFrom(e, c, bexalite, vec3{200e3 + 200, 0, 0}, vec3{200e3 + float64(i)*6, 0, 0})
	}
	if n := len(e.db.Maps[0].Rocks); n != 5 {
		t.Fatal(n)
	}
}

// What is searched for in the window is all that the game shows, too.
func TestSearchIsShownInTheGame(t *testing.T) {
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &testClock{time.Date(2026, 12, 29, 7, 0, 0, 0, time.UTC)}
	e.now = func() time.Time { return c.t }
	for i, p := range []part{{50, "BEXALITE (RAW)", 600, false}, {50, "BEXALITE (RAW)", 720, false}, {50, "GOLD (ORE)", 810, false}} {
		r := &rock{ID: 10 + i, Name: p.Name, Parts: []part{p}, Pos: vec3{float64(i) * 9000, 0, 0}, Err: 5, First: c.t, Last: c.t}
		if i == 0 {
			e.db.Maps = []*place{{ID: 1}}
		}
		e.db.Maps[0].Rocks = append(e.db.Maps[0].Rocks, r)
	}
	e.mapID, e.db.Seq = 1, 100
	e.setShard("here")
	c.step(e, vec3{0, 2000, 0}, "NyxStar")
	shown := func() (out []string) {
		for _, s := range e.overlay().Plan.Stops {
			out = append(out, s.Title)
		}
		slices.Sort(out)
		return
	}
	e.run(command{Do: "filter", Text: "GOLD"})
	for _, x := range []struct {
		query string
		want  []string
	}{
		{"bex", []string{"BEXALITE Q600", "BEXALITE Q720"}}, {"bexalite 700", []string{"BEXALITE Q720"}}, {"700", []string{"BEXALITE Q720", "GOLD Q810"}},
		{"tin", nil}, {" ", []string{"GOLD Q810"}}, // over: the filter is back
	} {
		if e.run(command{Do: "find", Text: x.query}); !slices.Equal(shown(), x.want) {
			t.Errorf("%q: %q", x.query, shown())
		}
	}
	e.run(command{Do: "find", Text: "bex"})
	e.save()
	if again, err := newEngine(e.dir); err != nil || again.db.Settings.Filter != (filter{Ore: "GOLD"}) {
		t.Fatal("the search outlives the program")
	}
	if e.run(command{Do: "filter", On: true}); len(shown()) != 2 {
		t.Fatal(shown())
	}
}
