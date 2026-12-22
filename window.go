package main

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi32               = windows.NewLazySystemDLL("advapi32.dll")
	procRegSetValueEx      = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValue     = advapi32.NewProc("RegDeleteValueW")
	procGetWindowPlacement = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement = user32.NewProc("SetWindowPlacement")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procIsIconic           = user32.NewProc("IsIconic")
	procSetFgWindow        = user32.NewProc("SetForegroundWindow")
	procAllowSetFgWindow   = user32.NewProc("AllowSetForegroundWindow")
	procPostMessage        = user32.NewProc("PostMessageW")
)

const (
	asfwAny = ^uintptr(0)

	swShowNormal    = 1
	swShowMinimized = 2
	swShowMaximized = 3

	wpfRestoreToMaximized = 2

	runKey   = `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`
	trayFlag = "--tray"
	regSz    = 1
)

// Each account profile has its own sign in entry.
var runValueName = "WhatsAppDesktopLight" + profileTag()

// windowPlacement mirrors WINDOWPLACEMENT.
type windowPlacement struct {
	Length         uint32
	Flags          uint32
	ShowCmd        uint32
	MinPosition    point
	MaxPosition    point
	NormalPosition rect
}

var placementFile string

// ----------------------------------------------------------- window placement

// The window size, position and maximized state are kept next to the profile,
// so the window comes back where it was left instead of centred at 1100x750.

func savePlacement(hwnd uintptr) {
	if placementFile == "" {
		return
	}
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	if visible == 0 {
		// A hidden window reports a placement that no longer means anything;
		// the one saved when it was hidden is still current.
		return
	}
	wp := windowPlacement{Length: uint32(unsafe.Sizeof(windowPlacement{}))}
	if ok, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp))); ok == 0 {
		return
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&wp)), unsafe.Sizeof(wp))
	_ = os.WriteFile(placementFile, raw, 0644)
}

// restorePlacement puts the window back where it was, hidden when the app
// starts in the tray.
func restorePlacement(hwnd uintptr, show bool) {
	raw, err := os.ReadFile(placementFile)
	var wp windowPlacement
	if err != nil || len(raw) != int(unsafe.Sizeof(wp)) {
		return
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&wp)), unsafe.Sizeof(wp)), raw)
	if wp.Length != uint32(unsafe.Sizeof(wp)) {
		return
	}
	switch {
	case wp.ShowCmd == swShowMinimized && wp.Flags&wpfRestoreToMaximized != 0:
		wp.ShowCmd = swShowMaximized
	case wp.ShowCmd == swShowMinimized || wp.ShowCmd == 0:
		wp.ShowCmd = swShowNormal
	}
	if !show {
		openMaximized = wp.ShowCmd == swShowMaximized
		wp.ShowCmd = swHide
	}
	// Windows moves a placement that would land entirely off screen, which
	// covers a monitor that has since been unplugged.
	procSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
}

// openMaximized is set when the window was left maximized and starts hidden: a hidden
// window cannot be maximized, so that waits until it is shown.
var openMaximized bool

// bringForward makes the window the active one, whether it was hidden in the tray,
// minimized or behind another. Only a minimized window is restored: the same call
// would make a maximized one small.
func bringForward(hwnd uintptr) {
	how := swShow
	if minimized, _, _ := procIsIconic.Call(hwnd); minimized != 0 {
		how = swRestore
	} else if openMaximized {
		how = swShowMaximized
	}
	openMaximized = false
	procShowNormal.Call(hwnd, uintptr(how))
	procSetFgWindow.Call(hwnd)
}

// ------------------------------------------------------------------ autostart

func executablePath() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	return path
}

func runCommand() string {
	return `"` + executablePath() + `" ` + trayFlag + profileArg()
}

func autostartEnabled() bool {
	var key windows.Handle
	if windows.RegOpenKeyEx(windows.HKEY_CURRENT_USER, windows.StringToUTF16Ptr(runKey), 0, windows.KEY_QUERY_VALUE, &key) != nil {
		return false
	}
	defer windows.RegCloseKey(key)
	var size uint32
	return windows.RegQueryValueEx(key, windows.StringToUTF16Ptr(runValueName), nil, nil, nil, &size) == nil
}

// setAutostart registers the app to start, hidden in the tray, at sign in.
func setAutostart(enabled bool) bool {
	var key windows.Handle
	if windows.RegOpenKeyEx(windows.HKEY_CURRENT_USER, windows.StringToUTF16Ptr(runKey), 0, windows.KEY_SET_VALUE, &key) != nil {
		return false
	}
	defer windows.RegCloseKey(key)
	name := windows.StringToUTF16Ptr(runValueName)
	if !enabled {
		r, _, _ := procRegDeleteValue.Call(uintptr(key), uintptr(unsafe.Pointer(name)))
		return r == 0 || r == uintptr(windows.ERROR_FILE_NOT_FOUND)
	}
	path := executablePath()
	if path == "" {
		return false
	}
	data := windows.StringToUTF16(runCommand())
	r, _, _ := procRegSetValueEx.Call(uintptr(key), uintptr(unsafe.Pointer(name)), 0, regSz,
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	return r == 0
}

// refreshAutostart keeps the sign in entry pointing at this executable when it
// has been moved since the entry was written.
func refreshAutostart() {
	if autostartEnabled() {
		setAutostart(true)
	}
}

func startInTray() bool {
	for _, arg := range os.Args[1:] {
		if strings.EqualFold(arg, trayFlag) {
			return true
		}
	}
	return false
}

func placementPath(userDataDir string) string {
	return filepath.Join(filepath.Dir(userDataDir), "window.bin")
}
