package main

import (
	"unicode/utf16"
	"unsafe"
)

// Notifications are raised through the tray icon rather than through a
// PowerShell toast script. Windows 10 and 11 render a tray balloon as a regular
// toast, it honours do not disturb by itself, and a click on it comes back to
// the window procedure, so no process is spawned and no file is written per
// message.

const (
	nimModify = 1

	nifInfo = 0x10

	niifUser             = 0x04
	niifNoSound          = 0x10
	niifLargeIcon        = 0x20
	niifRespectQuietTime = 0x80

	ninBalloonUserClick = 0x0400 + 5 // NIN_BALLOONUSERCLICK

	smCxIcon = 11
	smCyIcon = 12
)

var balloonIcon uintptr

// copyUTF16 fills a fixed NOTIFYICONDATA text field, cutting the text short
// rather than overrunning it, and never in the middle of a surrogate pair.
func copyUTF16(dst []uint16, text string) {
	src := utf16.Encode([]rune(text))
	if len(src) > len(dst)-1 {
		src = src[:len(dst)-1]
		if n := len(src); n > 0 && utf16.IsSurrogate(rune(src[n-1])) && src[n-1] < 0xdc00 {
			src = src[:n-1]
		}
	}
	n := copy(dst, src)
	dst[n] = 0
}

// showNotification raises one message notification. It runs on the UI thread,
// which is where go-webview2 calls bound functions.
func showNotification(title, body string) {
	if trayData.HWnd == 0 {
		return
	}
	if body == "" {
		// The shell drops a balloon whose text is empty.
		body = " "
	}

	data := trayData
	data.UFlags = nifInfo
	data.DwInfoFlags = niifRespectQuietTime
	if balloonIcon != 0 {
		data.DwInfoFlags |= niifUser | niifLargeIcon
		data.HBalloonIcon = balloonIcon
	}
	if !notificationsAllowed() {
		data.DwInfoFlags |= niifNoSound
	}
	copyUTF16(data.SzInfoTitle[:], title)
	copyUTF16(data.SzInfo[:], body)
	procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&data)))
}

// notificationClicked brings the window back and hands the click to the page,
// where WhatsApp Web opens the chat the notification was about.
func notificationClicked(hwnd uintptr) {
	restoreFromTray(hwnd)
	if mainView != nil {
		mainView.Eval("window.__waNotificationClick && window.__waNotificationClick()")
	}
}

func loadBalloonIcon(hinstance uintptr) {
	cx, _, _ := procGetSystemMetrics.Call(smCxIcon)
	cy, _, _ := procGetSystemMetrics.Call(smCyIcon)
	balloonIcon, _, _ = procLoadImage.Call(hinstance, appIconResID, imageIcon, cx, cy, lrShared)
}
