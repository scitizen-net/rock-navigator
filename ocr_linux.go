package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type tesseract struct{ program, letters string }

//go:embed assets/linux/tesseract.gz
var tesseractProgram []byte

//go:embed assets/linux/eng.traineddata.gz
var tesseractLetters []byte

func (tesseract) lessSure() {}

func newTextReader() (textReader, error) {
	hash := sha256.New()
	hash.Write(tesseractProgram)
	hash.Write(tesseractLetters)
	dir := filepath.Join(dataDir(), "text", hex.EncodeToString(hash.Sum(nil)[:6]))
	t := tesseract{filepath.Join(dir, "tesseract"), dir}
	if _, err := os.Stat(dir); err == nil {
		return t, nil
	}
	os.RemoveAll(filepath.Dir(dir)) // an older one
	fresh := dir + ".new"
	if err := os.MkdirAll(fresh, 0700); err != nil {
		return nil, err
	}
	for name, packed := range map[string][]byte{"tesseract": tesseractProgram, "eng.traineddata": tesseractLetters} {
		if err := unpack(filepath.Join(fresh, name), packed); err != nil {
			return nil, err
		}
	}
	return t, os.Rename(fresh, dir)
}

func unpack(path string, packed []byte) error {
	r, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	if _, err = io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (t tesseract) Read(img *image.RGBA) ([]ocrWord, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// 11: the words stand anywhere, in no order.
	c := exec.CommandContext(ctx, t.program, "stdin", "stdout", "--tessdata-dir", t.letters, "-l", "eng", "--psm", "11", "--dpi", "150",
		"-c", "tessedit_create_hocr=1", "-c", "hocr_char_boxes=1")
	c.Stdin = bytes.NewReader(greyMap(img))
	var out, failure bytes.Buffer
	c.Stdout, c.Stderr = &out, &failure
	if err := c.Start(); err != nil {
		return nil, err
	}
	syscall.Setpriority(syscall.PRIO_PROCESS, c.Process.Pid, 10)
	if err := c.Wait(); err != nil {
		return nil, fmt.Errorf("tesseract: %w: %.200s", err, failure.String())
	}
	words, err := parseHOCR(&out)
	found := make([]ocrWord, 0, len(words))
	for _, w := range words {
		if text := w.text(img); text != "" {
			r := w.box
			found = append(found, ocrWord{text, float64(r.Min.X), float64(r.Min.Y), float64(r.Dx()), float64(r.Dy())})
		}
	}
	return found, err
}

// greyMap is the picture as a PGM file.
func greyMap(img *image.RGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := append(make([]byte, 0, w*h+20), fmt.Sprintf("P5 %d %d 255\n", w, h)...)
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride:][:w*4]
		for x := 0; x < len(row); x += 4 {
			out = append(out, byte((299*int(row[x])+587*int(row[x+1])+114*int(row[x+2]))/1000))
		}
	}
	return out
}

type hocrChar struct {
	text string
	box  image.Rectangle
}

type hocrWord struct {
	box   image.Rectangle
	chars []hocrChar
}

func (w hocrWord) text(img *image.RGBA) string {
	var b strings.Builder
	digits, body := 0, 0
	numbers := image.Rectangle{}
	for _, c := range w.chars {
		b.WriteString(c.text)
		if c.text == "%" {
			continue
		}
		body++
		numbers = numbers.Union(c.box)
		if c.text >= "0" && c.text <= "9" {
			digits++
		}
	}
	text := strings.TrimSpace(b.String())
	if digits == 0 || digits*2 < body || strings.HasSuffix(strings.ToLower(text), "m") { // metres are in another font
		return text
	}
	if n, ok := readPanelNumber(img, numbers); ok {
		if strings.HasSuffix(text, "%") && !strings.HasSuffix(n, "%") {
			n += "%"
		}
		return n
	}
	return text
}

func parseHOCR(r io.Reader) ([]hocrWord, error) {
	d := xml.NewDecoder(r)
	d.Strict, d.Entity = false, xml.HTMLEntity
	box := func(e xml.StartElement, name string) (b image.Rectangle, ok bool) {
		for _, a := range e.Attr {
			if a.Name.Local != "title" {
				continue
			}
			for _, item := range strings.Split(a.Value, ";") {
				if n, _ := fmt.Sscanf(strings.TrimSpace(item), name+" %d %d %d %d", &b.Min.X, &b.Min.Y, &b.Max.X, &b.Max.Y); n == 4 {
					return b, true
				}
			}
		}
		return
	}
	var out []hocrWord
	inChar := false
	for {
		token, err := d.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		switch e := token.(type) {
		case xml.StartElement:
			for _, a := range e.Attr {
				if a.Name.Local != "class" {
					continue
				}
				if a.Value == "ocrx_word" {
					b, _ := box(e, "bbox")
					out = append(out, hocrWord{box: b})
				} else if a.Value == "ocrx_cinfo" && len(out) > 0 {
					if b, ok := box(e, "x_bboxes"); ok {
						w := &out[len(out)-1]
						w.chars, inChar = append(w.chars, hocrChar{box: b}), true
					}
				}
			}
		case xml.EndElement:
			inChar = false
		case xml.CharData:
			if inChar {
				c := &out[len(out)-1].chars
				(*c)[len(*c)-1].text += string(e)
			}
		}
	}
}
