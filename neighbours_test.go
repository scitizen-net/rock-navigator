package main

import (
	"math/rand"
	"slices"
	"testing"
	"time"
)

type look struct {
	e      *engine
	c      *testClock
	said   []string
	shows  string
	ship   vec3
	random *rand.Rand
}

func (l *look) aim(s scanResult, n int, noise bool) {
	for range n {
		x := s
		x.Parts = append([]part(nil), s.Parts...)
		if noise {
			switch l.random.Intn(6) {
			case 0:
				x.Mass = -1
			case 1:
				x.Parts = x.Parts[:1]
			case 2:
				x.Instability, x.SCU = -1, -1
			case 3:
				x.Mass = float64(int(x.Mass) / 100)
			}
		}
		l.c.step(l.e, l.ship, "NyxStar")
		ship := l.ship
		l.e.takeScan(x, nil, &ship, false, nil, l.c.t)
		l.see()
	}
}

func (l *look) pause(d time.Duration) {
	for ; d > 0; d -= 250 * time.Millisecond {
		l.c.step(l.e, l.ship, "NyxStar")
		l.see()
	}
}

func (l *look) see() {
	v, now := l.e.overlay(), ""
	switch {
	case v.Busy:
		now = "scanning"
	case v.Scan != nil:
		now = map[int]string{toldScanning: "scanning", toldSaved: "saved", toldKnown: "known"}[v.Told]
	}
	if now != l.shows {
		if l.shows = now; now != "" {
			l.said = append(l.said, now)
		}
	}
}

func (l *look) took() []string { s := l.said; l.said = nil; return s }

func newLook(t *testing.T, seed int64) *look {
	e, c, _ := testEngine(t)
	return &look{e: e, c: c, ship: beltOrigin, random: rand.New(rand.NewSource(seed))}
}

// The ship stands and turns from rock to rock.
func TestNeighboursFromOneSpot(t *testing.T) {
	for seed := range int64(40) {
		l := newLook(t, seed)
		m := l.e.current()
		known, n := m.Rocks[3].scan(), len(m.Rocks)
		m.Rocks[3].Pos, m.Rocks[3].First = l.ship.add(vec3{400, 0, 0}), l.c.t // it is here too
		a, b := bexalite, bexalite                                            // the same ore side by side
		b.Mass, b.Resistance, b.Instability, b.SCU = 18344, 12, 210.4, 22.1
		b.Parts = []part{{9.41, "BEXALITE (RAW)", 512, false}, {40.2, "BEXALITE (RAW)", 260, false}, {50.39, "INERT MATERIALS", 0, false}}
		noise := seed > 0

		l.pause(time.Second)
		l.aim(known, 12, noise)
		if got := l.took(); !slices.Equal(got, []string{"known"}) {
			t.Fatalf("seed %d, a known rock: %q", seed, got)
		}
		l.aim(a, 24, noise)
		if got := l.took(); !slices.Equal(got, []string{"scanning", "saved"}) {
			t.Fatalf("seed %d, a new rock: %q", seed, got)
		}
		l.aim(b, 24, noise)
		if got := l.took(); !slices.Equal(got, []string{"scanning", "saved"}) {
			t.Fatalf("seed %d, its neighbour: %q", seed, got)
		}
		l.aim(a, 8, noise)
		l.pause(6 * time.Second)
		if got := l.took(); !slices.Equal(got, []string{"known"}) {
			t.Fatalf("seed %d, back: %q", seed, got)
		}
		if len(m.Rocks) != n+2 {
			t.Fatalf("seed %d: %d new rocks", seed, len(m.Rocks)-n)
		}
		for i, s := range []scanResult{a, b} {
			r := m.Rocks[n+i]
			if r.Mass != s.Mass || r.Instability != s.Instability || r.SCU != s.SCU || len(r.Parts) != len(s.Parts) {
				t.Fatalf("seed %d: %+v", seed, *r)
			}
		}
	}
}

// Quick turns, two seconds a rock: nothing is mixed.
func TestQuickTurns(t *testing.T) {
	l := newLook(t, 1)
	m := l.e.current()
	rocks := append([]*rock(nil), m.Rocks...)
	for i, r := range rocks { // all within reach
		r.Pos = l.ship.add(vec3{400, float64(i) * 20, 0})
	}
	for _, r := range rocks {
		before := *r
		l.aim(r.scan(), 6, false)
		if got := l.e.lastScan; got != r.ID || r.Mass != before.Mass || r.SCU != before.SCU || l.shows != "known" {
			t.Fatalf("rock %s: %q, last %d", r.Tag, l.shows, got)
		}
	}
	if slices.Contains(l.took(), "scanning") || len(m.Rocks) != len(rocks) {
		t.Fatalf("%d rocks", len(m.Rocks))
	}
}

func TestRockWithoutDistance(t *testing.T) {
	l := newLook(t, 1)
	m := l.e.current()
	n := len(m.Rocks)
	l.aim(bexalite, 24, false)
	r := m.Rocks[n]
	p := r.Pos
	if d := p.distance(beltOrigin); d == 0 || d > 200 || r.Ship == nil || r.Ship.distance(beltOrigin) > 1 || r.Err != noDistance {
		t.Fatalf("%.0f m: %+v", d, *r)
	}
	l.e.db.correct()
	l.pause(time.Minute)
	l.ship = beltOrigin.add(vec3{300})
	l.aim(bexalite, 24, false)
	if r.Pos != p {
		t.Fatal("it moved")
	}
	rockPos := beltOrigin.add(vec3{180, 120, -40})
	for i := range 60 {
		scanFrom(l.e, l.c, bexalite, rockPos, beltOrigin.add(vec3{float64(i % 20 * 8), float64(i / 20 * 60), float64(i % 7 * 9)}))
	}
	if r.Ship != nil || r.Err > settledErr || r.Pos.distance(rockPos) > r.Err+5 {
		t.Fatalf("off %.0f m, %+v", r.Pos.distance(rockPos), r.Err)
	}
	if len(m.Rocks) != n+1 {
		t.Fatal(len(m.Rocks) - n)
	}
	// One noted at the ship itself; the player's own stay.
	old, own := &rock{ID: 77, Pos: beltOrigin, Err: 500}, &rock{ID: 78, Tag: "LIN-01", Pos: beltOrigin, Err: 500}
	m.Rocks = append(m.Rocks, old, own)
	l.e.db.correct()
	first := old.Pos
	l.e.db.correct()
	if old.Ship == nil || *old.Ship != beltOrigin || old.Pos != first || first == beltOrigin || own.Pos != beltOrigin {
		t.Fatalf("%+v %+v", *old, *own)
	}
}
