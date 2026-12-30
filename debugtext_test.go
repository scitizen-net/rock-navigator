package main

import (
	"image"
	"image/png"
	"os"
	"testing"
)

func loadPNG(t testing.TB, name string) *image.RGBA {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return cropRGBA(m, m.Bounds())
}

// A real frame of Alpha 5.0 (build 13459838) at 3440x1440.
func TestReadsRealDebugText(t *testing.T) {
	r := readDebugText(loadPNG(t, "debug-5.0-3440x1440.png"), 11, true)
	for _, l := range r.Lines {
		t.Log(l)
	}
	want := vec3{5432367260.9, 14321132997.4, 20430.5}
	if !r.OK || !r.Verified || r.Pos.distance(want) > 0.01 {
		t.Fatalf("position %v ok=%v verified=%v", r.Pos, r.OK, r.Verified)
	}
	if r.Zone != "glaciemring_segment_mission_genrl_002-007" || r.Local.distance(vec3{-41230.7, -205771.8, 20430.5}) > 0.01 {
		t.Fatalf("zone %q %v", r.Zone, r.Local)
	}
	if r.Place != "NyxStar" || r.View != nil {
		t.Fatalf("place %q view %v", r.Place, r.View)
	}
}

func BenchmarkReadDebugText(b *testing.B) {
	img := loadPNG(b, "debug-5.0-3440x1440.png")
	for b.Loop() {
		readDebugText(img, 11, true)
	}
}

func BenchmarkReadPosition(b *testing.B) {
	img := loadPNG(b, "debug-5.0-3440x1440.png")
	for b.Loop() {
		readDebugText(img, 11, false)
	}
}
