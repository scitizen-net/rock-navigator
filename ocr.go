package main

import (
	"image"
	"math"
)

// ocrWord is one recognised word with its box in source image pixels.
type ocrWord struct {
	Text       string
	X, Y, W, H float64
}

func (w ocrWord) cx() float64 { return w.X + w.W/2 }
func (w ocrWord) cy() float64 { return w.Y + w.H/2 }

func (w ocrWord) rect() image.Rectangle {
	return image.Rect(int(w.X), int(w.Y), int(math.Ceil(w.X+w.W)), int(math.Ceil(w.Y+w.H)))
}

type textReader interface {
	Read(img *image.RGBA) ([]ocrWord, error)
}

type lessSure interface{ lessSure() }
