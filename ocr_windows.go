//go:build windows

package main

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	combase                    = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procCreateString           = combase.NewProc("WindowsCreateString")
	procDeleteString           = combase.NewProc("WindowsDeleteString")
	procStringBuffer           = combase.NewProc("WindowsGetStringRawBuffer")
)

var (
	iidOcrEngineStatics  = windows.GUID{Data1: 0x5bffa85a, Data2: 0x3384, Data3: 0x3540, Data4: [8]byte{0x99, 0x40, 0x69, 0x91, 0x20, 0xd4, 0x28, 0xa8}}
	iidBitmapStatics     = windows.GUID{Data1: 0xdf0385db, Data2: 0x672f, Data3: 0x4a9d, Data4: [8]byte{0x80, 0x6e, 0xc2, 0x44, 0x2f, 0x34, 0x3e, 0x86}}
	iidBufferFactory     = windows.GUID{Data1: 0x71af914d, Data2: 0xc10f, Data3: 0x484b, Data4: [8]byte{0xbc, 0x50, 0x14, 0xbc, 0x62, 0x3b, 0x3a, 0x27}}
	iidBufferByteAccess  = windows.GUID{Data1: 0x905a0fef, Data2: 0xbc53, Data3: 0x11df, Data4: [8]byte{0x8c, 0x49, 0x00, 0x1e, 0x4f, 0xc6, 0x86, 0xda}}
	iidLanguageFactory   = windows.GUID{Data1: 0x9b0252ac, Data2: 0x0c27, Data3: 0x44f8, Data4: [8]byte{0xb7, 0x92, 0x97, 0x93, 0xfb, 0x66, 0xc6, 0x3e}}
	iidAsyncInfo         = windows.GUID{Data1: 0x00000036, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	errOCRLanguage       = told("в Windows нет языка для распознавания текста (нужен английский языковой пакет)")
	errOCRTimeout        = errors.New("Windows OCR: timeout")
	bitmapPixelFormatBGR = uintptr(87) // Bgra8
)

// comObject is a COM interface pointer.
type comObject struct{ vtbl *[64]uintptr }

func (o *comObject) call(slot int, args ...uintptr) error {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	hr, _, _ := syscall.SyscallN(o.vtbl[slot], all...)
	runtime.KeepAlive(o)
	if int32(hr) < 0 {
		return fmt.Errorf("HRESULT 0x%08X", uint32(hr))
	}
	return nil
}
func (o *comObject) release() {
	if o != nil {
		syscall.SyscallN(o.vtbl[2], uintptr(unsafe.Pointer(o)))
	}
}
func (o *comObject) query(iid *windows.GUID) (*comObject, error) {
	var out *comObject
	err := o.call(0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, err
}

func hstring(s string) (uintptr, func()) {
	u, _ := windows.UTF16FromString(s)
	var h uintptr
	procCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	return h, func() { procDeleteString.Call(h) }
}
func takeHString(h uintptr) string {
	if h == 0 {
		return ""
	}
	defer procDeleteString.Call(h)
	var n uint32
	p, _, _ := procStringBuffer.Call(h, uintptr(unsafe.Pointer(&n)))
	if p == 0 || n == 0 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice(*(**uint16)(unsafe.Pointer(&p)), n))
}

func activationFactory(class string, iid *windows.GUID) (*comObject, error) {
	h, free := hstring(class)
	defer free()
	var out *comObject
	hr, _, _ := procRoGetActivationFactory.Call(h, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if int32(hr) < 0 {
		return nil, fmt.Errorf("%s: HRESULT 0x%08X", class, uint32(hr))
	}
	return out, nil
}

type ocrJob struct {
	img   *image.RGBA
	reply chan ocrReply
}
type ocrReply struct {
	words []ocrWord
	err   error
}

// windowsOCR owns one OS thread on which all COM calls are made.
type windowsOCR struct{ jobs chan ocrJob }

func newTextReader() (textReader, error) {
	w := &windowsOCR{jobs: make(chan ocrJob)}
	ready := make(chan error)
	go w.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return w, nil
}

func (w *windowsOCR) Read(img *image.RGBA) ([]ocrWord, error) {
	job := ocrJob{img, make(chan ocrReply, 1)}
	w.jobs <- job
	r := <-job.reply
	return r.words, r.err
}

type ocrFactories struct{ engine, bitmaps, buffers *comObject }

func (w *windowsOCR) run(ready chan<- error) {
	runtime.LockOSThread()
	procRoInitialize.Call(1) // multithreaded apartment
	f, err := openOCR()
	ready <- err
	if err != nil {
		return
	}
	for job := range w.jobs {
		words, err := f.read(job.img)
		job.reply <- ocrReply{words, err}
	}
}

func openOCR() (*ocrFactories, error) {
	statics, err := activationFactory("Windows.Media.Ocr.OcrEngine", &iidOcrEngineStatics)
	if err != nil {
		return nil, err
	}
	defer statics.release()
	var engine *comObject
	if langs, e := activationFactory("Windows.Globalization.Language", &iidLanguageFactory); e == nil {
		defer langs.release()
		for _, tag := range []string{"en-US", "en-GB", "en-CA", "en"} {
			h, free := hstring(tag)
			var lang *comObject
			if langs.call(6, h, uintptr(unsafe.Pointer(&lang))) == nil && lang != nil {
				_ = statics.call(9, uintptr(unsafe.Pointer(lang)), uintptr(unsafe.Pointer(&engine)))
				lang.release()
			}
			free()
			if engine != nil {
				break
			}
		}
	}
	if engine == nil {
		_ = statics.call(10, uintptr(unsafe.Pointer(&engine)))
	}
	if engine == nil {
		return nil, errOCRLanguage
	}
	bitmaps, err := activationFactory("Windows.Graphics.Imaging.SoftwareBitmap", &iidBitmapStatics)
	if err != nil {
		return nil, err
	}
	buffers, err := activationFactory("Windows.Storage.Streams.Buffer", &iidBufferFactory)
	if err != nil {
		return nil, err
	}
	return &ocrFactories{engine, bitmaps, buffers}, nil
}

func (f *ocrFactories) read(img *image.RGBA) ([]ocrWord, error) {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	size := width * height * 4
	var buffer *comObject
	if err := f.buffers.call(6, uintptr(size), uintptr(unsafe.Pointer(&buffer))); err != nil {
		return nil, err
	}
	defer buffer.release()
	if err := buffer.call(8, uintptr(size)); err != nil {
		return nil, err
	}
	access, err := buffer.query(&iidBufferByteAccess)
	if err != nil {
		return nil, err
	}
	defer access.release()
	var data *byte
	if err = access.call(3, uintptr(unsafe.Pointer(&data))); err != nil {
		return nil, err
	}
	dst := unsafe.Slice(data, size)
	for y := 0; y < height; y++ {
		src := img.Pix[y*img.Stride:]
		row := dst[y*width*4:]
		for x := 0; x < width*4; x += 4 {
			row[x], row[x+1], row[x+2], row[x+3] = src[x+2], src[x+1], src[x], 255
		}
	}
	var bitmap *comObject
	if err = f.bitmaps.call(9, uintptr(unsafe.Pointer(buffer)), bitmapPixelFormatBGR, uintptr(width), uintptr(height), uintptr(unsafe.Pointer(&bitmap))); err != nil {
		return nil, err
	}
	defer bitmap.release()
	var op *comObject
	if err = f.engine.call(6, uintptr(unsafe.Pointer(bitmap)), uintptr(unsafe.Pointer(&op))); err != nil {
		return nil, err
	}
	defer op.release()
	info, err := op.query(&iidAsyncInfo)
	if err != nil {
		return nil, err
	}
	defer info.release()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		var status int32
		if err = info.call(7, uintptr(unsafe.Pointer(&status))); err != nil {
			return nil, err
		}
		if status == 1 {
			break
		}
		if status != 0 {
			return nil, fmt.Errorf("Windows OCR: status %d", status)
		}
		if time.Now().After(deadline) {
			return nil, errOCRTimeout
		}
	}
	var result *comObject
	if err = op.call(8, uintptr(unsafe.Pointer(&result))); err != nil {
		return nil, err
	}
	defer result.release()
	var out []ocrWord
	err = eachItem(result, 6, func(line *comObject) error {
		return eachItem(line, 6, func(word *comObject) error {
			var r [4]float32
			if e := word.call(6, uintptr(unsafe.Pointer(&r[0]))); e != nil {
				return e
			}
			var h uintptr
			if e := word.call(7, uintptr(unsafe.Pointer(&h))); e != nil {
				return e
			}
			out = append(out, ocrWord{takeHString(h), float64(r[0]), float64(r[1]), float64(r[2]), float64(r[3])})
			return nil
		})
	})
	return out, err
}

// eachItem walks the IVectorView returned by the getter in slot.
func eachItem(o *comObject, slot int, visit func(*comObject) error) error {
	var list *comObject
	if err := o.call(slot, uintptr(unsafe.Pointer(&list))); err != nil {
		return err
	}
	defer list.release()
	var n uint32
	if err := list.call(7, uintptr(unsafe.Pointer(&n))); err != nil {
		return err
	}
	for i := uint32(0); i < n; i++ {
		var item *comObject
		if err := list.call(6, uintptr(i), uintptr(unsafe.Pointer(&item))); err != nil {
			return err
		}
		err := visit(item)
		item.release()
		if err != nil {
			return err
		}
	}
	return nil
}
