//go:build windows

package main

import (
	"errors"
	"image"
	"unsafe"

	"golang.org/x/sys/windows"
)

type screenCopy struct {
	dc, bitmap, old uintptr
	bits            unsafe.Pointer
	w, h            int
}

func (s *screenCopy) free() {
	if s.dc != 0 {
		selectObject.Call(s.dc, s.old)
		deleteObject.Call(s.bitmap)
		deleteDC.Call(s.dc)
	}
	*s = screenCopy{}
}

func (s *screenCopy) take(r image.Rectangle) (*image.RGBA, error) {
	screen, _, _ := getDC.Call(0)
	if screen == 0 {
		return nil, errors.New("GetDC failed")
	}
	defer releaseDC.Call(0, screen)
	if s.w != r.Dx() || s.h != r.Dy() || s.dc == 0 {
		s.free()
		if !newSurface(screen, r.Dx(), r.Dy(), s) {
			return nil, errors.New("CreateDIBSection failed")
		}
	}
	const srcCopy = 0x00CC0020
	if ok, _, err := bitBlt.Call(s.dc, 0, 0, uintptr(s.w), uintptr(s.h), screen, uintptr(r.Min.X), uintptr(r.Min.Y), srcCopy); ok == 0 {
		return nil, err
	}
	gdiFlush.Call()
	src := unsafe.Slice((*uint32)(s.bits), s.w*s.h)
	img := image.NewRGBA(image.Rect(0, 0, s.w, s.h))
	dst := unsafe.Slice((*uint32)(unsafe.Pointer(&img.Pix[0])), s.w*s.h)
	for i, p := range src { // BGRx to RGBA
		dst[i] = p&0xff00 | p>>16&0xff | p&0xff<<16 | 0xff000000
	}
	return img, nil
}

func newSurface(screen uintptr, w, h int, s *screenCopy) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	dc, _, _ := createCompatibleDC.Call(screen)
	if dc == 0 {
		return false
	}
	info := winBitmapInfo{size: 40, width: uint32(w), height: uint32(-int32(h)), planes: 1, bitCount: 32}
	var bits unsafe.Pointer
	bitmap, _, _ := createDIBSection.Call(screen, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		deleteDC.Call(dc)
		return false
	}
	old, _, _ := selectObject.Call(dc, bitmap)
	*s = screenCopy{dc, bitmap, old, bits, w, h}
	return true
}

// clipboardText returns short text from the clipboard.
func clipboardText() string {
	if ok, _, _ := openClipboard.Call(0); ok == 0 {
		return ""
	}
	defer closeClipboard.Call()
	h, _, _ := getClipboardData.Call(13) // CF_UNICODETEXT
	if h == 0 {
		return ""
	}
	size, _, _ := globalSize.Call(h)
	if size < 2 || size > 4096 {
		return ""
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer globalUnlock.Call(h)
	return windows.UTF16ToString(unsafe.Slice((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), size/2))
}
