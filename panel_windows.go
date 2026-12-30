//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
)

const panelTitle = "Rock Navigator"

var (
	findWindow = user32.NewProc("FindWindowW")
	dwmSet     = dwmapi.NewProc("DwmSetWindowAttribute")
)

func panelWindow() uintptr {
	h, _, _ := findWindow.Call(wide("webview"), wide(panelTitle))
	return h
}

func openPanel() {
	if h := panelWindow(); h != 0 {
		if iconic, _, _ := isIconic.Call(h); iconic != 0 {
			showWindow.Call(h, 9) // restore
		}
		setForeground.Call(h)
		return
	}
	self, err := os.Executable()
	if err == nil {
		err = exec.Command(self, "panel", currentLanguage()).Start()
	}
	if err != nil {
		logLine("panel: " + err.Error())
	}
}

func closePanel() {
	if h := panelWindow(); h != 0 {
		postMessage.Call(h, 0x10, 0, 0) // WM_CLOSE
	}
}

// runPanel is "RockNavigator.exe panel".
func runPanel(dir string) error {
	runtime.LockOSThread()
	setDpiContext.Call(^uintptr(3))
	openLog(dir)
	address := runningAddress(dir)
	if address == "" {
		return told("Rock Navigator не запущен")
	}
	page := "http://" + address + "/"
	if v, err := webviewloader.GetInstalledVersion(); err != nil || v == "" {
		// Part of Windows 10 and 11; without it the browser is all there is.
		logLine("panel: no WebView2, opening the browser")
		openPage(page)
		return nil
	}
	width, _, _ := getSystemMetrics.Call(0)
	height, _, _ := getSystemMetrics.Call(1)
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  filepath.Join(dir, "panel"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{Title: panelTitle, IconId: 1, Center: true,
			Width: min(uint(width)*9/10, uint(height)*13/10), Height: uint(height) * 8 / 10},
	})
	if w == nil {
		return told("не удалось открыть окно")
	}
	dark := uint32(1)
	dwmSet.Call(uintptr(w.Window()), 20, uintptr(unsafe.Pointer(&dark)), 4) // dark title bar
	w.SetSize(900, 600, webview2.HintMin)
	w.Navigate(page)
	w.Run()
	return nil
}
