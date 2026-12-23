package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd
}

// profileFolder is where a run keeps its data. WebView2 holds on to files in it
// for a moment after the program is gone, so nothing insists on removing it.
func profileFolder(t *testing.T) string {
	t.Helper()
	if os.Getenv("WHATSAPP_EXE") == "" {
		t.Skip("WHATSAPP_EXE does not name a build")
	}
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

// Another page in the place of WhatsApp Web asks for the camera, the microphone
// and what is on the clipboard, then leads to a page of somebody else, which
// asks for the same.
func TestCameraIsForWhatsAppOnly(t *testing.T) {
	folder := profileFolder(t)
	answers := make(chan string, 2)
	pages := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if answer := r.URL.Query().Get("answer"); answer != "" {
			answers <- r.Host + ": " + answer
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<!doctype html><title>WhatsApp</title><script>
			const wish = (promise) => Promise.race([
				promise.then(() => 'given', (err) => err.message),
				new Promise((done) => setTimeout(done, 5000, 'the person is asked')),
			]);
			Promise.all([
				wish(navigator.mediaDevices.getUserMedia({ audio: true, video: true })),
				wish(navigator.clipboard.readText()),
			]).then((answers) => fetch('/?answer=' + answers.join(', ')))
				.then(() => { if (location.host === 'web.whatsapp.com') location = 'https://elsewhere.example/'; });
		</script>`)
	}))
	t.Cleanup(pages.Close)
	server := pages.Listener.Addr().String()
	browserArguments(t, folder, "--use-fake-device-for-media-stream --ignore-certificate-errors "+
		`--host-resolver-rules="MAP web.whatsapp.com `+server+`, MAP elsewhere.example `+server+`"`)

	run(t, folder)
	for _, expected := range []string{
		"web.whatsapp.com: given, given",
		"elsewhere.example: the person is asked, the person is asked",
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
