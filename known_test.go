package main

import (
	"math"
	"os"
	"testing"
	"time"
)

func TestOreIn(t *testing.T) {
	for read, want := range map[string]string{
		"ICE": "ICE", "Ice": "ICE", "RAWICE.+3": "ICE", "RAW": "", "+": "", "3": "", "MODERATE": "", "MODERA": "", "SCANNED": "",
		"TARANITE": "TARANITE", "LARANITE": "LARANITE", "TORITE": "TORITE", "TORlTE": "TORITE", "BEXAL": "BEXALITE", "ANITE": "", "QUANTA": "QUANTAINIUM", "TIN": "TIN",
	} {
		if got := oreIn(read); got != want {
			t.Errorf("%q: %q, want %q", read, got, want)
		}
	}
}

func TestKnown(t *testing.T) {
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &testClock{time.Date(2026, 12, 28, 7, 0, 0, 0, time.UTC)}
	e.now = func() time.Time { return c.t }
	const w, h = 3440.0, 1440.0
	look := camBasis(vec3{141, 8, -36})
	ship := vec3{5e6, 7e6, 3000}
	e.viewFOV = 60
	label := rockLabel{"ICE", 17300, 1721, 773, 1766, 749}
	at := func(ore string, away, right, up float64) *rock {
		return &rock{ID: 5, Name: ore, Parts: []part{{40, ore, 600, false}, {10, "TORITE (ORE)", 500, false}, {50, inert, 0, false}}, Pos: ship.add(look.toOffset(right, up).scale(away)), Err: 5}
	}
	for _, x := range []struct {
		what  string
		r     *rock
		label func(*rockLabel)
		want  bool
	}{
		{"there", at("RAW ICE", 17300, 0, 0), nil, true},
		{"by the panel's name", at("ICE (RAW)", 17900, 0.5, -0.5), nil, true},
		{"the second ore", at("GOLD (ORE)", 17000, 0, 0), func(l *rockLabel) { l.ore = "TORITE" }, true},
		{"another ore", at("GOLD (ORE)", 17300, 0, 0), nil, false},
		{"farther, as on the picture", at("RAW ICE", 39400, 0, 0), nil, false},
		{"1.1 km farther", at("RAW ICE", 18400, 0, 0), nil, false},
		{"3 km away", at("RAW ICE", 3000, 0, 0), func(l *rockLabel) { l.distance = 3000 }, true},
		{"closer", at("RAW ICE", 2900, 0, 0), func(l *rockLabel) { l.distance = 2900 }, false},
		{"beside", at("RAW ICE", 17300, 4, 0), nil, false},
		{"behind", at("RAW ICE", 17300, 180, 0), nil, false},
		{"the name is aside too", at("RAW ICE", 17300, 8, 0), func(l *rockLabel) { l.x += h / 2 / math.Tan(math.Pi/6) * math.Tan(8*math.Pi/180) }, true},
	} {
		e.db.Maps = []*place{{ID: 1, Rocks: []*rock{x.r}}}
		e.moveTo(ship, c.t, "r_DisplayInfo")
		e.view, e.viewAt = &look, c.t
		l := label
		if x.label != nil {
			x.label(&l)
		}
		e.takeLabel(l, w, h, c.t)
		if got := e.knownNow() != nil; got != x.want {
			t.Errorf("%s: %v", x.what, got)
		}
	}
	e.db.Maps = []*place{{ID: 1, Shard: "here", Rocks: []*rock{at("RAW ICE", 17300, 0, 0)}}}
	e.db.Settings.Filter = filter{Ore: "GOLD", Good: true}
	e.shard = "here"
	if e.takeLabel(label, w, h, c.t); e.knownNow() == nil {
		t.Fatal("hidden by the filter")
	}
	turned := camBasis(vec3{141, 8, -33})
	e.view = &turned
	if e.knownNow() != nil {
		t.Fatal("the name is elsewhere by now")
	}
	e.view = &look
	e.guiding = true
	if e.knownNow() != nil || e.wantsLabel() {
		t.Fatal("not on a route")
	}
	e.guiding = false
	e.shard = "there"
	if e.takeLabel(label, w, h, c.t); e.knownNow() != nil {
		t.Fatal("another shard")
	}
	e.shard = "here"
	e.takeLabel(label, w, h, c.t)
	if c.t = c.t.Add(3 * time.Second); e.knownNow() != nil {
		t.Fatal("not seen any more")
	}
	if dir := os.Getenv("ROCK_PICTURES"); dir != "" {
		savePNG(dir+"/known.png", drawKnown(overlayScale(1440)))
	}
}
