package main

import (
	"errors"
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
	procGetWindowRect  = user32.NewProc("GetWindowRect")
	procFindWindowEx   = user32.NewProc("FindWindowExW")
	procGetDlgItemText = user32.NewProc("GetDlgItemTextW")
	procPostMessage    = user32.NewProc("PostMessageW")
)

const (
	testProfile = "test"
	testTitle   = "WhatsApp Desktop (" + testProfile + ")"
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

	run(t, folder)
	within(t, 10*time.Second, "a window after the program is started again", func() bool {
		return len(visible(cmd)) == 1
	})
}

func TestWindowOpensWhereItWasLeft(t *testing.T) {
	folder := profileFolder(t)
	left := rect{60, 40, 860, 640}
	placement := windowPlacement{ShowCmd: swShowNormal, NormalPosition: left}
	placement.Length = uint32(unsafe.Sizeof(placement))
	file := placementPath(filepath.Join(folder, "WhatsAppDesktopLight", "Profiles", testProfile, "UserData"))
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, unsafe.Slice((*byte)(unsafe.Pointer(&placement)), unsafe.Sizeof(placement)), 0644); err != nil {
		t.Fatal(err)
	}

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
