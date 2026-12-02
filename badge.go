package main

import (
	"math"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The unread count is read by the page script from the document title, which
// WhatsApp Web prefixes with "(n)", and shown twice: as a number on the taskbar
// button, and as a red dot on the tray icon, because a window closed to the
// tray has no taskbar button left to carry the number.

var (
	ole32                    = windows.NewLazySystemDLL("ole32.dll")
	gdi32                    = windows.NewLazySystemDLL("gdi32.dll")
	procCoCreateInstance     = ole32.NewProc("CoCreateInstance")
	procRegisterWindowMsg    = user32.NewProc("RegisterWindowMessageW")
	procCreateIconIndirect   = user32.NewProc("CreateIconIndirect")
	procDestroyIcon          = user32.NewProc("DestroyIcon")
	procDrawText             = user32.NewProc("DrawTextW")
	procCreateCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection     = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap         = gdi32.NewProc("CreateBitmap")
	procCreateFont           = gdi32.NewProc("CreateFontW")
	procSelectObject         = gdi32.NewProc("SelectObject")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procDeleteDC             = gdi32.NewProc("DeleteDC")
	procSetTextColor         = gdi32.NewProc("SetTextColor")
	procSetBkMode            = gdi32.NewProc("SetBkMode")
	procGdiFlush             = gdi32.NewProc("GdiFlush")
	clsidTaskbarList         = windows.GUID{Data1: 0x56fdf344, Data2: 0xfd6d, Data3: 0x11d0, Data4: [8]byte{0x95, 0x8a, 0x00, 0x60, 0x97, 0xc9, 0xa0, 0x90}}
	iidTaskbarList3          = windows.GUID{Data1: 0xea1afb91, Data2: 0x9e28, Data3: 0x4b86, Data4: [8]byte{0x90, 0xe9, 0x9e, 0x9f, 0x8a, 0x5e, 0xef, 0xaf}}
	taskbarButtonCreatedMsg  uintptr
	taskbar                  *taskbarList3
	unreadCount              int
	badgeIcon                uintptr
	trayIconRead, trayUnread uintptr
)

const (
	clsctxInprocServer = 0x1

	vtblHrInit         = 3
	vtblSetOverlayIcon = 18

	nifTipAndIcon = nifTip | nifIcon

	fwBold             = 700
	antialiasedQuality = 4
	transparentBk      = 1
	dtCenter           = 0x01
	dtVCenter          = 0x04
	dtSingleLine       = 0x20
	dtNoPrefix         = 0x800
	unreadIconResID    = 3
)

// taskbarList3 is the ITaskbarList3 COM object, reached through its vtable.
type taskbarList3 struct {
	vtbl *[21]uintptr
}

func (t *taskbarList3) call(index int, args ...uintptr) uintptr {
	all := append([]uintptr{uintptr(unsafe.Pointer(t))}, args...)
	r, _, _ := syscall.SyscallN(t.vtbl[index], all...)
	return r
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type rect struct {
	Left, Top, Right, Bottom int32
}

func setupBadge(hinstance uintptr) {
	taskbarButtonCreatedMsg, _, _ = procRegisterWindowMsg.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarButtonCreated"))))

	cx, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	cy, _, _ := procGetSystemMetrics.Call(smCySmIcon)
	trayIconRead = trayData.HIcon
	trayUnread, _, _ = procLoadImage.Call(hinstance, unreadIconResID, imageIcon, cx, cy, lrShared)

	// The first TaskbarButtonCreated may have gone by before the window
	// procedure was subclassed, so the taskbar object is created here too.
	taskbarButtonCreated(trayData.HWnd)
}

// taskbarButtonCreated runs whenever Explorer (re)creates the taskbar button:
// at startup, after the window comes back from the tray, and after Explorer
// restarts. Each time the overlay is gone and has to be set again.
func taskbarButtonCreated(hwnd uintptr) {
	if taskbar == nil {
		var obj *taskbarList3
		hr, _, _ := procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&clsidTaskbarList)), 0, clsctxInprocServer,
			uintptr(unsafe.Pointer(&iidTaskbarList3)), uintptr(unsafe.Pointer(&obj)),
		)
		if hr != 0 || obj == nil {
			return
		}
		if obj.call(vtblHrInit) != 0 {
			return
		}
		taskbar = obj
	}
	applyTaskbarOverlay(hwnd)
}

func applyTaskbarOverlay(hwnd uintptr) {
	if taskbar == nil {
		return
	}
	description := ""
	if unreadCount > 0 {
		description = strconv.Itoa(unreadCount) + " belum dibaca"
	}
	taskbar.call(vtblSetOverlayIcon, hwnd, badgeIcon, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(description))))
}

// setUnread is bound to the page. It runs on the UI thread.
func setUnread(count int) {
	if count < 0 {
		count = 0
	}
	if count == unreadCount {
		return
	}
	unreadCount = count

	old := badgeIcon
	badgeIcon = 0
	if count > 0 {
		badgeIcon = drawBadge(count)
	}
	applyTaskbarOverlay(trayData.HWnd)
	if old != 0 {
		procDestroyIcon.Call(old)
	}
	updateTrayUnread()
}

func updateTrayUnread() {
	if trayData.HWnd == 0 {
		return
	}
	tip := trayTooltipText
	trayData.HIcon = trayIconRead
	if unreadCount > 0 {
		tip += " (" + strconv.Itoa(unreadCount) + " belum dibaca)"
		if trayUnread != 0 {
			trayData.HIcon = trayUnread
		}
	}
	copyUTF16(trayData.SzTip[:], tip)
	data := trayData
	data.UFlags = nifTipAndIcon
	procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&data)))
}

// drawBadge paints a red disc with the count on it. GDI only draws the text,
// and it draws it white on black so its coverage can be read back as alpha;
// the disc itself is computed per pixel so its edge is anti-aliased.
func drawBadge(count int) uintptr {
	sizeRaw, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	size := int(sizeRaw)
	if size <= 0 {
		size = 16
	}
	text := strconv.Itoa(count)
	if count > 9 {
		text = "9+"
	}

	dc, _, _ := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return 0
	}
	defer procDeleteDC.Call(dc)

	header := bitmapInfoHeader{
		Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(size), Height: -int32(size),
		Planes: 1, BitCount: 32,
	}
	var bits unsafe.Pointer
	dib, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 || bits == nil {
		return 0
	}
	defer procDeleteObject.Call(dib)
	previous, _, _ := procSelectObject.Call(dc, dib)

	fontHeight := -int32(float64(size) * 0.72)
	if count > 9 {
		fontHeight = -int32(float64(size) * 0.6)
	}
	font, _, _ := procCreateFont.Call(
		uintptr(fontHeight), 0, 0, 0, fwBold, 0, 0, 0, 1, 0, 0, antialiasedQuality, 0,
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Segoe UI"))),
	)
	if font != 0 {
		procSelectObject.Call(dc, font)
		defer procDeleteObject.Call(font)
	}
	procSetTextColor.Call(dc, 0x00ffffff)
	procSetBkMode.Call(dc, transparentBk)
	bounds := rect{0, 0, int32(size), int32(size)}
	label := windows.StringToUTF16(text)
	procDrawText.Call(dc, uintptr(unsafe.Pointer(&label[0])), uintptr(len(label)-1),
		uintptr(unsafe.Pointer(&bounds)), dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
	procGdiFlush.Call()
	procSelectObject.Call(dc, previous)

	pixels := unsafe.Slice((*byte)(bits), size*size*4)
	const red, green, blue = 229, 57, 53
	radius := float64(size) / 2
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) + 0.5 - radius
			dy := float64(y) + 0.5 - radius
			disc := math.Max(0, math.Min(1, radius-math.Hypot(dx, dy)))
			i := (y*size + x) * 4
			ink := float64(pixels[i+2]) / 255
			mix := func(base float64) byte { return byte(base + (255-base)*ink + 0.5) }
			pixels[i+0] = mix(blue)
			pixels[i+1] = mix(green)
			pixels[i+2] = mix(red)
			pixels[i+3] = byte(disc*255 + 0.5)
		}
	}

	mask, _, _ := procCreateBitmap.Call(uintptr(size), uintptr(size), 1, 1, 0)
	if mask == 0 {
		return 0
	}
	defer procDeleteObject.Call(mask)
	info := iconInfo{FIcon: 1, HbmMask: mask, HbmColor: dib}
	icon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&info)))
	return icon
}
