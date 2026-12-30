package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

var errOldRuns = told("SCN Agent ещё запущен. Закрой его и запусти Rock Navigator ещё раз.")

const appVersion = "1.0.1"

var (
	logMu   sync.Mutex
	logFile *os.File
)

func logLine(s string) {
	logMu.Lock()
	defer logMu.Unlock()
	if logFile != nil {
		fmt.Fprintf(logFile, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), s)
	}
}

func dataDir() string {
	if dir := os.Getenv("ROCK_DIR"); dir != "" { // a separate base for trying things out
		return dir
	}
	root := dataRoot()
	dir, old := filepath.Join(root, folderName), filepath.Join(root, oldFolderName)
	if !isFolder(dir) && isFolder(old) {
		return old
	}
	return dir
}

func dataRoot() string {
	if runtime.GOOS == "linux" {
		root := os.Getenv("XDG_DATA_HOME")
		if root == "" {
			home, _ := os.UserHomeDir()
			root = filepath.Join(home, ".local", "share")
		}
		return root
	}
	root, err := os.UserCacheDir() // %LocalAppData% on Windows
	if err != nil {
		root = "."
	}
	return root
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func moveOldFolder() {
	old := filepath.Join(dataRoot(), oldFolderName)
	for range 10 {
		if dataDir() != old || os.Rename(old, filepath.Join(dataRoot(), folderName)) == nil {
			return
		}
		time.Sleep(300 * time.Millisecond) // its window may be closing
	}
}

func main() {
	setLanguage("auto") // until the base with the player's choice is open
	dir := dataDir()
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "panel":
			if len(os.Args) > 2 {
				setLanguage(os.Args[2])
			}
			if err := runPanel(dir); err != nil {
				logLine("panel: " + err.Error())
				os.Exit(1)
			}
			return
		case "read":
			attachConsole()
			for _, f := range os.Args[2:] {
				if err := readFile(f); err != nil {
					fmt.Println(f+":", err)
					os.Exit(1)
				}
			}
			return
		}
	}
	runProgram()
}

func openLog(dir string) {
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	path := filepath.Join(dir, "rock-navigator.log")
	if info, err := os.Stat(path); err == nil && info.Size() > 2<<20 {
		os.Rename(path, path+".old")
	}
	logFile, _ = os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
}

func readFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return err
	}
	img := cropRGBA(src, src.Bounds())
	fmt.Printf("== %s %dx%d\n", filepath.Base(path), img.Rect.Dx(), img.Rect.Dy())
	t := time.Now()
	if img.Rect.Dx()*1000/img.Rect.Dy()/10 == 140 { // a picture of a missed distance: the middle of the screen
		ocr, err := newTextReader()
		if err != nil {
			return err
		}
		s, h := &screenReader{ocr: ocr}, float64(img.Rect.Dy())/0.52
		words, err := s.words(img, img.Rect, 2, false)
		fmt.Printf("%q %v\n", words.text(), err)
		m, ok := s.readLaser(img, words, h)
		fmt.Printf("laser %v %+v\n", ok, m)
		m, ok = readDistance(img, h)
		fmt.Printf("by samples %v %.1f\n", ok, m.Distance)
		return nil
	}
	r := readDebugText(cropRGBA(img, debugArea(img.Rect.Dx(), img.Rect.Dy())), debugSizes[0], true)
	fmt.Printf("position %.1f verified=%v place=%q zone=%q view=%v (%v)\n", r.Pos, r.Verified, r.Place, r.Zone, r.View, time.Since(t).Round(time.Millisecond))
	ocr, err := newTextReader()
	if err != nil {
		return err
	}
	s := &screenReader{ocr: ocr}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	words, err := s.words(img, image.Rect(w*12/100, h*8/100, w*88/100, h*92/100), 1, false)
	if err != nil {
		return err
	}
	t = time.Now()
	near, _ := s.words(img, image.Rect(w/2-h*16/100, h/2-h*3/100, w/2+h*16/100, h/2+h*9/100), 2, false)
	fmt.Printf("named by the scanner: %+v of %q (%v)\n", findLabels(near), near.text(), time.Since(t).Round(time.Millisecond))
	place, ok := findPanel(words)
	fmt.Printf("panel found=%v %+v (%v)\n", ok, place, time.Since(t).Round(time.Millisecond))
	if !ok { // a crop of the panel only
		words, _ = s.words(img, img.Rect, 2, false)
		if place, ok = findPanel(words); !ok {
			return nil
		}
	}
	for _, plain := range []bool{false, true} {
		seen, _ := s.words(img, place.rect(), 2, plain)
		fmt.Printf("words of the panel, brightest only %v:", plain)
		for _, x := range seen {
			fmt.Printf(" [%s %.0f,%.0f %.0fx%.0f]", x.Text, x.X, x.Y, x.W, x.H)
		}
		fmt.Println()
	}
	t = time.Now()
	res, _, ok := s.readPanel(img, place)
	fmt.Printf("%+v complete=%v ok=%v (%v)\n", res, res.complete(), ok, time.Since(t).Round(time.Millisecond))
	t = time.Now()
	cx, cy := float64(w)/2, float64(h)/2
	reach := float64(h) * 0.26
	words, _ = s.words(img, image.Rect(int(cx-reach*1.4), int(cy-reach), int(cx+reach*1.4), int(cy+reach)), 2, false)
	m, ok := rockMarker(findMarkers(words), res.Name, cx, cy, reach)
	fmt.Printf("distance %v %+v (%v)\n", ok, m, time.Since(t).Round(time.Millisecond))
	thin, ok := readDistance(img, float64(h))
	fmt.Printf("by samples %v %.1f\n", ok, thin.Distance)
	laser, ok := s.readLaser(img, words, float64(h))
	fmt.Printf("laser %v %.0f\n", ok, laser.Distance)
	return recordFrom(img, ocr)
}

func recordFrom(img *image.RGBA, ocr textReader) error {
	dir, err := os.MkdirTemp("", "rock-read-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	e, err := newEngine(dir)
	if err != nil {
		return err
	}
	at := time.Now()
	e.now = func() time.Time { return at }
	s := &screenReader{engine: e, ocr: ocr}
	for i := 0; i < 12; i++ { // the shard is waited for
		s.take(img, true, at)
		at = at.Add(1200 * time.Millisecond)
	}
	m, i := e.db.find(e.lastScan)
	if m == nil {
		fmt.Println("nothing would be saved")
		return nil
	}
	fmt.Printf("saved on map %q: %+v\n", m.Name, *m.Rocks[i])
	return nil
}
