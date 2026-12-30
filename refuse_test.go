package main

import (
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A key that can do nothing says why over the game.
func TestRefusedKeyTellsWhy(t *testing.T) {
	e, c, _ := testEngine(t)
	c.t = c.t.Add(time.Hour)
	e.refuse(e.run(command{Do: "mined"}))
	if n := e.noteNow(); n == nil || n.Head != tr("Нет координат") || n.Rock != "r_DisplayInfo 2" {
		t.Fatalf("%+v", n)
	}
	c.step(e, beltOrigin.add(vec3{300000, 300000, 300000}), "NyxStar")
	c.step(e, beltOrigin.add(vec3{300000, 300000, 300000}), "NyxStar")
	e.refuse(e.run(command{Do: "mined"}))
	if n := e.noteNow(); n == nil || n.Head != "Рядом нет месторождений" || n.Rock != "" {
		t.Fatalf("%+v", n)
	}
	c.t = c.t.Add(toldFor)
	if n := e.noteNow(); n != nil {
		t.Fatalf("%+v stays", n)
	}
}

// What the filter hides is not removed by the key.
func TestHiddenDepositStays(t *testing.T) {
	e, c, _ := testEngine(t)
	m := e.current()
	r := m.Rocks[0]
	for range 3 {
		c.step(e, r.Pos.add(vec3{100, 0, 0}), "NyxStar")
	}
	e.db.Settings.Filter = filter{Find: "no such ore"}
	n := len(m.Rocks)
	if err := e.takeOff(); err != errNoDeposit || len(m.Rocks) != n {
		t.Fatal(err, len(m.Rocks), n)
	}
	e.db.Settings.Filter = filter{}
	if err := e.takeOff(); err != nil || len(m.Rocks) >= n {
		t.Fatal(err, len(m.Rocks), n)
	}
}

// Either all of the rocks go or none.
func TestDeletesAllOrNothing(t *testing.T) {
	e, _, _ := testEngine(t)
	m := e.current()
	n := len(m.Rocks)
	if err := e.run(command{Do: "delete", IDs: []int{m.Rocks[0].ID, 999999}}); err != errNoRock || len(m.Rocks) != n {
		t.Fatal(err, len(m.Rocks))
	}
	if err := e.run(command{Do: "delete", IDs: []int{m.Rocks[0].ID, m.Rocks[0].ID, m.Rocks[1].ID}}); err != nil || len(m.Rocks) != n-2 {
		t.Fatal(err, len(m.Rocks))
	}
}

func TestPlaceIsAlwaysANumber(t *testing.T) {
	r := &rock{Pos: vec3{1, 2, 3}, Err: 5}
	r.put(vec3{math.NaN(), 0, 0}, 5)
	r.put(vec3{1, 1, 1}, math.Inf(1))
	if r.Pos != (vec3{1, 2, 3}) || r.Err != 5 {
		t.Fatalf("%+v", r)
	}
}

func TestSavedFileIsWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "rocks.json")
	for _, s := range []string{"a long first text", "short"} {
		if err := writeFileSafely(path, []byte(s)); err != nil {
			t.Fatal(err)
		}
		if raw, _ := os.ReadFile(path); string(raw) != s {
			t.Fatalf("%q", raw)
		}
	}
	if _, err := os.Stat(path + ".tmp"); err == nil {
		t.Fatal("the other file stays")
	}
}

// A map of thousands of rocks must not hold up the game's picture.
func TestLargeMapIsQuick(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	var spots []spot
	for i := range 3000 {
		p := vec3{random.Float64() * 9e5, random.Float64() * 9e5, random.Float64() * 5e4}
		if i%3 > 0 {
			p = spots[i-i%3].pos.add(vec3{random.Float64() * 600, random.Float64() * 600, 0})
		}
		spots = append(spots, spot{id: i + 1, pos: p})
	}
	since := time.Now()
	stops := groupSpots(spots, clusterMeters)
	if took := time.Since(since); took > 2*time.Second {
		t.Fatal(took)
	}
	rocks := 0
	for _, s := range stops {
		rocks += len(s.Rocks)
	}
	if rocks != len(spots) || len(stops) > 1001 {
		t.Fatalf("%d rocks in %d deposits", rocks, len(stops))
	}
}
