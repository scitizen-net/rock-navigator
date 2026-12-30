package main

import (
	"image"
	"slices"
	"sync"
	"time"
)

type ownPictures struct {
	mu    sync.Mutex
	quick []uintptr // the windows whose pictures change all the time
	shown []ownPicture
}

type ownPicture struct {
	window uintptr
	pic    *image.RGBA
	at     image.Point
	gone   time.Time // zero while it is shown
}

const ownLasts = 500 * time.Millisecond

func (o *ownPictures) lasts(s ownPicture) time.Duration {
	if slices.Contains(o.quick, s.window) {
		return 200 * time.Millisecond
	}
	return ownLasts
}

// put notes that a window shows a picture from now on; nil hides it.
func (o *ownPictures) put(window uintptr, pic *image.RGBA, at image.Point, now time.Time) {
	o.mu.Lock()
	defer o.mu.Unlock()
	kept := o.shown[:0]
	for _, s := range o.shown {
		if s.window == window && s.gone.IsZero() {
			s.gone = now
		}
		if s.gone.IsZero() || now.Sub(s.gone) < 2*o.lasts(s) {
			kept = append(kept, s)
		}
	}
	clear(o.shown[len(kept):])
	o.shown = kept
	if pic != nil {
		o.shown = append(o.shown, ownPicture{window: window, pic: pic, at: at})
	}
}

func (o *ownPictures) hide(img *image.RGBA, corner image.Point, taken time.Time) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, s := range o.shown {
		if !s.gone.IsZero() && taken.Sub(s.gone) > o.lasts(s) {
			continue
		}
		at := s.at.Sub(corner)
		r := s.pic.Rect.Add(at).Intersect(img.Rect)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			from := s.pic.PixOffset(r.Min.X-at.X, y-at.Y)
			to := img.PixOffset(r.Min.X, y)
			for range r.Dx() {
				if s.pic.Pix[from+3] != 0 {
					img.Pix[to], img.Pix[to+1], img.Pix[to+2] = 0, 0, 0
				}
				from, to = from+4, to+4
			}
		}
	}
}
