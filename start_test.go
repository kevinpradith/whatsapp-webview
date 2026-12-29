package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// These tests start the program and watch which windows a person would see.
// They need a desktop and a build, so they only run when WHATSAPP_EXE names
// one, as it does in CI.

var (
	procGetWindowRect   = user32.NewProc("GetWindowRect")
	procFindWindowEx    = user32.NewProc("FindWindowExW")
	procGetDlgItemText  = user32.NewProc("GetDlgItemTextW")
	procShowWindowAsync = user32.NewProc("ShowWindowAsync")
	procIsZoomed        = user32.NewProc("IsZoomed")
	procSetCursorPos    = user32.NewProc("SetCursorPos")
	procMouseEvent      = user32.NewProc("mouse_event")
	procKeybdEvent      = user32.NewProc("keybd_event")

	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
)

const (
	testProfile = "test"
	testTitle   = "WhatsApp Desktop (" + testProfile + ")"

	swMinimize = 6
)

// run starts the program with an empty profile folder of its own.
func run(t *testing.T, folder string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Getenv("WHATSAPP_EXE"), append(args, profileFlag+"="+testProfile)...)
	cmd.Env = append(os.Environ(), "APPDATA="+folder)
	start(t, cmd)
	return cmd
}

// start starts a program that ends with the test.
func start(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
}

// profileFolder is where a run keeps its data.
func profileFolder(t *testing.T) string {
	t.Helper()
	if os.Getenv("WHATSAPP_EXE") == "" {
		t.Skip("WHATSAPP_EXE does not name a build")
	}
	return browserFolder(t)
}

// browserFolder is an empty folder for the data of Edge or WebView2. Both hold on
// to files in it for a moment after they are gone, so nothing insists on removing
// it.
func browserFolder(t *testing.T) string {
	t.Helper()
	folder, err := os.MkdirTemp("", "whatsapp-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	return folder
}

var (
	owner      uint32
	seen       []rect
	eachWindow = windows.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var process uint32
		_, _ = windows.GetWindowThreadProcessId(hwnd, &process)
		if process == owner && windows.IsWindowVisible(hwnd) {
			var at rect
			procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&at)))
			seen = append(seen, at)
		}
		return 1
	})
)

// visible returns where the windows of the program are that can be seen.
func visible(cmd *exec.Cmd) []rect {
	owner, seen = uint32(cmd.Process.Pid), nil
	_ = windows.EnumWindows(eachWindow, nil)
	return seen
}

// find returns the window of a class with the title of the program, or 0.
func find(class string) uintptr {
	hwnd, _, _ := procFindWindow.Call(
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(class))),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(testTitle))),
	)
	return hwnd
}

// hasPage reports whether WebView2 has put its page into the window.
func hasPage() bool {
	hwnd := find("webview")
	if hwnd == 0 {
		return false
	}
	page, _, _ := procFindWindowEx.Call(hwnd, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Chrome_WidgetWin_0"))), 0)
	return page != 0
}

// within looks again and again until something is true, or gives up.
func within(t *testing.T, limit time.Duration, what string, isTrue func() bool) {
	t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if isTrue() {
			return
		}
	}
	t.Fatalf("not within %v: %s", limit, what)
}

func TestStartInTrayShowsNoWindow(t *testing.T) {
	folder := profileFolder(t)
	cmd := run(t, folder, trayFlag)
	hidden := func() {
		t.Helper()
		if at := visible(cmd); len(at) != 0 {
			t.Fatalf("a window is visible at %v", at)
		}
	}
	within(t, time.Minute, "a page in the window", func() bool {
		hidden()
		return hasPage()
	})
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		hidden()
	}

	// The first start on a machine can still be busy by now. It answers when it
	// is done.
	run(t, folder)
	within(t, time.Minute, "a window after the program is started again", func() bool {
		return len(visible(cmd)) == 1
	})
}

// At sign in the program needs a while. Somebody who starts it in the meantime
// wants to see it, also when it has no window yet.
func TestSecondStartWhileStarting(t *testing.T) {
	folder := profileFolder(t)
	cmd := run(t, folder, trayFlag)
	within(t, time.Minute, "a first copy", func() bool {
		mutex, err := windows.OpenMutex(windows.SYNCHRONIZE, false, windows.StringToUTF16Ptr(mutexName+"-"+testProfile))
		if err != nil {
			return false
		}
		_ = windows.CloseHandle(mutex)
		return true
	})
	run(t, folder)
	within(t, time.Minute, "a page in the window", hasPage)
	time.Sleep(3 * time.Second)
	if at := visible(cmd); len(at) != 1 {
		t.Errorf("visible: %v", at)
	}
}

var left = rect{60, 40, 860, 640}

// dataFolder is where the program keeps the data of the test profile.
func dataFolder(folder string) string {
	return filepath.Join(folder, "WhatsAppDesktopLight", "Profiles", testProfile, "UserData")
}

// leave writes down where an earlier run left its window.
func leave(t *testing.T, folder string, showCmd uint32) {
	t.Helper()
	placement := windowPlacement{ShowCmd: showCmd, NormalPosition: left}
	placement.Length = uint32(unsafe.Sizeof(placement))
	file := placementPath(dataFolder(folder))
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, unsafe.Slice((*byte)(unsafe.Pointer(&placement)), unsafe.Sizeof(placement)), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestWindowOpensWhereItWasLeft(t *testing.T) {
	folder := profileFolder(t)
	leave(t, folder, swShowNormal)
	cmd := run(t, folder)
	within(t, time.Minute, "a window", func() bool { return len(visible(cmd)) != 0 })
	if !hasPage() {
		t.Error("the window is visible before there is a page in it")
	}
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if at := visible(cmd); len(at) != 1 || at[0] != left {
			t.Fatalf("the window is at %v, not at %v", at, left)
		}
	}
}

func TestFirstPlace(t *testing.T) {
	for _, screen := range []struct {
		name     string
		area     rect
		dpi      int32
		expected rect
	}{
		{"1080p at 100 %", rect{0, 0, 1920, 1040}, 96, rect{410, 145, 1510, 895}},
		{"4K at 200 %", rect{0, 0, 3840, 2080}, 192, rect{820, 290, 3020, 1790}},
		{"a laptop at 150 %", rect{0, 0, 1920, 1008}, 144, rect{135, 0, 1785, 1008}},
		{"too small for it", rect{0, 0, 1024, 728}, 96, rect{0, 0, 1024, 728}},
		{"the taskbar on the left", rect{60, 0, 1920, 1080}, 96, rect{440, 165, 1540, 915}},
	} {
		if at := firstPlace(screen.area, screen.dpi); at != screen.expected {
			t.Errorf("%s: %v, not %v", screen.name, at, screen.expected)
		}
	}
}

func TestFirstWindowIsOnTheScreen(t *testing.T) {
	cmd := run(t, profileFolder(t))
	within(t, time.Minute, "a window", func() bool { return len(visible(cmd)) != 0 })
	var area rect
	procSystemParameters.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&area)), 0)
	at := visible(cmd)[0]
	t.Logf("%v in %v", at, area)
	if at.Left < area.Left || at.Top < area.Top || at.Right > area.Right || at.Bottom > area.Bottom {
		t.Errorf("the window is at %v and the screen ends at %v", at, area)
	}
}

// Windows shuts down with the window open, or the shutdown is called off.
func TestPlaceIsKeptAtShutdown(t *testing.T) {
	folder := profileFolder(t)
	cmd := run(t, folder)
	within(t, time.Minute, "a window", func() bool { return len(visible(cmd)) != 0 })
	hwnd := find("webview")
	procSetWindowPos.Call(hwnd, 0, uintptr(left.Left), uintptr(left.Top),
		uintptr(left.Right-left.Left), uintptr(left.Bottom-left.Top), swpNoZOrder|swpNoActivate)

	placementFile = placementPath(dataFolder(folder))
	t.Cleanup(func() { placementFile = "" })
	procPostMessage.Call(hwnd, wmEndSession, 0, 0)
	time.Sleep(time.Second)
	if at, ok := savedPlacement(); ok {
		t.Errorf("%v was saved although the shutdown was called off", at.NormalPosition)
	}
	procPostMessage.Call(hwnd, wmEndSession, 1, 0)
	within(t, 10*time.Second, "the place of the window", func() bool {
		at, ok := savedPlacement()
		return ok && at.NormalPosition == left
	})
}

// Every way to bring the window back leaves it as large as it was.
func TestWindowStaysMaximized(t *testing.T) {
	folder := profileFolder(t)
	leave(t, folder, swShowMaximized)
	cmd := run(t, folder, trayFlag)
	within(t, time.Minute, "a page in the window", hasPage)
	hwnd := find("webview")

	shown := func() bool {
		minimized, _, _ := procIsIconic.Call(hwnd)
		return minimized == 0 && len(visible(cmd)) == 1
	}
	stay := func() {}
	closeIt := func() { procPostMessage.Call(hwnd, wmClose, 0, 0) }
	minimize := func() { procShowWindowAsync.Call(hwnd, swMinimize) }
	clickTrayIcon := func() { procPostMessage.Call(hwnd, wmTrayIcon, trayIconID, wmLButtonUp) }
	startAgain := func() { run(t, folder) }

	for _, way := range []struct {
		name       string
		away, back func()
	}{
		{"started in the tray, then the tray icon", stay, clickTrayIcon},
		{"closed, then the tray icon", closeIt, clickTrayIcon},
		{"closed, then started again", closeIt, startAgain},
		{"minimized, then the tray icon", minimize, clickTrayIcon},
		{"minimized, then started again", minimize, startAgain},
		{"still open, then the tray icon", stay, clickTrayIcon},
	} {
		way.away()
		time.Sleep(time.Second)
		way.back()
		within(t, 10*time.Second, way.name, shown)
		time.Sleep(time.Second)
		if maximized, _, _ := procIsZoomed.Call(hwnd); maximized == 0 {
			t.Errorf("%s: the window is not maximized", way.name)
			procShowWindowAsync.Call(hwnd, swShowMaximized)
			time.Sleep(time.Second)
		}
	}
}

// A program without a console that only prints what went wrong looks as if it
// had never been started.
func TestMissingRuntimeIsExplained(t *testing.T) {
	explained := func(t *testing.T, cmd *exec.Cmd) {
		t.Helper()
		var box uintptr
		within(t, time.Minute, "a message", func() bool {
			box = find("#32770")
			return windows.IsWindowVisible(windows.HWND(box))
		})
		text := make([]uint16, 512)
		procGetDlgItemText.Call(box, 0xFFFF, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
		if message := windows.UTF16ToString(text); !strings.Contains(message, runtimeURL) {
			t.Errorf("the message is %q", message)
		}
		if at := visible(cmd); len(at) != 1 {
			t.Errorf("visible besides the message: %v", at)
		}
		procPostMessage.Call(box, wmClose, 0, 0)
		if err := cmd.Wait(); cmd.ProcessState.ExitCode() != 1 {
			t.Errorf("ended with %v", err)
		}
	}

	t.Run("not installed", func(t *testing.T) {
		folder := profileFolder(t)
		t.Setenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER", folder)
		explained(t, run(t, folder))
	})

	// Here the loader finds a library to start the runtime with, and hears from
	// it later that there is no runtime.
	t.Run("damaged", func(t *testing.T) {
		folder := profileFolder(t)
		library := filepath.Join("EBWebView", "x64", "EmbeddedBrowserWebView.dll")
		installed, _ := filepath.Glob(filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "EdgeWebView", "Application", "*", library))
		if len(installed) == 0 {
			t.Fatal("no WebView2 to take the library from")
		}
		data, err := os.ReadFile(installed[0])
		err = errors.Join(err,
			os.MkdirAll(filepath.Join(folder, filepath.Dir(library)), 0755),
			os.WriteFile(filepath.Join(folder, library), data, 0644))
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER", folder)
		explained(t, run(t, folder))
	})
}

// browserArguments starts the program with arguments for the browser inside its
// window. WebView2 reads them from the environment, but not in a program that
// runs as administrator, which is what CI does. There they come from the
// registry, under the name of the program: a copy, so that nothing left behind
// could ever reach the WhatsApp.exe somebody uses.
func browserArguments(t *testing.T, folder, arguments string) {
	t.Helper()
	t.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", arguments)
	if !windows.GetCurrentProcessToken().IsElevated() {
		return
	}
	program, err := os.ReadFile(os.Getenv("WHATSAPP_EXE"))
	if err != nil {
		t.Fatal(err)
	}
	const name = "whatsapp-webview-test.exe"
	if err := os.WriteFile(filepath.Join(folder, name), program, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WHATSAPP_EXE", filepath.Join(folder, name))

	const key = `HKLM\SOFTWARE\Policies\Microsoft\Edge\WebView2\AdditionalBrowserArguments`
	t.Cleanup(func() { _ = exec.Command("reg", "delete", key, "/v", name, "/f").Run() })
	if output, err := exec.Command("reg", "add", key, "/v", name, "/d", arguments, "/f").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}

// standIn answers in the place of the hosts, and returns the rules by which a
// browser finds it there.
func standIn(t *testing.T, hosts []string, handler http.Handler) string {
	t.Helper()
	pages := httptest.NewTLSServer(handler)
	t.Cleanup(pages.Close)
	var rules []string
	for _, host := range hosts {
		rules = append(rules, "MAP "+host+" "+pages.Listener.Addr().String())
	}
	return strings.Join(rules, ", ")
}

// runWith starts the program with pages of its own in the place of WhatsApp Web and
// of the other hosts.
func runWith(t *testing.T, hosts []string, handler http.HandlerFunc) {
	t.Helper()
	folder := profileFolder(t)
	browserArguments(t, folder, "--use-fake-device-for-media-stream --ignore-certificate-errors "+
		`--host-resolver-rules="`+standIn(t, hosts, handler)+`"`)
	run(t, folder)
}

// A page in the place of WhatsApp Web asks for the camera and the microphone, for
// what is on the clipboard, for notifications and for an answer of the program. Then
// it leads to another page, which asks for the same. There WebView2 asks the person
// or says no, and the program does not answer.
func TestOnlyWhatsAppWebIsServed(t *testing.T) {
	answers := make(chan string, 2)
	runWith(t, []string{"web.whatsapp.com", "www.whatsapp.com"}, func(w http.ResponseWriter, r *http.Request) {
		if answer := r.URL.Query().Get("answer"); answer != "" {
			answers <- r.Host + ": " + answer
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<!doctype html><title>WhatsApp</title><script>
			const wish = (promise) => Promise.race([
				promise.then(() => 'given', (err) => err.message),
				new Promise((done) => setTimeout(done, 5000, 'waits')),
			]);
			Promise.all([
				wish(navigator.mediaDevices.getUserMedia({ audio: true, video: true })),
				wish(navigator.clipboard.readText()),
				wish(Notification.requestPermission().then((answer) => { if (answer !== 'granted') throw Error(answer); })),
				wish(waNotificationsAllowed()),
				Notification.name,
			]).then((answers) => fetch('/?answer=' + answers.join(', ')))
				.then(() => { if (location.host === 'web.whatsapp.com') location = 'https://www.whatsapp.com/'; });
		</script>`)
	})
	for _, expected := range []string{
		"web.whatsapp.com: given, given, given, given, HostNotification",
		"www.whatsapp.com: waits, waits, denied, waits, Notification",
	} {
		select {
		case answer := <-answers:
			if answer != expected {
				t.Errorf("%q, not %q", answer, expected)
			}
		case <-time.After(time.Minute):
			t.Fatalf("no answer, expected %q", expected)
		}
	}
}

// leftButton is the left button of a mouse.
const leftButton = 0x02

// click presses a mouse button in the middle of the window, whatever else is open,
// and holds a key meanwhile if there is one.
func click(t *testing.T, button, key uintptr) {
	t.Helper()
	const (
		topmost = ^uintptr(0)
		swpKeep = 0x01 | 0x02 | swpNoActivate
		up      = 2
	)
	hwnd := find("webview")
	procSetWindowPos.Call(hwnd, topmost, 0, 0, 0, 0, swpKeep)
	var at rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&at)))
	procSetCursorPos.Call(uintptr((at.Left+at.Right)/2), uintptr((at.Top+at.Bottom)/2))
	if key != 0 {
		procKeybdEvent.Call(key, 0, 0, 0)
		defer procKeybdEvent.Call(key, 0, up, 0)
	}
	procMouseEvent.Call(button, 0, 0, 0, 0)
	procMouseEvent.Call(button*up, 0, 0, 0, 0)
}

// page is what every page in these tests begins with.
const page = `<!doctype html><title>WhatsApp</title><link rel="icon" href="data:,">`

// events is what happened, in the words of a test.
type events chan string

func (happened events) next(t *testing.T, expected string) {
	t.Helper()
	select {
	case got := <-happened:
		if got != expected {
			t.Errorf("%s, not %s", got, expected)
		}
	case <-time.After(time.Minute):
		t.Fatalf("nothing happens, not %s", expected)
	}
}

// anotherSite returns the address of a site that tells which of its pages opens, and
// whether in the browser or in the app.
func anotherSite(t *testing.T, opened events) string {
	t.Helper()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/opened" {
			what, _ := url.QueryUnescape(r.URL.RawQuery)
			opened <- what
			return
		}
		// Who starts a browser with an address did not come from a site, and a window
		// of WebView2 does. WebView2 can ask for a page and then not show it, so what
		// counts is that the script in it runs.
		where := "the browser"
		if r.Header.Get("Sec-Fetch-Site") != "none" {
			where = "a window of WebView2"
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, page+`<script>fetch('/opened?`+r.URL.Path+" in "+where+`')</script>`)
	}))
	t.Cleanup(site.Close)
	return site.URL
}

// Somebody clicks links in the window. The page stays, and what leads to another
// site opens in the default browser.
func TestLinksOpenInTheBrowser(t *testing.T) {
	const filling = page + `<style>a, iframe { position: fixed; inset: 0; width: 100%; height: 100%; border: 0 }</style><body>`
	opened := make(events, 16)
	outside := anotherSite(t, opened)

	next, ready, signedIn := make(chan string), make(chan bool), atomic.Bool{}
	runWith(t, []string{"web.whatsapp.com", "chat.whatsapp.com", "elsewhere.example"}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.Host + r.URL.Path {
		case "web.whatsapp.com/":
			// The network wants somebody to sign in first.
			if !signedIn.Load() {
				http.Redirect(w, r, "https://elsewhere.example/sign-in", http.StatusFound)
				return
			}
			_, _ = io.WriteString(w, filling+`<script>(async () => {
				for (;;) {
					document.body.innerHTML = await (await fetch('/next')).text();
					const frame = document.querySelector('iframe');
					if (frame) await new Promise((loaded) => { frame.onload = loaded; });
					await new Promise((painted) => setTimeout(painted, 500));
					await fetch('/ready');
				}
			})();</script>`)
		case "web.whatsapp.com/next":
			select {
			case html := <-next:
				_, _ = io.WriteString(w, html)
			case <-r.Context().Done():
			}
		case "web.whatsapp.com/ready":
			ready <- true
		case "elsewhere.example/sign-in":
			if r.Method == http.MethodPost {
				signedIn.Store(true)
				http.Redirect(w, r, "https://web.whatsapp.com/", http.StatusSeeOther)
				return
			}
			_, _ = io.WriteString(w, page+`<form method="post"></form><script>document.forms[0].submit()</script>`)
		case "elsewhere.example/frame", "web.whatsapp.com/frame":
			html, _ := url.QueryUnescape(r.URL.RawQuery)
			_, _ = io.WriteString(w, filling+html)
		default:
			opened <- r.Host + r.URL.Path + " in the app"
			_, _ = io.WriteString(w, page)
		}
	})
	show := func(html string) {
		t.Helper()
		select {
		case next <- strings.ReplaceAll(html, "OUTSIDE", outside):
			<-ready
		case <-time.After(time.Minute):
			t.Fatal("the window does not show the page")
		}
	}

	const (
		middle  = 0x20
		control = 0x11
	)
	for _, link := range []struct {
		html        string
		button, key uintptr
		expected    string
	}{
		{`<a href="OUTSIDE/link">`, leftButton, 0, "/link in the browser"},
		{`<a href="OUTSIDE/new-window" target="_blank">`, leftButton, 0, "/new-window in the browser"},
		{`<a href="OUTSIDE/middle-button">`, middle, 0, "/middle-button in the browser"},
		{`<a href="OUTSIDE/control">`, leftButton, control, "/control in the browser"},
		{`<a onclick="window.open('OUTSIDE/open')">`, leftButton, 0, "/open in the browser"},
		{`<a onclick="location = 'OUTSIDE/location'">`, leftButton, 0, "/location in the browser"},
		{`<a href="OUTSIDE/stray-percent#100%" target="_blank">`, leftButton, 0, "/stray-percent in the browser"},
		{`<a href="https://chat.whatsapp.com/invite" target="_blank">`, leftButton, 0, "chat.whatsapp.com/invite in the app"},
	} {
		show(link.html)
		click(t, link.button, link.key)
		opened.next(t, link.expected)
	}

	// A frame, such as a video of another site that plays in the chat. It has what
	// every browser has, and opens nothing before somebody clicks.
	for _, host := range []string{"elsewhere.example", "web.whatsapp.com"} {
		show(`<iframe src="https://` + host + `/frame?` + url.QueryEscape(
			`<script>fetch('/' + Notification.name); window.open('OUTSIDE/popup');</script><a href="OUTSIDE/frame" target="_blank">`) + `">`)
		opened.next(t, host+"/Notification in the app")
		click(t, leftButton, 0)
		opened.next(t, "/frame in the browser")
	}
}
