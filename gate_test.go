package main

import (
	"testing"
	"time"
)

func TestGate(t *testing.T) {
	var g gate
	at := time.Unix(1000, 0)
	see := func(p vec3, readings int) (let int) {
		for range readings {
			at = at.Add(250 * time.Millisecond)
			if g.lets(p, at) {
				let++
			}
		}
		return
	}
	ship := vec3{5432000506.4, 14321000585, -30664.7}
	if n := see(ship, 10); n != 9 {
		t.Fatal("start", n)
	}
	for _, wrong := range []vec3{{432000506.4, ship[1], ship[2]}, {ship[0], 4321000585, ship[2]}, {ship[0], ship[1], 30664.7}, {ship[0], ship[1], -664.7}} {
		if see(wrong, 8) != 0 {
			t.Fatal("let in", wrong)
		}
		if see(ship, 1) != 1 {
			t.Fatal("the right one is kept out")
		}
	}
	for range 400 { // flying, a third of it not read
		ship = ship.add(vec3{250, 100, -40})
		if at = at.Add(250 * time.Millisecond); !g.lets(ship, at) {
			t.Fatal("flight")
		}
		at = at.Add(time.Second / 8)
	}
	other := vec3{-3e9, 5e9, 1e6} // out of quantum travel
	if n := see(other, 20); n < 5 || n > 9 {
		t.Fatal("arrival", n)
	}
	at = at.Add(3 * time.Minute) // the game was not in front
	if n := see(other.add(vec3{90000, 0, 0}), 20); n < 5 {
		t.Fatal("back in the game", n)
	}
}

func TestLostCharacters(t *testing.T) {
	good := "5432000.5064km 14321000.5850km -10.6647km"
	if _, ok := parsePosition(good); !ok {
		t.Fatal("good one")
	}
	for _, s := range []string{" 432000.5064km 14321000.5850km -10.6647km", "5432000.5064km  4321000.5850km -10.6647km", "5432000.5064km 14321000.5850km  10.6647km"} {
		if p, ok := parsePosition(s); ok {
			t.Errorf("%q is %v", s, p)
		}
		if both, ok := together(s, good); !ok || both != good {
			t.Errorf("%q", both)
		}
	}
	if _, ok := together(good, "5432000.5064km 14321000.5850km -10.6641km"); ok {
		t.Error("they differ")
	}
}
