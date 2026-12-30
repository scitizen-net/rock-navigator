package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	keyA, keyD, keyQ, keyE, keyW, keyS = 'A', 'D', 'Q', 'E', 'W', 'S'
	keySpace, keyLeftCtrl              = 0x20, 0xA2
)

func controlsFrom(held func(key int) bool) controls {
	axis := func(plus, minus int) (n int) {
		if held(plus) {
			n++
		}
		if held(minus) {
			n--
		}
		return
	}
	return controls{Right: axis(keyD, keyA), Up: axis(keySpace, keyLeftCtrl), Roll: held(keyQ) || held(keyE), Forward: held(keyW) && !held(keyS), Back: held(keyS) && !held(keyW)}
}

func (e *engine) setControls(c controls, x, y float64) {
	e.mu.Lock()
	e.turned.hold(c, e.now())
	e.mouse[0], e.mouse[1] = e.mouse[0]+x, e.mouse[1]+y
	if x != 0 || y != 0 || e.turned.bend != nil {
		e.turned.mouse(x, y, e.now())
	}
	e.mu.Unlock()
}

var moveActions = regexp.MustCompile(`<action\s+name="v_(strafe|roll|brake_strafe)[a-z_]*"`)

func newestProfileFile(executable, name string) string {
	root := filepath.Dir(filepath.Dir(executable))
	files, _ := filepath.Glob(filepath.Join(root, "[uU][sS][eE][rR]", "[cC]lient", "*", "[pP]rofiles", "[dD]efault", name))
	best, bestTime := "", time.Time{}
	for _, f := range files {
		if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() && info.Size() < 1<<20 && (best == "" || info.ModTime().After(bestTime)) {
			best, bestTime = f, info.ModTime()
		}
	}
	return best
}

func usualKeys(executable string) bool {
	f, err := os.Open(newestProfileFile(executable, "actionmaps.xml"))
	if err != nil {
		return true // nothing was changed
	}
	defer f.Close()
	raw, _ := io.ReadAll(io.LimitReader(f, 1<<20))
	return !moveActions.MatchString(strings.ToLower(string(raw)))
}
