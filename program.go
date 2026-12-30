//go:build windows || linux

package main

import (
	"fmt"
	"image"
	"math"
	"runtime/debug"
	"sync"
	"time"
)

const (
	menuPage     = 1
	menuRoute    = 2
	menuOverlay  = 3
	menuSound    = 4
	menuExit     = 5
	menuCorridor = 6
	menuUpdate   = 7
	keyRoute     = 1
	keyNext      = 2
	keyBase      = 3
	keyOverlay   = 4
	keyMined     = 5
	keyBack      = 6
	keyForward   = 7 // the same as keyNext, beside keyBack
	keyToBase    = 8
	keyReset     = 9  // with Shift
	frameEvery   = 33 // milliseconds between two pictures of the overlay
)

// gameWindow is the running game's window on the screen.
type gameWindow struct {
	path   string
	area   image.Rectangle // its picture, without borders
	active bool            // the player is in the game now
}

// program is everything that touches the desktop.
type program struct {
	engine  *engine
	desktop desktop // the tray icon and what else only this system has
	mapView overlayWindow
	guide   overlayWindow
	course  overlayWindow
	spot    overlayWindow
	own     ownPictures // what these show, not to be read
	keys    keyPress

	mu      sync.Mutex
	game    gameWindow
	mapPic  *image.RGBA
	guidPic *image.RGBA
	wayPic  *image.RGBA
	way     wayView
	known   *knownMark
	scale   float64
	spotPic *image.RGBA
	spotAt  image.Point // from the middle of the game's window
	viewRow textRow
}

// play is called with the engine locked.
func (e *engine) play(cue string) {
	if e.db.Settings.Sound {
		go playCue(cue)
	}
}

func (p *program) currentGame() gameWindow {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.game
}

func (p *program) keepSaving() {
	for ; ; time.Sleep(time.Second) {
		p.engine.save()
		p.engine.keepTrace()
	}
}

// guard keeps one bad frame from closing the program.
func guard(what string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			logLine(fmt.Sprintf("%s: %v\n%s", what, r, debug.Stack()))
			time.Sleep(time.Second)
		}
	}()
	f()
}

func (p *program) watchGame() {
	seen, told := clipboardChanges(), ""
	for ; ; time.Sleep(500 * time.Millisecond) {
		g := findGame()
		if g.path != "" && p.currentGame().path == "" {
			p.engine.newGame()
		}
		p.mu.Lock()
		p.game = g
		p.mu.Unlock()
		status := ""
		switch {
		case g.path == "":
			status = tr("Star Citizen не запущен")
		case g.area.Empty(): // it draws past the X11 server, or is still starting
			status = tr("Окно игры не видно")
		case !g.active:
			status = tr("Игра не на переднем плане")
		}
		now := fmt.Sprintf("game running: %v, window %dx%d, in front: %v", g.path != "", g.area.Dx(), g.area.Dy(), g.active)
		if now != told {
			told = now
			logLine(now)
		}
		p.engine.mu.Lock()
		p.engine.game = status
		p.engine.mu.Unlock()
		changes := clipboardChanges()
		if changes != seen && g.active {
			if at, ok := parseShowLocation(clipboardText()); ok {
				p.engine.takeShowLocation(at)
			}
		}
		seen = changes
	}
}

// watchControls sees which way the player strafes: see attitude.go.
func (p *program) watchControls() {
	var checked time.Time
	usable, path := false, ""
	for ; ; time.Sleep(40 * time.Millisecond) {
		g := p.currentGame()
		if !g.active {
			// Whatever happens to the ship now is not seen.
			mouseWay()
			p.engine.setControls(controls{Roll: true}, 0, 0)
			continue
		}
		if now := time.Now(); g.path != path || now.Sub(checked) > 10*time.Second {
			if can := usualKeys(g.path) && !stickPresent(); can != usable || path == "" {
				logLine(fmt.Sprintf("strafe keys usable: %v", can))
				usable = can
			}
			checked, path = now, g.path
		}
		if x, y := mouseWay(); usable {
			p.engine.setControls(controlsFrom(keyHeld), x, y)
		} else {
			p.engine.setControls(controls{Roll: true}, 0, 0)
		}
	}
}

func (p *program) watchScreen() {
	reader := &screenReader{engine: p.engine}
	ocr, err := newTextReader()
	if err != nil {
		logLine("ocr: " + err.Error())
		p.engine.mu.Lock()
		p.engine.reader = tr("Камни не читаются: ") + err.Error()
		p.engine.mu.Unlock()
	} else {
		reader.ocr = ocr
	}
	var screen screenCopy
	failed := ""
	next := time.Now()
	for {
		next = next.Add(positionEvery)
		if wait := time.Until(next); wait > 0 {
			time.Sleep(wait)
		} else {
			next = time.Now()
			time.Sleep(20 * time.Millisecond)
		}
		g := p.currentGame()
		if !g.active || g.area.Empty() {
			continue
		}
		guard("screen", func() {
			at := time.Now()
			area := g.area
			whole := reader.wantsWhole(at)
			if !whole {
				area = debugArea(area.Dx(), area.Dy()).Add(area.Min)
			}
			img, err := screen.take(area)
			if err != nil {
				if failed != err.Error() {
					failed = err.Error()
					logLine("capture: " + failed)
				}
				return
			}
			p.own.hide(img, area.Min, at)
			reader.take(img, whole, at)
			reader.tell(at)
			p.mu.Lock()
			p.viewRow = reader.viewStrip(g.area.Size())
			p.mu.Unlock()
		})
	}
}

// drawOverlay prepares the pictures; the window thread shows them.
func (p *program) drawOverlay() {
	for ; ; time.Sleep(frameEvery * time.Millisecond) {
		guard("overlay", func() {
			g := p.currentGame()
			p.engine.mu.Lock()
			show, corridor := g.active && p.engine.db.Settings.Overlay, !p.engine.db.Settings.HideCorridor
			p.engine.mu.Unlock()
			var a, b *image.RGBA
			var way wayView
			var known *knownMark
			if show {
				p.engine.mu.Lock()
				p.engine.narrow = narrowMap(g.area.Dx(), g.area.Dy())
				fov := p.engine.sees()
				known = p.engine.knownNow()
				p.engine.mu.Unlock()
				v, scale := p.engine.overlay(), overlayScale(g.area.Dy())
				a = drawMap(v, scale)
				if v.Scan != nil || v.Busy || v.Note != nil {
					b = drawGuide(v, scale)
				}
				if corridor && !v.Scanning { // the frames would lie over the rock's distance
					focal := float64(g.area.Dy()) / 2 / math.Tan(fov*math.Pi/360)
					way = wayView{v.Guide, focal / scale, scale, g.area.Size()}
				}
			}
			p.mu.Lock()
			p.mapPic, p.guidPic = unchanged(a, p.mapPic), unchanged(b, p.guidPic)
			p.way, p.known, p.scale = way, known, overlayScale(g.area.Dy())
			p.mu.Unlock()
			p.present()
		})
	}
}

// wayView is what the corridor is drawn from.
type wayView struct {
	guide        guide
	focal, scale float64
	size         image.Point
}

// drawWay moves the frames.
func (p *program) drawWay() {
	var c corridor
	var s spotter
	var circle, tick *image.RGBA
	var tickOf string // language and scale
	var of float64    // the scale it is drawn in
	var named string
	for ; ; time.Sleep(frameEvery * time.Millisecond) {
		guard("corridor", func() {
			p.mu.Lock()
			v, known, scale := p.way, p.known, p.scale
			p.mu.Unlock()
			pic := c.draw(v.guide, time.Now(), v.focal, v.scale)
			x, y, seen := s.place(v.guide, time.Now(), v.focal*v.scale, v.size)
			if seen && (of != v.scale || named != v.guide.Title) {
				circle, of, named = drawSpot(v.guide.Title, v.scale), v.scale, v.guide.Title
			}
			if key := fmt.Sprint(currentLanguage(), scale); known != nil && key != tickOf {
				tick, tickOf = drawKnown(scale), key
			}
			p.mu.Lock()
			p.wayPic, p.spotPic, p.spotAt = pic, nil, image.Pt(x, y)
			if seen {
				p.spotPic = circle
			} else if known != nil && !v.guide.Active {
				p.spotPic, p.spotAt = tick, known.beside(tick, scale)
			}
			p.mu.Unlock()
			p.present()
		})
	}
}

// refresh shows the newest pictures.
func (p *program) refresh() {
	p.refreshWay()
	p.refreshMap()
}

func (p *program) refreshWay() {
	p.mu.Lock()
	r, way, spot, at := p.game.area, p.wayPic, p.spotPic, p.spotAt
	p.mu.Unlock()
	if spot != nil {
		p.spot.show(spot, (r.Min.X+r.Max.X-spot.Rect.Dx())/2+at.X, (r.Min.Y+r.Max.Y-spot.Rect.Dy())/2+at.Y)
	} else {
		p.spot.show(nil, 0, 0)
	}
	if way != nil {
		p.course.show(way, r.Min.X+(r.Dx()-way.Rect.Dx())/2, r.Min.Y+(r.Dy()-way.Rect.Dy())/2)
	} else {
		p.course.show(nil, 0, 0)
	}
}

func (p *program) refreshMap() {
	p.mu.Lock()
	g, a, b := p.game, p.mapPic, p.guidPic
	p.mu.Unlock()
	r := g.area
	if a != nil {
		p.mapView.show(a, r.Max.X-a.Rect.Dx(), r.Min.Y+r.Dy()*27/100)
	} else {
		p.mapView.show(nil, 0, 0)
	}
	if b != nil {
		// Under the speed and fuel, above the corridor.
		p.guide.show(b, r.Min.X+(r.Dx()-b.Rect.Dx())/2, r.Min.Y+r.Dy()*32/100)
	} else {
		p.guide.show(nil, 0, 0)
	}
}

func (p *program) choose(item int) {
	switch item {
	case menuPage:
		openPanel()
	case menuRoute:
		if err := p.engine.run(command{Do: "toggle"}); err != nil {
			go say(err.Error(), false)
		}
	case menuOverlay:
		p.engine.run(command{Do: "overlay"})
	case menuCorridor:
		p.engine.mu.Lock()
		p.engine.db.Settings.HideCorridor = !p.engine.db.Settings.HideCorridor
		p.engine.changed()
		p.engine.mu.Unlock()
	case menuSound:
		p.engine.mu.Lock()
		p.engine.db.Settings.Sound = !p.engine.db.Settings.Sound
		p.engine.changed()
		p.engine.mu.Unlock()
	case menuUpdate:
		p.engine.run(command{Do: "update"})
	case menuExit:
		p.quit()
	}
}

type keyPress struct {
	sync.Mutex
	last map[int]time.Time
}

func (k *keyPress) first(id int, at time.Time) bool {
	k.Lock()
	defer k.Unlock()
	if at.Sub(k.last[id]) < 150*time.Millisecond {
		return false
	}
	if k.last == nil {
		k.last = map[int]time.Time{}
	}
	k.last[id] = at
	return true
}

func (p *program) pressed(id int, from string) {
	if p.keys.first(id, time.Now()) {
		logLine(fmt.Sprintf("key %d (%s)", id, from))
		p.key(id)
	}
}

func (p *program) key(id int) {
	c := command{}
	switch id {
	case keyRoute:
		c.Do = "toggle"
	case keyNext, keyForward:
		c.Do = "skip"
	case keyBase:
		c.Do = "base"
	case keyOverlay:
		c.Do = "overlay"
	case keyBack:
		c.Do = "back"
	case keyMined:
		c.Do = "mined"
	case keyToBase:
		c.Do = "to_base"
	case keyReset:
		c.Do = "stop"
	}
	if err := p.engine.run(c); err != nil {
		logLine("key: " + err.Error())
		p.engine.refuse(err)
		go playCue("wrong")
	}
}
