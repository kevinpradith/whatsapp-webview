package main

import (
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

var (
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	procShellNotifyIcon  = shell32.NewProc("Shell_NotifyIconW")
	procSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProc   = user32.NewProc("CallWindowProcW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenu       = user32.NewProc("AppendMenuW")
	procTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	procDestroyMenu      = user32.NewProc("DestroyMenu")
	procCheckMenuItem    = user32.NewProc("CheckMenuItem")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procLoadImage        = user32.NewProc("LoadImageW")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procGetModuleHandle  = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmSize        = 0x0005
	wmClose       = 0x0010
	wmEndSession  = 0x0016
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmTrayIcon    = 0x0400 + 1 // WM_USER + 1
	sizeRestored  = 0
	sizeMinimized = 1
	sizeMaximized = 2

	swHide    = 0
	swShow    = 5
	swRestore = 9

	nimAdd    = 0
	nimDelete = 2

	nifMessage = 0x01
	nifIcon    = 0x02
	nifTip     = 0x04

	imageIcon    = 1
	lrShared     = 0x8000
	smCxSmIcon   = 49
	smCySmIcon   = 50
	trayIconID   = 1
	appIconResID = 2

	mfString        = 0x0000
	mfSeparator     = 0x0800
	tpmRightButton  = 0x0002
	tpmReturnCmd    = 0x0100
	tpmBottomAlign  = 0x0020
	mfChecked       = 0x0008
	mfUnchecked     = 0x0000
	menuIDOpen      = 1
	menuIDQuit      = 2
	menuIDAutostart = 3
	menuIDAccount   = 4
	menuIDNumber    = 5
)

var trayTooltipText = "WhatsApp Desktop" + profileSuffix()

// notifyIconData mirrors NOTIFYICONDATAW. Only the message, icon and tooltip
// fields are used; the rest exists so cbSize matches what the shell expects.
type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     uintptr
}

type point struct {
	X, Y int32
}

// gwlpWndProc is GWLP_WNDPROC. It is a var because a negative constant cannot
// be converted to uintptr.
var gwlpWndProc = int32(-4)

var (
	trayData       notifyIconData
	trayMenu       uintptr
	prevWndProc    uintptr
	trayWndProcPtr uintptr
	trayChromium   *edge.Chromium
	webview19      *edge.ICoreWebView2_19
	mainView       webview2.WebView
	// taskbarCreatedMsg arrives when Explorer restarts, which drops every
	// tray icon; the icon has to be added again or the app becomes unreachable.
	taskbarCreatedMsg uintptr
)

// setMemoryUsageTargetLevel asks the WebView2 runtime to drop caches while the
// window is in the tray. Unlike TrySuspend it does not pause script timers, so
// the WhatsApp Web websocket keeps delivering messages and notifications.
// The call is a no-op on runtimes older than 1.0.1722.45.
func setMemoryUsageTargetLevel(level edge.COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL) {
	if webview19 == nil {
		if trayChromium == nil {
			return
		}
		webview19 = trayChromium.GetICoreWebView2_19()
		if webview19 == nil {
			return
		}
	}
	webview19.PutMemoryUsageTargetLevel(level)
}

func hideToTray(hwnd uintptr) {
	savePlacement(hwnd)
	procShowNormal.Call(hwnd, swHide)
	setMemoryUsageTargetLevel(edge.COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL_LOW)
}

func restoreFromTray(hwnd uintptr) {
	setMemoryUsageTargetLevel(edge.COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL_NORMAL)
	bringForward(hwnd)
}

func quitFromTray(hwnd uintptr) {
	savePlacement(hwnd)
	procShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&trayData)))
	if trayMenu != 0 {
		procDestroyMenu.Call(trayMenu)
		trayMenu = 0
	}
	procDestroyWindow.Call(hwnd)
}

func showTrayMenu(hwnd uintptr) {
	check := uintptr(mfUnchecked)
	if autostartEnabled() {
		check = mfChecked
	}
	procCheckMenuItem.Call(trayMenu, menuIDAutostart, check)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Required by TrackPopupMenu, otherwise the menu never dismisses.
	procSetFgWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(
		trayMenu,
		tpmRightButton|tpmReturnCmd|tpmBottomAlign,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		hwnd,
		0,
	)
	switch cmd {
	case menuIDOpen:
		restoreFromTray(hwnd)
	case menuIDAutostart:
		setAutostart(!autostartEnabled())
	case menuIDAccount:
		openOtherAccount()
	case menuIDNumber:
		restoreFromTray(hwnd)
		if mainView != nil {
			mainView.Eval("window.__waChatToNumber && window.__waChatToNumber()")
		}
	case menuIDQuit:
		quitFromTray(hwnd)
	}
}

// trayWndProc subclasses the window created by go-webview2 so closing hides to
// the tray instead of quitting.
func trayWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmClose:
		hideToTray(hwnd)
		return 0
	case wmEndSession:
		// Windows ends the program after this message, without closing the window.
		if wp != 0 {
			savePlacement(hwnd)
		}
	case wmSize:
		// A minimize stays a minimize: the taskbar button has to remain, so
		// only the memory target follows the window state. Hiding is what the
		// close button and the tray menu are for.
		switch wp {
		case sizeMinimized:
			setMemoryUsageTargetLevel(edge.COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL_LOW)
		case sizeRestored, sizeMaximized:
			setMemoryUsageTargetLevel(edge.COREWEBVIEW2_MEMORY_USAGE_TARGET_LEVEL_NORMAL)
		}
	case wmTrayIcon:
		switch lp & 0xffff {
		case wmLButtonUp:
			restoreFromTray(hwnd)
		case wmRButtonUp:
			showTrayMenu(hwnd)
		case ninBalloonUserClick:
			notificationClicked(hwnd)
		}
		return 0
	}
	if msg != 0 && msg == taskbarCreatedMsg {
		procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&trayData)))
	}
	if msg != 0 && msg == taskbarButtonCreatedMsg {
		taskbarButtonCreated(hwnd)
	}
	r, _, _ := procCallWindowProc.Call(prevWndProc, hwnd, msg, wp, lp)
	return r
}

func setupTray(w webview2.WebView, hwnd uintptr) {
	if provider, ok := w.(interface {
		Chromium() *edge.Chromium
	}); ok {
		trayChromium = provider.Chromium()
	}

	hinstance, _, _ := procGetModuleHandle.Call(0)
	cx, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	cy, _, _ := procGetSystemMetrics.Call(smCySmIcon)
	icon, _, _ := procLoadImage.Call(hinstance, appIconResID, imageIcon, cx, cy, lrShared)

	mainView = w
	loadBalloonIcon(hinstance)
	taskbarCreatedMsg, _, _ = procRegisterWindowMsg.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))

	trayData = notifyIconData{
		CbSize:           uint32(unsafe.Sizeof(notifyIconData{})),
		HWnd:             hwnd,
		UID:              trayIconID,
		UFlags:           nifMessage | nifIcon | nifTip,
		UCallbackMessage: wmTrayIcon,
		HIcon:            icon,
	}
	tip, _ := syscall.UTF16FromString(trayTooltipText)
	copy(trayData.SzTip[:], tip)
	procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&trayData)))
	setupBadge(hinstance)

	trayMenu, _, _ = procCreatePopupMenu.Call()
	openText, _ := syscall.UTF16PtrFromString("Buka WhatsApp")
	autostartText, _ := syscall.UTF16PtrFromString("Jalankan saat Windows mulai")
	quitText, _ := syscall.UTF16PtrFromString("Keluar")
	numberText, _ := syscall.UTF16PtrFromString("Chat ke nomor...")
	procAppendMenu.Call(trayMenu, mfString, menuIDOpen, uintptr(unsafe.Pointer(openText)))
	procAppendMenu.Call(trayMenu, mfString, menuIDNumber, uintptr(unsafe.Pointer(numberText)))
	accountText, _ := syscall.UTF16PtrFromString(otherAccountLabel())
	procAppendMenu.Call(trayMenu, mfString, menuIDAutostart, uintptr(unsafe.Pointer(autostartText)))
	procAppendMenu.Call(trayMenu, mfString, menuIDAccount, uintptr(unsafe.Pointer(accountText)))
	procAppendMenu.Call(trayMenu, mfSeparator, 0, 0)
	procAppendMenu.Call(trayMenu, mfString, menuIDQuit, uintptr(unsafe.Pointer(quitText)))

	trayWndProcPtr = windows.NewCallback(trayWndProc)
	prevWndProc, _, _ = procSetWindowLongPtr.Call(hwnd, uintptr(gwlpWndProc), trayWndProcPtr)
}
