package main

import "testing"

// The Lindinium as it was read at 03:28 and 03:29.
func lindinium(second bool) scanResult {
	s := scanResult{Name: "LINDINIUM (ORE)", Mass: 31556, Resistance: 50, Instability: 520.11, SCU: 23.41,
		Parts: []part{{11.94, "CORE)", 729, false}, {60.46, "UNOIWM CORE)", 305, false}, {7.7, "CORE'", -1, false}, {19.88, "INERT MATERIALS", 0, false}}}
	if second {
		s.Mass = 31
		s.Parts = []part{{11.94, "LINDINIUM (ORE)", 729, false}, {60.46, "LINDINIUM (ORE)", 305, false}, {7.7, "TUNGSTEN (ORE)", 2, false}, {19.88, "INERT MATERIALS", 0, false}}
	}
	return s
}

func checkLindinium(t *testing.T, r *rock) {
	t.Helper()
	if r.Mass != 31556 || r.SCU != 23.41 || r.Parts[0].Name != "LINDINIUM (ORE)" || r.Parts[1].Name != "LINDINIUM (ORE)" || r.Parts[2].Name != "TUNGSTEN (ORE)" || r.best() != 729 {
		t.Fatalf("%+v", *r)
	}
}

func TestCutOffMassIsTheSameRock(t *testing.T) {
	for _, order := range [][]bool{{false, true, false}, {true, false, true}} {
		e, c, _ := testEngine(t)
		n := len(e.current().Rocks)
		for _, second := range order {
			for range 6 {
				ship := beltOrigin
				c.step(e, ship, "NyxStar")
				e.takeScan(lindinium(second), nil, &ship, false, nil, c.t)
			}
			for range 24 {
				c.step(e, beltOrigin, "NyxStar")
			}
		}
		if got := e.current().Rocks; len(got) != n+1 {
			t.Fatalf("%v: %d new rocks", order, len(got)-n)
		}
		checkLindinium(t, e.current().Rocks[n])
	}
}

func TestTwinsAreJoined(t *testing.T) {
	for _, order := range [][]bool{{false, true}, {true, false}} {
		m := &place{}
		for i, second := range order {
			s := lindinium(second)
			m.Rocks = append(m.Rocks, &rock{ID: 35 + i, Shard: []string{nyxShard, ""}[i], Name: s.Name, Mass: s.Mass, SCU: s.SCU, Instability: s.Instability, Parts: s.Parts, Pos: vec3{float64(i) * 92}, Err: 500})
		}
		other := *m.Rocks[0]
		other.ID, other.Shard = 40, "another_shard"
		m.Rocks = append(m.Rocks, &other)
		m.joinTwins()
		if len(m.Rocks) != 2 || m.Rocks[0].ID != 35 {
			t.Fatalf("%d rocks", len(m.Rocks))
		}
		checkLindinium(t, m.Rocks[0])
	}
}

func TestSparksDontCutThePanel(t *testing.T) {
	words := wordList{
		{Text: "MASS:", X: 40, Y: 99, W: 44, H: 12}, {Text: "31556", X: 222, Y: 99, W: 43, H: 12},
		{Text: "RESISTANCE:", X: 40, Y: 125, W: 92, H: 16}, {Text: "50%", X: 234, Y: 125, W: 31, H: 12},
		{Text: "INSTABILITY:", X: 40, Y: 149, W: 90, H: 12}, {Text: "520.11", X: 217, Y: 151, W: 48, H: 12},
	}
	p, ok := findPanel(words)
	if !ok || p.Row < 24 || p.Row > 28 || p.Right < 280 {
		t.Fatalf("%v %+v", ok, p)
	}
	if s := parsePanel(words, p); s.Mass != 31556 || s.Resistance != 50 || s.Instability != 520.11 {
		t.Fatalf("%+v", s)
	}
}

// Rocks 35 and 36 as they are in the player's base.
func TestTwinsWithRoundedShares(t *testing.T) {
	a, b := lindinium(false), lindinium(true)
	a.Parts = []part{{11.9, "UNDIMUM CORE)", 729, false}, {60.46, "LINDINIUM (ORE)", 305, false}, {7.7, "TUNGSTEN (ORE)", 662, false}, {19.89, "INERT MATERIALS", 0, false}}
	m := &place{Rocks: []*rock{
		{ID: 35, Name: a.Name, Mass: a.Mass, SCU: a.SCU, Instability: a.Instability, Parts: a.Parts, Err: 48.5},
		{ID: 36, Name: b.Name, Mass: b.Mass, SCU: b.SCU, Instability: b.Instability, Parts: b.Parts, Pos: vec3{18.3}, Err: 500},
	}}
	m.joinTwins()
	if len(m.Rocks) != 1 || m.Rocks[0].Err != 48.5 || m.Rocks[0].Parts[0].Percent != 11.94 || m.Rocks[0].Parts[2].Quality != 662 {
		t.Fatalf("%d rocks, %+v", len(m.Rocks), *m.Rocks[0])
	}
	checkLindinium(t, m.Rocks[0])
	for _, s := range []string{"UNDIMUM CORE)", "UNOIWM CORE)"} {
		name, ok := mineralName(s)
		t.Log(s, name, ok)
		if ok && name != "LINDINIUM (ORE)" {
			t.Fatal("wrong mineral")
		}
	}
}

func TestGoodQualityStays(t *testing.T) {
	good := []part{{11.94, "LINDINIUM (ORE)", 729, false}, {60.46, "LINDINIUM (ORE)", 305, false}, {7.7, "TUNGSTEN (ORE)", 662, false}, {19.88, "INERT MATERIALS", 0, false}}
	broken := []part{{1.94, "LINDINIUM (ORE)", 729, false}, {60.46, "LINDINIUM (ORE)", 305, false}, {7.7, "TUNGSTEN (ORE)", 2, false}, {19.88, "INERT MATERIALS", 0, false}}
	short := []part{{11.9, "UNDIMUM CORE)", 29, false}, {60.46, "LINDINIUM (ORE)", -1, false}, {7.7, "TUNGSTEN (ORE)", 2, false}, {19.89, "INERT MATERIALS", 0, false}}
	parts := []part(nil)
	for i, read := range [][]part{broken, good, broken, short, broken, short} {
		if parts = betterParts(parts, read); i == 0 {
			continue
		}
		for k, p := range good[:3] {
			if parts[k] != p {
				t.Fatalf("reading %d: %+v", i, parts)
			}
		}
	}
}
