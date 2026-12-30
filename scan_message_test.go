package main

import (
	"testing"
	"time"
)

func TestOneMessageForOneScan(t *testing.T) {
	for _, gap := range []time.Duration{2 * time.Second, 5 * time.Second} {
		e, c, sounds := testEngine(t)
		rocks := len(e.current().Rocks)
		var said []string
		look := func() {
			v, now := e.overlay(), ""
			switch {
			case v.Busy || v.Scan != nil && v.Told == toldScanning:
				now = "scanning"
			case v.Scan != nil && v.Told == toldSaved:
				now = "saved"
			case v.Scan != nil:
				now = "known"
			}
			if len(said) == 0 || said[len(said)-1] != now {
				said = append(said, now)
			}
		}
		c.step(e, beltOrigin, "NyxStar")
		look()
		for range 12 {
			for range 5 {
				c.step(e, beltOrigin, "NyxStar")
				ship := beltOrigin
				e.takeScan(bexalite, nil, &ship, false, nil, c.t)
				look()
			}
			for wait := time.Duration(0); wait < gap; wait += 250 * time.Millisecond {
				c.step(e, beltOrigin, "NyxStar")
				look()
			}
		}
		want := []string{"", "scanning", "saved", ""}
		if len(said) != len(want) || said[1] != want[1] || said[2] != want[2] || len(*sounds) != 1 || (*sounds)[0] != "saved" {
			t.Fatalf("pauses of %v: %q %q", gap, said, *sounds)
		}
		if len(e.current().Rocks) != rocks+1 || e.current().Rocks[rocks].Pending {
			t.Fatalf("%d rocks", len(e.current().Rocks))
		}
		// Coming back later it is a known one.
		c.t, said = c.t.Add(5*time.Minute), nil
		for range 8 {
			ship := beltOrigin
			c.step(e, beltOrigin, "NyxStar")
			e.takeScan(bexalite, nil, &ship, false, nil, c.t)
			look()
		}
		if said[len(said)-1] != "known" {
			t.Fatalf("later: %q", said)
		}
	}
}

func TestLongPauseKeepsRockNew(t *testing.T) {
	e, c, sounds := testEngine(t)
	ship := beltOrigin
	for range 4 {
		c.step(e, ship, "NyxStar")
		e.takeScan(bexalite, nil, &ship, false, nil, c.t)
	}
	c.t = c.t.Add(50 * time.Second)
	for range 4 {
		c.step(e, ship, "NyxStar")
		e.takeScan(bexalite, nil, &ship, false, nil, c.t)
	}
	if e.scanTold != toldSaved || len(*sounds) != 1 || (*sounds)[0] != "saved" {
		t.Fatalf("told %d, %q", e.scanTold, *sounds)
	}
}
