//go:build windows

package main

import (
	"image"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	winmm    = windows.NewLazySystemDLL("winmm.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	registerClass         = user32.NewProc("RegisterClassExW")
	createWindow          = user32.NewProc("CreateWindowExW")
	defWindowProc         = user32.NewProc("DefWindowProcW")
	getMessage            = user32.NewProc("GetMessageW")
	translateMessage      = user32.NewProc("TranslateMessage")
	dispatchMessage       = user32.NewProc("DispatchMessageW")
	postQuit              = user32.NewProc("PostQuitMessage")
	destroyWindow         = user32.NewProc("DestroyWindow")
	showWindow            = user32.NewProc("ShowWindow")
	setWindowPos          = user32.NewProc("SetWindowPos")
	updateLayeredWindow   = user32.NewProc("UpdateLayeredWindow")
	getSystemMetrics      = user32.NewProc("GetSystemMetrics")
	postMessage           = user32.NewProc("PostMessageW")
	getDC                 = user32.NewProc("GetDC")
	releaseDC             = user32.NewProc("ReleaseDC")
	loadImage             = user32.NewProc("LoadImageW")
	createMenu            = user32.NewProc("CreatePopupMenu")
	appendMenu            = user32.NewProc("AppendMenuW")
	trackMenu             = user32.NewProc("TrackPopupMenu")
	destroyMenu           = user32.NewProc("DestroyMenu")
	getCursorPos          = user32.NewProc("GetCursorPos")
	setForeground         = user32.NewProc("SetForegroundWindow")
	getForegroundWindow   = user32.NewProc("GetForegroundWindow")
	registerWindowMessage = user32.NewProc("RegisterWindowMessageW")
	registerRawInput      = user32.NewProc("RegisterRawInputDevices")
	getRawInput           = user32.NewProc("GetRawInputData")
	registerHotKey        = user32.NewProc("RegisterHotKey")
	messageBox            = user32.NewProc("MessageBoxW")
	isWindowVisible       = user32.NewProc("IsWindowVisible")
	isIconic              = user32.NewProc("IsIconic")
	enumWindows           = user32.NewProc("EnumWindows")
	windowPID             = user32.NewProc("GetWindowThreadProcessId")
	getClientRect         = user32.NewProc("GetClientRect")
	clientToScreen        = user32.NewProc("ClientToScreen")
	setDpiContext         = user32.NewProc("SetProcessDpiAwarenessContext")
	openClipboard         = user32.NewProc("OpenClipboard")
	closeClipboard        = user32.NewProc("CloseClipboard")
	getClipboardData      = user32.NewProc("GetClipboardData")
	clipboardSequence     = user32.NewProc("GetClipboardSequenceNumber")

	createCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	createDIBSection   = gdi32.NewProc("CreateDIBSection")
	selectObject       = gdi32.NewProc("SelectObject")
	deleteObject       = gdi32.NewProc("DeleteObject")
	deleteDC           = gdi32.NewProc("DeleteDC")
	bitBlt             = gdi32.NewProc("BitBlt")
	gdiFlush           = gdi32.NewProc("GdiFlush")

	notifyIcon    = shell32.NewProc("Shell_NotifyIconW")
	getModule     = kernel32.NewProc("GetModuleHandleW")
	attachToShell = kernel32.NewProc("AttachConsole")
	globalSize    = kernel32.NewProc("GlobalSize")
	globalLock    = kernel32.NewProc("GlobalLock")
	globalUnlock  = kernel32.NewProc("GlobalUnlock")
	playSound     = winmm.NewProc("PlaySoundW")
	joyPosition   = winmm.NewProc("joyGetPosEx")
	keyState      = user32.NewProc("GetAsyncKeyState")
)

// stickPresent: with a stick the ship may roll without the keyboard.
func stickPresent() bool {
	for id := range uintptr(16) {
		info := [13]uint32{52, 0xff}
		if r, _, _ := joyPosition.Call(id, uintptr(unsafe.Pointer(&info[0]))); r == 0 {
			return true
		}
	}
	return false
}

func keyHeld(key int) bool {
	s, _, _ := keyState.Call(uintptr(key))
	return s&0x8000 != 0
}

type winClass struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}
type winPoint struct{ x, y int32 }
type winSize struct{ cx, cy int32 }
type winRect struct{ left, top, right, bottom int32 }
type winMsg struct {
	hwnd           uintptr
	msg            uint32
	wparam, lparam uintptr
	time           uint32
	pt             winPoint
	private        uint32
}
type winBitmapInfo struct {
	size, width, height         uint32
	planes, bitCount            uint16
	compression, sizeImage      uint32
	xPels, yPels                int32
	colorsUsed, colorsImportant uint32
	color                       uint32
}
type winBlend struct{ op, flags, alpha, format byte }
type notifyData struct {
	size                 uint32
	hwnd                 uintptr
	uid, flags, callback uint32
	icon                 uintptr
	tip                  [128]uint16
	state, stateMask     uint32
	info                 [256]uint16
	version              uint32
	title                [64]uint16
	infoFlags            uint32
	guid                 [16]byte
	balloon              uintptr
}

var wideTexts sync.Map // of string to *uint16

func wideText(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil { // a zero inside
		p = new(uint16)
	}
	kept, _ := wideTexts.LoadOrStore(s, p)
	return kept.(*uint16)
}

func wide(s string) uintptr { return uintptr(unsafe.Pointer(wideText(s))) }

type gameSearch struct {
	names  map[uint32]string
	result gameWindow
}

var searchCallback = syscall.NewCallback(func(hwnd uintptr, s *gameSearch) uintptr {
	if visible, _, _ := isWindowVisible.Call(hwnd); visible == 0 {
		return 1
	}
	var pid uint32
	windowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	path, known := s.names[pid]
	if !known {
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
			buffer := make([]uint16, 1024)
			n := uint32(len(buffer))
			if windows.QueryFullProcessImageName(h, 0, &buffer[0], &n) == nil {
				path = windows.UTF16ToString(buffer[:n])
			}
			windows.CloseHandle(h)
		}
		if path == "" { // a protected process still has a name in the list
			path = processName(pid)
		}
		s.names[pid] = path
	}
	if !strings.EqualFold(filepath.Base(path), "StarCitizen.exe") {
		return 1
	}
	s.result.path = path
	if iconic, _, _ := isIconic.Call(hwnd); iconic != 0 {
		return 1
	}
	var r winRect
	var corner winPoint
	getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	clientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&corner)))
	area := image.Rect(0, 0, int(r.right), int(r.bottom)).Add(image.Pt(int(corner.x), int(corner.y)))
	if area.Dx() < 800 || area.Dy() < 600 {
		return 1 // the launcher's splash or a helper window
	}
	s.result.area = area
	front, _, _ := getForegroundWindow.Call()
	s.result.active = front == hwnd
	return 0
})

func processName(pid uint32) string {
	list, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(list)
	var p windows.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = windows.Process32First(list, &p); err == nil; err = windows.Process32Next(list, &p) {
		if p.ProcessID == pid {
			return windows.UTF16ToString(p.ExeFile[:])
		}
	}
	return ""
}

func findGame() gameWindow {
	s := &gameSearch{names: map[uint32]string{}}
	enumWindows.Call(searchCallback, uintptr(unsafe.Pointer(s)))
	return s.result
}
