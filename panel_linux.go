package main

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
)

//go:embed assets/panel.py
var panelScript string

var panel struct {
	sync.Mutex
	running *exec.Cmd
}

func openPanel() {
	self, err := os.Executable()
	if err != nil {
		logLine("panel: " + err.Error())
		return
	}
	c := exec.Command(self, "panel", currentLanguage())
	if err := c.Start(); err != nil {
		logLine("panel: " + err.Error())
		return
	}
	panel.Lock()
	first := panel.running == nil // a second one only brings the first to the front
	if first {
		panel.running = c
	}
	panel.Unlock()
	go func() {
		c.Wait()
		if first {
			panel.Lock()
			panel.running = nil
			panel.Unlock()
		}
	}()
}

func closePanel() {
	panel.Lock()
	defer panel.Unlock()
	if panel.running != nil {
		panel.running.Process.Signal(syscall.SIGTERM)
	}
}

// runPanel is "rock-navigator panel".
func runPanel(dir string) error {
	openLog(dir)
	address := runningAddress(dir)
	if address == "" {
		return told("Rock Navigator не запущен")
	}
	page := "http://" + address + "/"
	// The system's own Python: others lack GTK.
	others, _ := filepath.Glob("/usr/bin/python3.[0-9][0-9]")
	for _, python := range append([]string{"/usr/bin/python3"}, others...) {
		if exec.Command(python, "-c", panelScript, "check").Run() == nil {
			return syscall.Exec(python, []string{"rock-navigator-panel", "-c", panelScript, page, tr("Сохранить")}, os.Environ())
		}
	}
	logLine("panel: no GTK with WebKit, opening the browser")
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "brave-browser", "microsoft-edge"} {
		if path, err := exec.LookPath(name); err == nil {
			return syscall.Exec(path, []string{name, "--app=" + page, "--user-data-dir=" + filepath.Join(dir, "panel")}, os.Environ())
		}
	}
	openPage(page)
	return nil
}
