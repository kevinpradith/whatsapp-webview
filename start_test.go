package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// These tests start the program and watch which windows a person would see.
// They need a desktop and a build, so they only run when WHATSAPP_EXE names
// one, as it does in CI.

var (
	procGetWindowRect = user32.NewProc("GetWindowRect")
	procFindWindowEx  = user32.NewProc("FindWindowExW")
)

const testProfile = "test"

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

// hasPage reports whether WebView2 has put its page into the window.
func hasPage() bool {
	title := windows.StringToUTF16Ptr("WhatsApp Desktop (" + testProfile + ")")
	hwnd, _, _ := procFindWindow.Call(0, uintptr(unsafe.Pointer(title)))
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
