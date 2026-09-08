package main

import (
	"bytes"
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-toast/toast"
	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

// iconFile is the same icon the executable carries as a Windows resource.
// Toast notifications can only reference an icon by path, so it is written
// next to the profile at startup and the executable stays a single file.
//
//go:embed icon.ico
var iconFile []byte

var (
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	user32          = windows.NewLazySystemDLL("user32.dll")
	dwmapi          = windows.NewLazySystemDLL("dwmapi.dll")
	procCreateMutex = kernel32.NewProc("CreateMutexW")
	procFindWindow  = user32.NewProc("FindWindowW")
	procSetFgWindow = user32.NewProc("SetForegroundWindow")
	procShowNormal  = user32.NewProc("ShowWindow")
	procDwmSetAttr  = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	windowTitle = "WhatsApp Desktop"
	appURL      = "https://web.whatsapp.com"
	mutexName   = "WhatsAppDesktopSingleInstanceMutex"
	userAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36"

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

func checkSingleInstance() (uintptr, bool) {
	namePtr, _ := syscall.UTF16PtrFromString(mutexName)
	handle, _, err := procCreateMutex.Call(0, 1, uintptr(unsafe.Pointer(namePtr)))
	if err == windows.ERROR_ALREADY_EXISTS {
		titlePtr, _ := syscall.UTF16PtrFromString(windowTitle)
		hwnd, _, _ := procFindWindow.Call(0, uintptr(unsafe.Pointer(titlePtr)))
		if hwnd != 0 {
			// The running instance may be hidden in the tray, so unhide first.
			procShowNormal.Call(hwnd, swShow)
			procShowNormal.Call(hwnd, swRestore)
			procSetFgWindow.Call(hwnd)
		}
		return handle, false
	}
	return handle, true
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
	_ = os.MkdirAll(dir, 0755)
	return dir
}

// notificationIconPath materializes the embedded icon and returns its path.
// An empty result is fine: toasts then fall back to the default icon.
func notificationIconPath(userDataDir string) string {
	path := filepath.Join(filepath.Dir(userDataDir), "icon.ico")
	if err := os.WriteFile(path, iconFile, 0644); err != nil {
		return ""
	}
	return path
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

func showNativeNotification(title, message, iconPath string) {
	notification := toast.Notification{
		AppID:   "WhatsApp Desktop",
		Title:   title,
		Message: message,
		Icon:    iconPath,
	}
	if !notificationsAllowed() {
		notification.Audio = toast.Silent
	}
	_ = notification.Push()
}

func main() {
	_, isSingle := checkSingleInstance()
	if !isSingle {
		os.Exit(0)
	}
	userDataDir := getUserDataDir()
	iconFullPath := notificationIconPath(userDataDir)

	opts := webview2.WebViewOptions{
		Window:    nil,
		Debug:     false,
		DataPath:  userDataDir,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  windowTitle,
			Width:  1100,
			Height: 750,
			IconId: 2,
			Center: true,
		},
	}

	w := webview2.NewWithOptions(opts)
	if w == nil {
		log.Fatalln("Gagal inisialisasi WebView2")
	}
	defer w.Destroy()

	hwnd := uintptr(w.Window())
	setDarkWindowFrame(hwnd)

	w.SetTitle(windowTitle)
	w.SetSize(1100, 750, webview2.HintNone)

	// Closing or minimizing the window sends it to the tray instead of quitting.
	setupTray(w, hwnd)

	// Bind native notification bridge
	_ = w.Bind("sendNativeNotification", func(title, body string) {
		go showNativeNotification(title, body, iconFullPath)
	})

	_ = w.Bind("waNotificationsAllowed", notificationsAllowed)

	// Evaluate a document library on demand. Host evaluated scripts are not
	// subject to the page Content Security Policy, unlike a page side eval.
	_ = w.Bind("waLoadLibrary", func(name string) {
		source := documentLibrary(name)
		if source == "" {
			return
		}
		w.Dispatch(func() { w.Eval(source) })
	})

	// Inject JS: User-Agent spoofing + Notification API polyfill connecting to Go native Toast
	initScript := `
		// UserAgent override
		Object.defineProperty(navigator, 'userAgent', {
			get: () => '` + userAgent + `'
		});
		Object.defineProperty(navigator, 'appVersion', {
			get: () => '` + userAgent + `'
		});

		// Native Notification Polyfill for Windows Desktop Toast
		(function() {
			window.Notification = function(title, options) {
				options = options || {};
				var body = options.body || '';
				if (window.sendNativeNotification) {
					window.sendNativeNotification(title, body);
				}
				this.title = title;
				this.onclick = null;
				this.onclose = null;
				this.onerror = null;
				this.onshow = null;
			};
			window.Notification.permission = 'granted';
			window.Notification.requestPermission = function(callback) {
				var p = Promise.resolve('granted');
				if (typeof callback === 'function') {
					callback('granted');
				}
				return p;
			};
		})();
	`

	w.Init(initScript)
	w.Init(injectedScript)
	w.Navigate(appURL)
	w.Run()
}
