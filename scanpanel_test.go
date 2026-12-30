package main

import (
	"math"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func loadWords(t *testing.T, name string) wordList {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var out wordList
	for _, f := range strings.Fields(string(raw)) {
		i := strings.LastIndexByte(f, '@')
		w := ocrWord{Text: f[:i]}
		for k, v := range strings.Split(f[i+1:], ",") {
			n, _ := strconv.ParseFloat(v, 64)
			switch k {
			case 0:
				w.X = n
			case 1:
				w.Y = n
			case 2:
				w.W = n
			case 3:
				w.H = n
			}
		}
		out = append(out, w)
	}
	return out
}

func TestPanelFromRealWords(t *testing.T) {
	want := []part{{6.89, "BEXALITE (RAW)", 875, false}, {56.34, "BEXALITE (RAW)", 302, false}, {4.98, "GOLD (ORE)", 553, false}, {2.80, "BORASE (ORE)", 584, false}, {28.97, "INERT MATERIALS", 0, false}}
	for _, file := range []string{"panel-words.txt", "center-words.txt"} {
		words := loadWords(t, file)
		p, ok := findPanel(words)
		if !ok {
			t.Fatal(file, "panel not found")
		}
		s := parsePanel(words, p)
		if s.Name != "BEXALITE (RAW)" || s.Mass != 42220 || s.Instability != 585.59 || s.SCU != 51.47 || !reflect.DeepEqual(s.Parts, want) || !s.complete() {
			t.Fatalf("%s: %+v", file, s)
		}
		if s.Resistance != -1 { // OCR missed it on this pass; it must not be invented
			t.Fatalf("%s: resistance %v", file, s.Resistance)
		}
	}
	m, ok := rockMarker(findMarkers(loadWords(t, "center-words.txt")), "BEXALITE (RAW)", 1204, 540, 380)
	if !ok || m.Distance != 221.3 || math.Abs(m.Error-0.05) > 1e-9 {
		t.Fatalf("marker %+v %v", m, ok)
	}
}

func TestNumbersWithSlashedZero(t *testing.T) {
	for in, want := range map[string]float64{"4222ø": 42220, "2.8Ø%": 2.8, "585.59": 585.59, "1O": 10} {
		if got, ok := parseNumber(strings.TrimSuffix(in, "%")); !ok || got != want {
			t.Errorf("%q: %v %v", in, got, ok)
		}
	}
	for _, in := range []string{"SCU", "GOLD", "I", ""} {
		if v, ok := parseNumber(in); ok {
			t.Errorf("%q read as %v", in, v)
		}
	}
}

// Misread live on 2026-12-27.
func TestMisreadLive(t *testing.T) {
	if n, ok := mineralName("BP(ALJTE (RAW)"); !ok || n != "BEXALITE (RAW)" {
		t.Fatal(n, ok)
	}
	for _, m := range minerals {
		if n, ok := mineralName(m); !ok || mineralKey(n) != mineralKey(m) {
			t.Fatalf("%s became %s", m, n)
		}
	}
	if plausibleSCU(37347, 0.52, false) || !plausibleSCU(42220, 51.47, false) || !plausibleSCU(3476, 24.33, true) || plausibleSCU(4222, 51.47, true) {
		t.Fatal("scu")
	}
}

func TestImpossibleDistances(t *testing.T) {
	a, b := vec3{5432390536.6, 14321121571.1, 2234.64}, vec3{5432390391.6, 14321121577.8, 2299.44}
	bad := []sample{{From: a, Distance: 11, Error: 0.05}, {From: b, Distance: 11, Error: 0.5}}
	if _, err := locate(bad); !math.IsInf(err, 1) {
		t.Fatalf("believed: %.0f m", err)
	}
	a28 := []sample{{From: a, Distance: 45}, {From: a.add(vec3{19, 0, 0}), Distance: 0}, {From: a.add(vec3{9, 0, 0}), Distance: 5335.5}, {From: a, Distance: 9.7}}
	if _, err := locate(a28); !math.IsInf(err, 1) {
		t.Fatalf("believed: %.0f m", err)
	}
	// One wrong number among good ones is dropped.
	rock := a.add(vec3{300, 200, 100})
	var s []sample
	for _, d := range []vec3{{0, 0, 0}, {120, 0, 0}, {0, 130, 0}, {0, 0, 140}} {
		s = append(s, sample{From: a.add(d), Distance: rock.distance(a.add(d)), Error: 0.05})
	}
	good, _ := locate(s)
	s = append(s, sample{From: a.add(vec3{50, 50, 0}), Distance: 5000, Error: 50})
	if p, err := locate(s); p.distance(good) > 1 || err > 75 {
		t.Fatalf("%.0f m off, says %.0f", p.distance(good), err)
	}
	e, _, _ := testEngine(t)
	r := e.current().Rocks[0]
	r.Samples, r.Err = bad, 1.0048
	e.db.correct()
	if r.Err != 500 || len(r.Samples) != 0 {
		t.Fatalf("%.0f, %d samples", r.Err, len(r.Samples))
	}
}
