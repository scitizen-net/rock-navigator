package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/shape"
	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"
)

type xDesktop struct {
	conn   *xgb.Conn // windows, keys, clipboard
	eyes   *xgb.Conn // pictures of the game: large answers must not hold up the rest
	root   xproto.Window
	screen *xproto.ScreenInfo
	visual xproto.Visualid // with transparency
	colors xproto.Colormap
	atoms  map[string]xproto.Atom

	helper   xproto.Window // owns nothing, only asks for the clipboard
	changes  atomic.Uint32
	clipMu   sync.Mutex
	answered chan bool

	keysMu   sync.Mutex
	keys     []byte
	keysAt   time.Time
	released xproto.Timestamp

	gameMu sync.Mutex
	game   xproto.Window
	corner image.Point // of the game's picture on the screen
	paths  map[uint32]string
}

var desk *xDesktop

func dialX() (*xgb.Conn, error) {
	conn, number, err := dialXDisplay(os.Getenv("DISPLAY"))
	if err != nil {
		return nil, err
	}
	_, cookie := xCookie(number)
	if cookie == nil {
		return xgb.NewConnNet(conn)
	}
	return xgb.NewConnNetWithCookieHex(conn, hex.EncodeToString(cookie))
}

func openDesktop() (*xDesktop, error) {
	xgb.Logger = log.New(io.Discard, "", 0)
	conn, err := dialX()
	if err != nil {
		return nil, err
	}
	eyes, err := dialX()
	if err != nil {
		return nil, err
	}
	d := &xDesktop{conn: conn, eyes: eyes, atoms: map[string]xproto.Atom{}, answered: make(chan bool, 1), paths: map[uint32]string{}}
	d.screen = xproto.Setup(conn).DefaultScreen(conn)
	d.root = d.screen.Root
	for _, depth := range d.screen.AllowedDepths {
		for _, v := range depth.Visuals {
			if depth.Depth == 32 && v.Class == xproto.VisualClassTrueColor && v.RedMask == 0xff0000 && v.BlueMask == 0xff && d.visual == 0 {
				d.visual = v.VisualId
			}
		}
	}
	if d.visual == 0 {
		return nil, errors.New("X11: no transparent windows")
	}
	if d.colors, err = xproto.NewColormapId(conn); err != nil {
		return nil, err
	}
	if err = xproto.CreateColormapChecked(conn, xproto.ColormapAllocNone, d.colors, d.root, d.visual).Check(); err != nil {
		return nil, err
	}
	for _, name := range []string{"_NET_ACTIVE_WINDOW", "_NET_CLIENT_LIST", "_NET_WM_NAME", "_NET_WM_PID", "_NET_WM_WINDOW_TYPE",
		"_NET_WM_WINDOW_TYPE_NOTIFICATION", "UTF8_STRING", "CLIPBOARD", "ROCK_CLIPBOARD"} {
		a, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return nil, err
		}
		d.atoms[name] = a.Atom
	}
	if err = shape.Init(conn); err != nil { // the overlay must let clicks through
		return nil, fmt.Errorf("X11 Shape: %w", err)
	}
	if _, err = shape.QueryVersion(conn).Reply(); err != nil {
		return nil, fmt.Errorf("X11 Shape: %w", err)
	}
	if d.helper, err = xproto.NewWindowId(conn); err != nil {
		return nil, err
	}
	xproto.CreateWindow(conn, 0, d.helper, d.root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly, 0, 0, nil)
	if xfixes.Init(conn) == nil {
		xfixes.QueryVersion(conn, 2, 0).Reply()
		xfixes.SelectSelectionInput(conn, d.helper, d.atoms["CLIPBOARD"], xfixes.SelectionEventMaskSetSelectionOwner)
	} else {
		logLine("clipboard changes are not reported")
	}
	return d, nil
}

// follow handles what the X server reports until the connection ends.
func (d *xDesktop) follow(key func(id int)) error {
	for {
		event, err := d.conn.WaitForEvent()
		if event == nil && err == nil {
			return errors.New("X11: connection lost")
		}
		switch e := event.(type) {
		case xproto.KeyPressEvent:
			// A held key comes as pairs of release and press at the same moment.
			if e.Time != d.released {
				if id := hotKeys[e.Detail]; id != 0 {
					key(id)
				}
			}
		case xproto.KeyReleaseEvent:
			d.released = e.Time
		case xfixes.SelectionNotifyEvent:
			d.changes.Add(1)
		case xproto.SelectionNotifyEvent:
			select {
			case d.answered <- e.Property != 0:
			default:
			}
		}
	}
}

// ---- keys ----

var hotKeys = map[xproto.Keycode]int{118: keyRoute, 117: keyNext, 112: keyBase, 115: keyOverlay, 119: keyMined, 47: keyBack, 48: keyForward, 110: keyToBase, 27: keyReset}

var flightKeys = map[int]byte{keyA: 38, keyD: 40, keyQ: 24, keyE: 26, keyW: 25, keyS: 39, keySpace: 65, keyLeftCtrl: 37}

func (d *xDesktop) grabKeys() {
	for code, id := range hotKeys {
		with := uint16(xproto.ModMask1)
		if id == keyReset {
			with |= xproto.ModMaskShift
		}
		for _, locks := range []uint16{0, xproto.ModMaskLock, xproto.ModMask2, xproto.ModMaskLock | xproto.ModMask2} { // Caps Lock, Num Lock
			err := xproto.GrabKeyChecked(d.conn, false, d.root, with|locks, code, xproto.GrabModeAsync, xproto.GrabModeAsync).Check()
			if err != nil {
				logLine(fmt.Sprintf("hot key %d: %v", hotKeys[code], err))
				break
			}
		}
	}
}

func keyHeld(key int) bool {
	d := desk
	d.keysMu.Lock()
	defer d.keysMu.Unlock()
	if time.Since(d.keysAt) > 20*time.Millisecond {
		r, err := xproto.QueryKeymap(d.conn).Reply()
		if err != nil {
			return false
		}
		d.keys, d.keysAt = r.Keys, time.Now()
	}
	code := flightKeys[key]
	return code != 0 && d.keys[code/8]&(1<<(code%8)) != 0
}

// mouseWay: X11 tells it only to the game that holds the pointer.
func mouseWay() (x, y float64) { return 0, 0 }

// stickPresent: with a stick the ship may roll without the keyboard.
func stickPresent() bool {
	found, _ := filepath.Glob("/dev/input/js*")
	return len(found) > 0
}

// ---- clipboard ----

func clipboardChanges() uint32 { return desk.changes.Load() }

// clipboardText returns short text from the clipboard.
func clipboardText() string {
	d := desk
	if d == nil {
		return ""
	}
	d.clipMu.Lock()
	defer d.clipMu.Unlock()
	select {
	case <-d.answered:
	default:
	}
	place := d.atoms["ROCK_CLIPBOARD"]
	xproto.ConvertSelection(d.conn, d.helper, d.atoms["CLIPBOARD"], d.atoms["UTF8_STRING"], place, xproto.TimeCurrentTime)
	select {
	case ok := <-d.answered:
		if !ok {
			return ""
		}
	case <-time.After(time.Second):
		return ""
	}
	r, err := xproto.GetProperty(d.conn, true, d.helper, place, xproto.GetPropertyTypeAny, 0, 1024).Reply()
	if err != nil || r.Format != 8 || r.BytesAfter > 0 {
		return ""
	}
	return strings.TrimRight(string(r.Value), "\x00")
}

// ---- the game ----

func (d *xDesktop) property(w xproto.Window, name xproto.Atom) []byte {
	r, err := xproto.GetProperty(d.conn, false, w, name, xproto.GetPropertyTypeAny, 0, 4096).Reply()
	if err != nil {
		return nil
	}
	return r.Value
}

func windowsIn(value []byte) (out []xproto.Window) {
	for ; len(value) >= 4; value = value[4:] {
		out = append(out, xproto.Window(xgb.Get32(value)))
	}
	return
}

func gameTitle(class, title string) bool {
	class, title = strings.ToLower(class), strings.ToLower(strings.TrimSpace(title))
	return strings.Contains(class, "starcitizen.exe") || title == "star citizen" || title == "star citizen (ptu)"
}

func findGame() gameWindow { return desk.findGame() }

func (d *xDesktop) findGame() (out gameWindow) {
	windows := windowsIn(d.property(d.root, d.atoms["_NET_CLIENT_LIST"]))
	if len(windows) == 0 { // no window manager to ask
		if t, err := xproto.QueryTree(d.conn, d.root).Reply(); err == nil {
			windows = t.Children
		}
	}
	for _, w := range windows {
		title := d.property(w, d.atoms["_NET_WM_NAME"])
		if len(title) == 0 {
			title = d.property(w, xproto.AtomWmName)
		}
		var pid uint32
		if v := d.property(w, d.atoms["_NET_WM_PID"]); len(v) >= 4 {
			pid = xgb.Get32(v)
		}
		if !gameTitle(string(d.property(w, xproto.AtomWmClass)), string(title)) && !isGameProcess(pid) {
			continue
		}
		g, err := xproto.GetGeometry(d.conn, xproto.Drawable(w)).Reply()
		if err != nil || g.Width < 800 || g.Height < 600 {
			continue // the launcher's splash or a helper window
		}
		at, err := xproto.TranslateCoordinates(d.conn, w, d.root, 0, 0).Reply()
		if err != nil {
			continue
		}
		corner := image.Pt(int(at.DstX), int(at.DstY))
		out.area = image.Rect(0, 0, int(g.Width), int(g.Height)).Add(corner)
		out.active = d.inFront(w)
		out.path = d.gamePath()
		d.gameMu.Lock()
		d.game, d.corner = w, corner
		d.gameMu.Unlock()
		return out
	}
	if path := d.gamePath(); path != unknownPath {
		return gameWindow{path: path}
	}
	return gameWindow{}
}

func (d *xDesktop) inFront(w xproto.Window) bool {
	if active := windowsIn(d.property(d.root, d.atoms["_NET_ACTIVE_WINDOW"])); len(active) > 0 {
		return active[0] == w
	}
	f, err := xproto.GetInputFocus(d.conn).Reply()
	return err == nil && f.Focus == w
}

func isGameProcess(pid uint32) bool {
	if pid == 0 {
		return false
	}
	name, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
	if err == nil && strings.EqualFold(strings.TrimSpace(string(name)), "StarCitizen.exe") {
		return true
	}
	line, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	return err == nil && gameCommand(string(line))
}

func gameCommand(line string) bool {
	program, _, _ := strings.Cut(line, "\x00")
	return strings.EqualFold(program[strings.LastIndexAny(program, `/\`)+1:], "StarCitizen.exe")
}

const unknownPath = "StarCitizen.exe"

func (d *xDesktop) gamePath() string {
	for pid, path := range d.paths {
		if isGameProcess(pid) {
			return path
		}
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return unknownPath
	}
	for _, e := range entries {
		n, err := strconv.ParseUint(e.Name(), 10, 32)
		if err != nil || !isGameProcess(uint32(n)) {
			continue
		}
		pid := uint32(n)
		maps, err := os.ReadFile(fmt.Sprintf("/proc/%d/maps", pid))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(maps), "\n") {
			i := strings.IndexByte(line, '/')
			if i < 0 || !strings.HasSuffix(strings.ToLower(line), "/bin64/starcitizen.exe") {
				continue
			}
			for _, path := range []string{line[i:], fmt.Sprintf("/proc/%d/root%s", pid, line[i:])} {
				if _, err := os.Stat(path); err == nil {
					d.paths[pid] = path
					logLine("game at " + line[i:])
					return path
				}
			}
		}
	}
	return unknownPath
}

// screenCopy takes pictures of the game's window.
type screenCopy struct{}

func (screenCopy) take(r image.Rectangle) (*image.RGBA, error) {
	d := desk
	d.gameMu.Lock()
	w, corner := d.game, d.corner
	d.gameMu.Unlock()
	r = r.Sub(corner)
	p, err := xproto.GetImage(d.eyes, xproto.ImageFormatZPixmap, xproto.Drawable(w), int16(r.Min.X), int16(r.Min.Y), uint16(r.Dx()), uint16(r.Dy()), 0xffffffff).Reply()
	if err != nil {
		return nil, err
	}
	n := r.Dx() * r.Dy()
	if len(p.Data) < n*4 {
		return nil, fmt.Errorf("X11: picture of depth %d", p.Depth)
	}
	img := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for i := 0; i < n*4; i += 4 {
		s, t := p.Data[i:i+4:i+4], img.Pix[i:i+4:i+4]
		if p.Depth == 30 { // ten bits a colour
			v := xgb.Get32(s)
			t[0], t[1], t[2] = byte(v>>22), byte(v>>12), byte(v>>2)
		} else {
			t[0], t[1], t[2] = s[2], s[1], s[0]
		}
		t[3] = 255
	}
	return img, nil
}

// ---- overlay windows ----

type overlayWindow struct {
	win     xproto.Window
	pixels  xproto.Pixmap // the window's background: the server repaints it by itself
	gc      xproto.Gcontext
	size    image.Point
	at      image.Point
	shown   *image.RGBA
	own     *ownPictures
	visible bool
	raised  time.Time
}

func (d *xDesktop) newOverlay(own *ownPictures) (o overlayWindow, err error) {
	if o.win, err = xproto.NewWindowId(d.conn); err != nil {
		return
	}
	if o.gc, err = xproto.NewGcontextId(d.conn); err != nil {
		return
	}
	err = xproto.CreateWindowChecked(d.conn, 32, o.win, d.root, 0, 0, 1, 1, 0, xproto.WindowClassInputOutput, d.visual,
		xproto.CwBackPixel|xproto.CwBorderPixel|xproto.CwOverrideRedirect|xproto.CwColormap, []uint32{0, 0, 1, uint32(d.colors)}).Check()
	if err != nil {
		return
	}
	xproto.CreateGC(d.conn, o.gc, xproto.Drawable(o.win), 0, nil)
	name := "Rock Navigator overlay"
	xproto.ChangeProperty(d.conn, xproto.PropModeReplace, o.win, xproto.AtomWmName, xproto.AtomString, 8, uint32(len(name)), []byte(name))
	kind := make([]byte, 4)
	xgb.Put32(kind, uint32(d.atoms["_NET_WM_WINDOW_TYPE_NOTIFICATION"]))
	xproto.ChangeProperty(d.conn, xproto.PropModeReplace, o.win, d.atoms["_NET_WM_WINDOW_TYPE"], xproto.AtomAtom, 32, 1, kind)
	// Nothing of it takes the mouse.
	err = shape.RectanglesChecked(d.conn, shape.SoSet, shape.SkInput, 0, o.win, 0, 0, nil).Check()
	o.own = own
	return
}

const tile = 64 // only the tiles that changed are sent

// show puts the picture on the screen; nil hides the window.
func (o *overlayWindow) show(img *image.RGBA, x, y int) {
	c := desk.conn
	if img == nil {
		if o.visible {
			xproto.UnmapWindow(c, o.win)
			o.visible = false
			o.own.put(uintptr(o.win), nil, image.Point{}, time.Now())
		}
		return
	}
	at := image.Pt(x, y)
	if o.visible && time.Since(o.raised) > 2*time.Second {
		o.raised = time.Now()
		xproto.ConfigureWindow(c, o.win, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
	}
	if img == o.shown && at == o.at && o.visible {
		return
	}
	size := img.Rect.Size()
	old := o.shown
	if size != o.size {
		if o.pixels != 0 {
			xproto.FreePixmap(c, o.pixels)
		}
		var err error
		if o.pixels, err = xproto.NewPixmapId(c); err != nil {
			return
		}
		xproto.CreatePixmap(c, 32, o.pixels, xproto.Drawable(o.win), uint16(size.X), uint16(size.Y))
		o.size, old = size, nil
	}
	o.own.put(uintptr(o.win), img, at, time.Now()) // before it is on the screen
	var changed []image.Rectangle
	for ty := 0; ty < size.Y; ty += tile {
		for tx := 0; tx < size.X; tx += tile {
			r := image.Rect(tx, ty, min(tx+tile, size.X), min(ty+tile, size.Y))
			if old == nil || !sameTile(old, img, r) {
				xproto.PutImage(c, xproto.ImageFormatZPixmap, xproto.Drawable(o.pixels), o.gc, uint16(r.Dx()), uint16(r.Dy()), int16(r.Min.X), int16(r.Min.Y), 0, 32, tilePixels(img, r))
				changed = append(changed, r)
			}
		}
	}
	if old == nil {
		xproto.ChangeWindowAttributes(c, o.win, xproto.CwBackPixmap, []uint32{uint32(o.pixels)})
	}
	if old == nil || at != o.at || !o.visible {
		xproto.ConfigureWindow(c, o.win, xproto.ConfigWindowX|xproto.ConfigWindowY|xproto.ConfigWindowWidth|xproto.ConfigWindowHeight|xproto.ConfigWindowStackMode,
			[]uint32{uint32(int32(x)), uint32(int32(y)), uint32(size.X), uint32(size.Y), xproto.StackModeAbove})
		o.at = at
	}
	if o.shown = img; !o.visible {
		o.visible = true
		xproto.MapWindow(c, o.win)
	}
	for _, r := range changed {
		xproto.ClearArea(c, false, o.win, int16(r.Min.X), int16(r.Min.Y), uint16(r.Dx()), uint16(r.Dy()))
	}
}

func sameTile(a, b *image.RGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i, n := a.PixOffset(r.Min.X, y), r.Dx()*4
		if string(a.Pix[i:i+n]) != string(b.Pix[i:i+n]) {
			return false
		}
	}
	return true
}

func tilePixels(img *image.RGBA, r image.Rectangle) []byte {
	out := make([]byte, 0, r.Dx()*r.Dy()*4)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := img.Pix[img.PixOffset(r.Min.X, y):][:r.Dx()*4]
		for x := 0; x < len(row); x += 4 {
			out = append(out, row[x+2], row[x+1], row[x], row[x+3])
		}
	}
	return out
}
