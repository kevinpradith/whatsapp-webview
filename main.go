package main

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

var (
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	user32          = windows.NewLazySystemDLL("user32.dll")
	dwmapi          = windows.NewLazySystemDLL("dwmapi.dll")
	procCreateMutex = kernel32.NewProc("CreateMutexW")
	procFindWindow  = user32.NewProc("FindWindowW")
	procShowNormal  = user32.NewProc("ShowWindow")
	procDwmSetAttr  = dwmapi.NewProc("DwmSetWindowAttribute")
)

// The title, mutex, event and tray text carry the account profile, so a second
// account runs as its own window next to the first; see profile.go.
var (
	windowTitle = "WhatsApp Desktop" + profileSuffix()
	mutexName   = "WhatsAppDesktopSingleInstanceMutex" + profileTag()
	callName    = "WhatsAppDesktopComeForward" + profileTag()
)

const (
	appURL     = "https://web.whatsapp.com"
	runtimeURL = "https://developer.microsoft.com/microsoft-edge/webview2/"

	// DWM Window Attributes for Dark Theme
	DWMWA_USE_IMMERSIVE_DARK_MODE_BEFORE_20H1 = 19
	DWMWA_USE_IMMERSIVE_DARK_MODE             = 20
	DWMWA_CAPTION_COLOR                       = 35
	DWMWA_TEXT_COLOR                          = 36
)

func setDarkWindowFrame(hwnd uintptr) {
	darkMode := int32(1)
	// Try standard DWMWA_USE_IMMERSIVE_DARK_MODE (Win10 20H1+ & Win11)
	procDwmSetAttr.Call(
		hwnd,
		uintptr(DWMWA_USE_IMMERSIVE_DARK_MODE),
		uintptr(unsafe.Pointer(&darkMode)),
		unsafe.Sizeof(darkMode),
	)
	// Try older Win10 build
	procDwmSetAttr.Call(
		hwnd,
		uintptr(DWMWA_USE_IMMERSIVE_DARK_MODE_BEFORE_20H1),
		uintptr(unsafe.Pointer(&darkMode)),
		unsafe.Sizeof(darkMode),
	)

	// Set dark caption color (COLORREF: 0x00111B21 WhatsApp Dark Header: RGB 17, 27, 33)
	captionColor := uint32(0x00211B11) // 0x00BBGGRR
	procDwmSetAttr.Call(
		hwnd,
		uintptr(DWMWA_CAPTION_COLOR),
		uintptr(unsafe.Pointer(&captionColor)),
		unsafe.Sizeof(captionColor),
	)

	// Set white caption text (RGB 255, 255, 255)
	textColor := uint32(0x00FFFFFF)
	procDwmSetAttr.Call(
		hwnd,
		uintptr(DWMWA_TEXT_COLOR),
		uintptr(unsafe.Pointer(&textColor)),
		unsafe.Sizeof(textColor),
	)
}

// checkSingleInstance calls an already running copy forward, unless this
// launch is the one at sign in, which must never pop a window up.
func checkSingleInstance(quiet bool) (uintptr, bool) {
	namePtr, _ := syscall.UTF16PtrFromString(mutexName)
	handle, _, err := procCreateMutex.Call(0, 1, uintptr(unsafe.Pointer(namePtr)))
	if err == windows.ERROR_ALREADY_EXISTS {
		if !quiet {
			callForward()
		}
		return handle, false
	}
	return handle, true
}

// callEvent is set by a second start. It stays set until the running copy has a
// window to show, so a call is not lost while that copy is starting.
func callEvent() (windows.Handle, error) {
	return windows.CreateEvent(nil, 0, 0, windows.StringToUTF16Ptr(callName))
}

func callForward() {
	// Windows gives the foreground to the program that was started last. That is
	// this one, and it passes it on.
	procAllowSetFgWindow.Call(asfwAny)
	event, err := callEvent()
	if err == windows.ERROR_ALREADY_EXISTS {
		_ = windows.SetEvent(event)
		return
	}
	// Releases up to 1.4 do not listen, but their window can be shown from here.
	hwnd, _, _ := procFindWindow.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(windowTitle))))
	if hwnd != 0 {
		bringForward(hwnd)
	}
}

// answerCalls does for every second start what a click on the tray icon does.
func answerCalls(calls windows.Handle, hwnd uintptr) {
	for {
		if _, err := windows.WaitForSingleObject(calls, windows.INFINITE); err != nil {
			return
		}
		procPostMessage.Call(hwnd, wmTrayIcon, trayIconID, wmLButtonUp)
	}
}

func getUserDataDir() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = os.Getenv("APPDATA")
		if configDir == "" {
			configDir = "."
		}
	}
	dir := filepath.Join(configDir, "WhatsAppDesktopLight", "UserData")
	if profile != "" {
		dir = filepath.Join(configDir, "WhatsAppDesktopLight", "Profiles", profile, "UserData")
	}
	_ = os.MkdirAll(dir, 0755)
	return dir
}

// openExternal hands an address to the default browser.
func openExternal(address string) {
	_ = windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(address), nil, nil, swShowNormal)
}

// externalAddress returns what the default browser is to open for a link, or "" for
// one that is left to WebView2. Only web addresses go outside: a page decides what
// is passed here, and nothing it sends may become a local file or a custom protocol
// handler. A mail link needs no help, WebView2 starts the mail program by itself.
//
// Windows puts the address on the command line of the program that opens it,
// where a space, a quote or a backslash can end it and begin another argument.
// Those are not allowed in an address (RFC 3986, section 2) and are escaped,
// like everything else that is not.
func externalAddress(raw string) string {
	scheme, rest, _ := strings.Cut(raw, "://")
	scheme = strings.ToLower(scheme)
	if scheme != "http" && scheme != "https" || ours(raw) {
		return ""
	}
	address := strings.Builder{}
	address.WriteString(scheme + "://")
	for _, c := range []byte(rest) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~:/?#[]@!$&'()*+,;=%", c) >= 0 {
			address.WriteByte(c)
		} else {
			fmt.Fprintf(&address, "%%%02X", c)
		}
	}
	return address.String()
}

// ours reports whether an address is one of WhatsApp's own. Group invites, wa.me and
// the like open inside the app. An address that Go refuses to read, for example
// because it ends in "100%", is not, although a browser opens it.
func ours(address string) bool {
	page, err := url.Parse(address)
	if err != nil {
		return false
	}
	host := "." + strings.ToLower(page.Hostname())
	return host == ".wa.me" || strings.HasSuffix(host, ".whatsapp.com") || strings.HasSuffix(host, ".whatsapp.net")
}

// isWhatsAppWeb reports whether an address belongs to the page this window is for.
// No other page gets more here than in a browser, or an answer when it calls what
// is bound for this one.
func isWhatsAppWeb(address string) bool {
	page, err := url.Parse(address)
	return err == nil && page.Scheme+"://"+page.Host == appURL
}

// permission answers a page that asks for the camera or the like. WhatsApp Web
// needs some of it for calls and to paste, and gets that without a question. Any
// other page does not belong in the window, so there WebView2 asks the person or
// says no by itself.
func permission(origin string, kind edge.CoreWebView2PermissionKind) edge.CoreWebView2PermissionState {
	if isWhatsAppWeb(origin) {
		switch kind {
		case edge.CoreWebView2PermissionKindCamera, edge.CoreWebView2PermissionKindMicrophone,
			edge.CoreWebView2PermissionKindNotifications, edge.CoreWebView2PermissionKindClipboardRead:
			return edge.CoreWebView2PermissionStateAllow
		}
	}
	return edge.CoreWebView2PermissionStateDefault
}

// Windows 11 keeps the do not disturb state in the cloud store, not in
// SHQueryUserNotificationState, which keeps answering QUNS_ACCEPTS_NOTIFICATIONS
// while do not disturb is on. The active profile sits as UTF-16 text inside a
// binary value: Unrestricted while notifications may arrive, PriorityOnly or
// AlarmsOnly while the machine wants quiet. The entry carries a store id prefix
// that differs per machine, so the entries are enumerated rather than named.
const (
	quietHoursStore = `SOFTWARE\Microsoft\Windows\CurrentVersion\CloudStore\Store\DefaultAccount\Current`
	quietHoursEntry = "windows.data.donotdisturb.quiethourssettings"
)

// notificationsAllowed reports whether Windows currently wants to be disturbed.
// Anything unreadable counts as yes, so a notification is never lost to a
// registry layout that moved.
func notificationsAllowed() bool {
	var store windows.Handle
	if windows.RegOpenKeyEx(windows.HKEY_CURRENT_USER, windows.StringToUTF16Ptr(quietHoursStore), 0, windows.KEY_READ, &store) != nil {
		return true
	}
	defer windows.RegCloseKey(store)

	for index := uint32(0); ; index++ {
		name := make([]uint16, 256)
		size := uint32(len(name))
		if windows.RegEnumKeyEx(store, index, &name[0], &size, nil, nil, nil, nil) != nil {
			return true
		}
		entry := windows.UTF16ToString(name[:size])
		if !strings.HasSuffix(entry, quietHoursEntry) {
			continue
		}
		text := string(bytes.ReplaceAll(quietHoursData(entry), []byte{0}, nil))
		if !strings.Contains(text, "QuietHoursProfile.") {
			continue
		}
		return strings.Contains(text, "QuietHoursProfile.Unrestricted")
	}
}

// quietHoursData reads the profile blob out of one cloud store entry. The store
// nests a subkey of the bare entry name under the prefixed one.
func quietHoursData(entry string) []byte {
	var key windows.Handle
	path := quietHoursStore + `\` + entry + `\` + quietHoursEntry
	if windows.RegOpenKeyEx(windows.HKEY_CURRENT_USER, windows.StringToUTF16Ptr(path), 0, windows.KEY_QUERY_VALUE, &key) != nil {
		return nil
	}
	defer windows.RegCloseKey(key)

	buf := make([]byte, 512)
	size := uint32(len(buf))
	if windows.RegQueryValueEx(key, windows.StringToUTF16Ptr("Data"), nil, nil, &buf[0], &size) != nil {
		return nil
	}
	return buf[:size]
}

// explainMissingRuntime says why there is no window. Nobody sees what a program
// without a console prints.
func explainMissingRuntime() {
	_, _ = windows.MessageBox(0, windows.StringToUTF16Ptr("WhatsApp tidak bisa dibuka karena Microsoft Edge WebView2 Runtime tidak ada atau tidak mau jalan.\n\nPasang dari "+runtimeURL+" lalu coba lagi."), windows.StringToUTF16Ptr(windowTitle), windows.MB_OK|windows.MB_ICONERROR)
}

func main() {
	inTray := startInTray()
	_, isSingle := checkSingleInstance(inTray)
	if !isSingle {
		os.Exit(0)
	}
	calls, _ := callEvent()
	userDataDir := getUserDataDir()
	placementFile = placementPath(userDataDir)
	// Releases up to 1.3 wrote the toast icon here; nothing reads it anymore.
	_ = os.Remove(filepath.Join(filepath.Dir(userDataDir), "icon.ico"))
	refreshAutostart()

	opts := webview2.WebViewOptions{
		Window:    nil,
		Debug:     false,
		DataPath:  userDataDir,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  windowTitle,
			IconId: 2,
			Center: true,
			// Shown below, once it is dark, has its size and place, and a page.
			StartHidden: true,
		},
	}

	w := webview2.NewWithOptions(opts)
	if w == nil {
		explainMissingRuntime()
		os.Exit(1)
	}
	defer w.Destroy()

	hwnd := uintptr(w.Window())
	setDarkWindowFrame(hwnd)

	// Closing the window sends it to the tray instead of quitting.
	setupTray(w, hwnd)
	trayChromium.PermissionCallback = permission
	trayChromium.MayCall = isWhatsAppWeb

	// A link to another site belongs in the default browser, not in this window and
	// not in a bare one of WebView2. Without WhatsApp in the window somebody has to
	// sign in to their network first, and that has to go on in here.
	trayChromium.HandleLinks(func(link edge.Link) bool {
		address := externalAddress(link.Address)
		if address == "" || !ours(link.Page) {
			return false
		}
		if !link.Popup {
			// WebView2 waits for the answer, so nothing opens before it has one.
			w.Dispatch(func() { openExternal(address) })
		}
		return true
	})

	// Somebody who clicked in a document has the keyboard in there, where no script
	// runs. The page knows whether this is the case.
	trayChromium.AcceleratorKeyCallback = func(key uint) bool {
		if key == windows.VK_ESCAPE {
			w.Eval("window.__waEscape && window.__waEscape()")
		}
		return false
	}

	restorePlacement(hwnd, !inTray)
	if inTray {
		hideToTray(hwnd)
	} else {
		procShowNormal.Call(hwnd, swShow)
	}
	go answerCalls(calls, hwnd)

	// Bound functions run on the UI thread, which the tray and taskbar calls
	// below rely on.
	_ = w.Bind("waNotify", showNotification)
	_ = w.Bind("waNotificationsAllowed", notificationsAllowed)
	_ = w.Bind("waSetUnread", setUnread)

	// Evaluate a document library on demand. Host evaluated scripts are not
	// subject to the page Content Security Policy, unlike a page side eval.
	_ = w.Bind("waLoadLibrary", func(name string) {
		source := documentLibrary(name)
		if source == "" {
			return
		}
		w.Dispatch(func() { w.Eval(source) })
	})

	w.Init(injectedScript)
	w.Navigate(appURL)
	w.Run()
}
