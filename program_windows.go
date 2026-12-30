//go:build windows

package main

import (
	"fmt"
	"image"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	folderName    = "RockNavigator"
	oldFolderName = "SCNAgent"
)

const (
	wmDestroy   = 0x2
	wmCommand   = 0x111
	wmHotkey    = 0x312
	wmInput     = 0xff
	wmTray      = 0x8000 + 17
	wmDraw      = 0x8000 + 18
	wmLeftUp    = 0x202
	wmRightUp   = 0x205
	mfChecked   = 0x8
	mfDisabled  = 0x1
	mfSeparator = 0x800
	errorIcon   = 0x10
	infoIcon    = 0x40
)

type desktop struct {
	main    uintptr
	icon    uintptr
	taskbar uint32
	asked   atomic.Bool // wmDraw is on its way
}

// present has the window thread show the new pictures at once.
func (p *program) present() {
	if !p.desktop.asked.Swap(true) {
		if ok, _, _ := postMessage.Call(p.desktop.main, wmDraw, 0, 0); ok == 0 {
			p.desktop.asked.Store(false)
		}
	}
}

func (p *program) quit() { destroyWindow.Call(p.desktop.main) }

func clipboardChanges() uint32 {
	n, _, _ := clipboardSequence.Call()
	return uint32(n)
}

func attachConsole() {
	if h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		return
	}
	if ok, _, _ := attachToShell.Call(^uintptr(0)); ok != 0 {
		if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
			os.Stdout = f
		}
	}
}

func say(text string, bad bool) {
	icon := uintptr(infoIcon)
	if bad {
		icon = errorIcon
	}
	messageBox.Call(0, wide(text), wide("Rock Navigator"), icon|0x10000) // MB_SETFOREGROUND
}

func openPage(address string) {
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", address).Start(); err != nil {
		logLine("page: " + err.Error())
	}
}

var app *program // for windowProc

func runProgram() {
	runtime.LockOSThread()
	setDpiContext.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2: real pixels everywhere
	name, _ := windows.UTF16PtrFromString("Local\\RockNavigator")
	if _, err := windows.CreateMutex(nil, false, name); err == windows.ERROR_ALREADY_EXISTS {
		openPanel() // started twice
		return
	}
	old, _ := windows.UTF16PtrFromString("Local\\SCNAgent")
	if h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, old); err == nil {
		windows.CloseHandle(h)
		say(errOldRuns.Error(), true)
		return
	}
	moveOldFolder()
	dir := dataDir()
	openLog(dir)
	logLine("Rock Navigator " + appVersion)
	if logFile != nil {
		windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(logFile.Fd()))
		os.Stderr = logFile
	}
	e, err := newEngine(dir)
	if err != nil {
		logLine(err.Error())
		say(tr("Не могу открыть базу камней. Программа ничего в ней не меняла.")+"\n\n"+err.Error(), true)
		return
	}
	e.sound = e.play
	_, err = e.serve()
	if err != nil {
		logLine(err.Error())
		say(tr("Не могу открыть окно программы: ")+err.Error(), true)
		return
	}
	app = &program{engine: e}
	if err := app.createWindows(); err != nil {
		logLine(err.Error())
		say(err.Error(), true)
		return
	}
	go app.keepSaving()
	go watchUpdates()
	go app.watchGame()
	go app.watchScreen()
	go app.watchView()
	go app.drawOverlay()
	go app.drawWay()
	go watchMouse()
	go app.watchControls()
	go app.watchKeys()
	var m winMsg
	for {
		if code, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(code) <= 0 {
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	app.tray(2)
	closePanel()
	e.save()
	logLine("closed")
}

var hotKeys = map[int]uintptr{keyRoute: 0x2D, keyNext: 0x22, keyBase: 0x21, keyOverlay: 0x23, keyMined: 0x2E, keyBack: 0xBA, keyForward: 0xDE, keyToBase: 0x24, keyReset: 0x52}

func (p *program) watchKeys() {
	const alt, shift = 0x12, 0x10
	held := map[int]bool{}
	for ; ; time.Sleep(20 * time.Millisecond) {
		if !p.currentGame().active {
			continue
		}
		for id, key := range hotKeys {
			now := keyHeld(alt) && keyHeld(int(key)) && (id != keyReset || keyHeld(shift))
			if now && !held[id] {
				p.pressed(id, "keyboard")
			}
			held[id] = now
		}
	}
}

var mouseX, mouseY atomic.Int64

func mouseWay() (x, y float64) {
	return float64(mouseX.Swap(0)), -float64(mouseY.Swap(0))
}

func watchMouse() {
	runtime.LockOSThread()
	module, _, _ := getModule.Call(0)
	h, _, err := createWindow.Call(0, wide("STATIC"), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, module, 0) // only for messages
	if h == 0 {
		logLine("mouse: " + err.Error())
		return
	}
	device := struct {
		page, usage uint16
		flags       uint32
		window      uintptr
	}{1, 2, 0x100, h} // a mouse, also while the game is in front
	if ok, _, err := registerRawInput.Call(uintptr(unsafe.Pointer(&device)), 1, unsafe.Sizeof(device)); ok == 0 {
		logLine("mouse: " + err.Error())
		return
	}
	var m winMsg
	for {
		if r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		if m.msg == wmInput {
			var raw struct {
				kind, size     uint32
				device, wparam uintptr
				flags          uint16
				buttons, state uint32
				x, y           int32
				extra          uint32
			}
			size := uint32(unsafe.Sizeof(raw))
			n, _, _ := getRawInput.Call(m.lparam, 0x10000003, uintptr(unsafe.Pointer(&raw)), uintptr(unsafe.Pointer(&size)), 24)
			if int32(n) > 0 && raw.kind == 0 && raw.flags&1 == 0 { // a mouse that tells its way, not its place
				mouseX.Add(int64(raw.x))
				mouseY.Add(int64(raw.y))
			}
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

var soundMu sync.Mutex

func playCue(cue string) {
	soundMu.Lock()
	defer soundMu.Unlock()
	wave := cueWave(cues[cue])
	playSound.Call(uintptr(unsafe.Pointer(&wave[0])), 0, 0x4|0x2) // SND_MEMORY, wait for the end
	runtime.KeepAlive(wave)
}

// ---- windows ----

type overlayWindow struct {
	hwnd    uintptr
	surface screenCopy
	shown   *image.RGBA
	at      image.Point
	own     *ownPictures
	visible bool
}

// show puts the picture on the screen; nil hides the window.
func (o *overlayWindow) show(img *image.RGBA, x, y int) {
	if img == nil {
		if o.visible {
			showWindow.Call(o.hwnd, 0)
			o.visible, o.shown = false, nil
			o.own.put(o.hwnd, nil, image.Point{}, time.Now())
		}
		return
	}
	if img == o.shown && o.at == image.Pt(x, y) {
		return
	}
	screen, _, _ := getDC.Call(0)
	if screen == 0 {
		return
	}
	defer releaseDC.Call(0, screen)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if o.surface.w != w || o.surface.h != h {
		o.surface.free()
		if !newSurface(screen, w, h, &o.surface) {
			return
		}
	}
	src := unsafe.Slice((*uint32)(unsafe.Pointer(&img.Pix[0])), w*h)
	dst := unsafe.Slice((*uint32)(o.surface.bits), w*h)
	for i, c := range src { // image.RGBA is premultiplied, as Windows wants
		dst[i] = c&0xff00ff00 | c>>16&0xff | c&0xff<<16
	}
	o.own.put(o.hwnd, img, image.Pt(x, y), time.Now()) // before it is on the screen
	at, zero, size := winPoint{int32(x), int32(y)}, winPoint{}, winSize{int32(w), int32(h)}
	blend := winBlend{alpha: 255, format: 1}
	ok, _, err := updateLayeredWindow.Call(o.hwnd, screen, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&size)),
		o.surface.dc, uintptr(unsafe.Pointer(&zero)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if ok == 0 {
		logLine("overlay: " + err.Error())
		return
	}
	o.shown, o.at = img, image.Pt(x, y)
	if !o.visible {
		o.visible = true
		showWindow.Call(o.hwnd, 4)                                              // without taking the focus from the game
		setWindowPos.Call(o.hwnd, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x10|0x0200) // topmost
	}
}

func windowProc(hwnd uintptr, message uint32, wparam, lparam uintptr) uintptr {
	if p := app; p != nil && p.desktop.main != 0 && hwnd == p.desktop.main {
		switch {
		case p.desktop.taskbar != 0 && message == p.desktop.taskbar:
			p.tray(0)
			return 0
		case message == wmDraw:
			p.desktop.asked.Store(false)
			p.refresh()
			return 0
		case message == wmHotkey: // see watchKeys
			p.pressed(int(wparam), "system")
			return 0
		case message == wmTray:
			switch lparam & 0xffff {
			case wmLeftUp:
				openPanel()
			case wmRightUp:
				p.menu()
			}
			return 0
		case message == wmCommand:
			p.choose(int(wparam & 0xffff))
			return 0
		case message == wmDestroy:
			postQuit.Call(0)
			return 0
		}
	}
	r, _, _ := defWindowProc.Call(hwnd, uintptr(message), wparam, lparam)
	return r
}

func (p *program) createWindows() error {
	module, _, _ := getModule.Call(0)
	class := winClass{wndProc: syscall.NewCallback(windowProc), instance: module, name: wideText("RockNavigatorWindow")}
	class.size = uint32(unsafe.Sizeof(class))
	if ok, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); ok == 0 {
		return fmt.Errorf("RegisterClass: %w", err)
	}
	create := func(style, extra uintptr) (uintptr, error) {
		h, _, err := createWindow.Call(extra, wide("RockNavigatorWindow"), wide("Rock Navigator"), style, 0, 0, 0, 0, 0, 0, module, 0)
		if h == 0 {
			return 0, fmt.Errorf("CreateWindow: %w", err)
		}
		return h, nil
	}
	var err error
	if p.desktop.main, err = create(0, 0); err != nil {
		return err
	}
	for _, o := range []*overlayWindow{&p.course, &p.spot, &p.mapView, &p.guide} {
		if o.hwnd, err = create(0x80000000, 0x80000|0x8|0x20|0x80|0x8000000); err != nil {
			return err
		}
		o.own = &p.own
	}
	p.own.mu.Lock()
	p.own.quick = []uintptr{p.course.hwnd, p.spot.hwnd, p.mapView.hwnd}
	p.own.mu.Unlock()
	p.desktop.icon, _, _ = loadImage.Call(module, 1, 1, 0, 0, 0x40)
	message, _, _ := registerWindowMessage.Call(wide("TaskbarCreated"))
	p.desktop.taskbar = uint32(message)
	if !p.tray(0) {
		logLine("tray icon refused")
	}
	for id, key := range hotKeys {
		with := uintptr(0x4000 | 0x1) // Alt, no repeat
		if id == keyReset {
			with |= 0x4 // Shift
		}
		if ok, _, err := registerHotKey.Call(p.desktop.main, uintptr(id), with, key); ok == 0 {
			logLine(fmt.Sprintf("hot key %d: %v", id, err))
		}
	}
	return nil
}

// tray adds (0) or removes (2) the icon.
func (p *program) tray(action uintptr) bool {
	d := notifyData{hwnd: p.desktop.main, uid: 1, flags: 1 | 2 | 4, callback: wmTray, icon: p.desktop.icon}
	d.size = uint32(unsafe.Sizeof(d))
	copy(d.tip[:len(d.tip)-1], windows.StringToUTF16("Rock Navigator "+appVersion))
	ok, _, _ := notifyIcon.Call(action, uintptr(unsafe.Pointer(&d)))
	return ok != 0
}

func (p *program) menu() {
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	p.engine.mu.Lock()
	set, routing := p.engine.db.Settings, p.engine.routing()
	p.engine.mu.Unlock()
	add := func(id uintptr, on bool, text string) {
		flags := uintptr(0)
		if on {
			flags = mfChecked
		}
		appendMenu.Call(menu, flags, id, wide(text))
	}
	appendMenu.Call(menu, mfDisabled, 0, wide("Rock Navigator "+appVersion))
	appendMenu.Call(menu, mfSeparator, 0, 0)
	add(menuPage, false, tr("Открыть"))
	add(menuRoute, routing, tr("Маршрут через все депозиты")+"\tAlt+Insert")
	add(menuOverlay, set.Overlay, tr("Карта поверх игры")+"\tAlt+End")
	add(menuCorridor, !set.HideCorridor, tr("Коридор движения"))
	add(menuSound, set.Sound, tr("Звуки"))
	appendMenu.Call(menu, mfSeparator, 0, 0)
	if v := newVersion(); v != "" {
		add(menuUpdate, false, tr("Обновить до ")+v)
	}
	add(menuExit, false, tr("Выход"))
	var at winPoint
	getCursorPos.Call(uintptr(unsafe.Pointer(&at)))
	setForeground.Call(p.desktop.main)
	trackMenu.Call(menu, 0x2, uintptr(at.x), uintptr(at.y), 0, p.desktop.main, 0)
	destroyMenu.Call(menu)
}
