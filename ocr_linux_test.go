package main

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"
)

// The reader inside the program works as it is, on any system.
func TestOwnReader(t *testing.T) {
	t.Setenv("ROCK_DIR", t.TempDir())
	for range 2 { // unpacked, then found
		r, err := newTextReader()
		if err != nil {
			t.Fatal(err)
		}
		c := newCanvas(500, 100, 1)
		draw.Draw(c.img, c.img.Rect, image.White, image.Point{}, draw.Src)
		c.text(30, 60, 36, false, 0, color.Black, "SCAN RESULTS")
		words, err := r.Read(c.img)
		if text := wordList(words).text(); err != nil || !strings.Contains(text, "RESULTS") {
			t.Fatal(text, err)
		}
	}
}
