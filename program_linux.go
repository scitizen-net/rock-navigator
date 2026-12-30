package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	_ "embed"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

const (
	folderName    = "rock-navigator"
	oldFolderName = "scn-agent"
)

type desktop struct {
	leave chan struct{}
	draw  chan struct{}
	once  sync.Once
}

// present has the new pictures shown at once.
func (p *program) present() {
	select {
	case p.desktop.draw <- struct{}{}:
	default: // asked already
	}
}

func (p *program) quit() { p.desktop.once.Do(func() { close(p.desktop.leave) }) }

func attachConsole() {}

func say(text string, bad bool) {
	fmt.Fprintln(os.Stderr, text)
	kind := "--info"
	if bad {
		kind = "--error"
	}
	if err := exec.Command("zenity", kind, "--no-markup", "--title", "Rock Navigator", "--text", text).Run(); err != nil {
		logLine("message: " + text)
	}
}

func openPage(address string) {
	if err := exec.Command("xdg-open", address).Run(); err != nil {
		logLine("page: " + err.Error())
	}
}

// held tells whether the program that made this file still runs.
func held(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return errors.Is(unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB), unix.EWOULDBLOCK)
}

var onlyOne *os.File // locked while the program runs

func runProgram() {
	if held(filepath.Join(dataRoot(), oldFolderName, "running")) {
		say(errOldRuns.Error(), true)
		return
	}
	moveOldFolder()
	dir := dataDir()
	os.MkdirAll(dir, 0700)
	var err error
	if onlyOne, err = os.OpenFile(filepath.Join(dir, "running"), os.O_CREATE|os.O_RDWR, 0600); err == nil {
		if err := unix.Flock(int(onlyOne.Fd()), unix.LOCK_EX|unix.LOCK_NB); errors.Is(err, unix.EWOULDBLOCK) {
			openPanel() // started twice
			return
		}
	}
	openLog(dir)
	logLine("Rock Navigator " + appVersion + " on " + os.Getenv("XDG_SESSION_TYPE") + " " + os.Getenv("XDG_CURRENT_DESKTOP"))
	e, err := newEngine(dir)
	if err != nil {
		logLine(err.Error())
		say(tr("Не могу открыть базу камней. Программа ничего в ней не меняла.")+"\n\n"+err.Error(), true)
		return
	}
	e.sound = e.play
	address, err := e.serve()
	if err != nil {
		logLine(err.Error())
		say(tr("Не могу открыть окно программы: ")+err.Error(), true)
		return
	}
	fmt.Println(address)
	p := &program{engine: e, desktop: desktop{leave: make(chan struct{}), draw: make(chan struct{}, 1)}}
	stopped := make(chan os.Signal, 1)
	signal.Notify(stopped, syscall.SIGTERM, syscall.SIGINT)
	go func() { <-stopped; p.quit() }()
	go p.keepSaving()
	go watchUpdates()
	if desk, err = openDesktop(); err == nil {
		err = p.start()
	}
	if err != nil {
		logLine(err.Error())
		e.mu.Lock()
		e.game = tr("Нет доступа к экрану: ") + err.Error()
		e.mu.Unlock()
	}
	endTray := p.startTray()
	<-p.desktop.leave
	endTray()
	closePanel()
	e.save()
	logLine("closed")
}

// start follows the game and shows the overlay.
func (p *program) start() (err error) {
	for _, o := range []*overlayWindow{&p.course, &p.spot, &p.mapView, &p.guide} {
		if *o, err = desk.newOverlay(&p.own); err != nil {
			return err
		}
	}
	p.own.mu.Lock()
	p.own.quick = []uintptr{uintptr(p.course.win), uintptr(p.spot.win), uintptr(p.mapView.win)}
	p.own.mu.Unlock()
	desk.grabKeys()
	go func() {
		err := desk.follow(func(id int) { p.pressed(id, "system") })
		logLine(err.Error()) // the desktop is closing
		p.quit()
	}()
	go p.watchGame()
	go p.watchScreen()
	go p.watchView()
	go p.drawOverlay()
	go p.drawWay()
	go p.watchControls()
	go func() {
		for range p.desktop.draw {
			p.refresh()
		}
	}()
	return nil
}

var soundMu sync.Mutex

func playCue(cue string) {
	soundMu.Lock()
	defer soundMu.Unlock()
	f, err := os.CreateTemp("", "rock-*.wav")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	f.Write(cueWave(cues[cue]))
	f.Close()
	for _, player := range [][]string{{"pw-play"}, {"paplay"}, {"aplay", "-q"}} {
		if exec.Command(player[0], append(player[1:], f.Name())...).Run() == nil {
			return
		}
	}
}

// ---- tray ----

//go:embed assets/icon.png
var iconPicture []byte

func (p *program) startTray() func() {
	bus, err := dbus.SessionBus()
	shown := false
	if err == nil {
		err = bus.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.kde.StatusNotifierWatcher").Store(&shown)
	}
	if err != nil || !shown {
		logLine(fmt.Sprintf("no place for a tray icon: %v", err))
		openPanel()
	}
	if err != nil {
		return func() {}
	}
	begin, end := systray.RunWithExternalLoop(func() { p.fillTray() }, nil)
	begin()
	return end
}

func (p *program) fillTray() {
	systray.SetIcon(iconPicture)
	systray.SetTooltip("Rock Navigator " + appVersion)
	systray.SetOnTapped(openPanel)
	systray.AddMenuItem("Rock Navigator "+appVersion, "").Disable()
	systray.AddSeparator()
	var follow []func()
	add := func(id int, text func() string, on func(settings) bool) *systray.MenuItem {
		shown := text()
		item := systray.AddMenuItem(shown, "")
		if on != nil {
			item.Remove()
			item = systray.AddMenuItemCheckbox(shown, "", p.set(on))
		}
		follow = append(follow, func() {
			if now := text(); now != shown {
				shown = now
				item.SetTitle(now)
			}
			if on == nil {
				return
			}
			if now := p.set(on); now != item.Checked() && now {
				item.Check()
			} else if now != item.Checked() {
				item.Uncheck()
			}
		})
		go func() {
			for range item.ClickedCh {
				p.choose(id)
			}
		}()
		return item
	}
	add(menuPage, func() string { return tr("Открыть") }, nil)
	add(menuRoute, func() string { return tr("Маршрут через все депозиты") + " (Alt+Insert)" }, func(settings) bool { return p.engine.routing() })
	add(menuOverlay, func() string { return tr("Карта поверх игры") + " (Alt+End)" }, func(s settings) bool { return s.Overlay })
	add(menuCorridor, func() string { return tr("Коридор движения") }, func(s settings) bool { return !s.HideCorridor })
	add(menuSound, func() string { return tr("Звуки") }, func(s settings) bool { return s.Sound })
	systray.AddSeparator()
	update := add(menuUpdate, func() string { return tr("Обновить до ") + newVersion() }, nil)
	update.Hide()
	add(menuExit, func() string { return tr("Выход") }, nil)
	go func() { // the window and the keys change these too
		for found := false; ; time.Sleep(500 * time.Millisecond) {
			for _, f := range follow {
				f()
			}
			if now := newVersion() != ""; now != found {
				found = now
				if found {
					update.Show()
				} else {
					update.Hide()
				}
			}
		}
	}()
}

func (p *program) set(on func(settings) bool) bool {
	p.engine.mu.Lock()
	defer p.engine.mu.Unlock()
	return on(p.engine.db.Settings)
}
