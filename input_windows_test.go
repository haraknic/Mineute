package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// Inspect the Windows message queue of a private hidden fixture on this thread.
func TestWindowsMessages(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u := windows.NewLazySystemDLL("user32.dll")
	class, _ := windows.UTF16PtrFromString("STATIC")
	h, _, err := u.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0x80000000, 0, 0, 201, 101, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer u.NewProc("DestroyWindow").Call(h)
	id := fmt.Sprint(h)
	g := windowControls(windows.GetCurrentProcessId())
	// Input targeting a different PID must be discarded.
	windowControls(0).mouse(id, pointer{}, pointer{Buttons: 2})
	g.mouse(id, pointer{}, pointer{X: .5, Y: .5, Buttons: 1})
	g.mouse(id, pointer{Buttons: 1}, pointer{X: 1, Y: 1})
	g.key(id, "Escape", true)
	g.key(id, "Escape", false)
	type msg struct {
		H       uintptr
		ID      uint32
		W, L    uintptr
		Time    uint32
		X, Y    int32
		Private uint32
	}
	peek := u.NewProc("PeekMessageW")
	for _, tc := range []struct{ id, wp, lp uintptr }{{0x201, 1, 100 | 50<<16}, {0x202, 0, 200 | 100<<16}, {0x100, 27, 0}, {0x101, 27, 0}, {0x204, 0, 0}} {
		var m msg
		got, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), h, tc.id, tc.id, 1)
		if tc.id == 0x204 {
			if got != 0 {
				t.Fatal("cross-process input")
			}
			continue
		}
		if got == 0 || m.W != tc.wp || tc.lp != 0 && m.L != tc.lp {
			t.Fatalf("event %#x got %+v", tc.id, m)
		}
	}
}

// On an interactive GitHub Windows runner, exercise SendInput against our
// own focused fixture. No input is generated during local test runs.
func TestForegroundScanCode(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		t.Skip("hosted runner only")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u := windows.NewLazySystemDLL("user32.dll")
	class, _ := windows.UTF16PtrFromString("STATIC")
	hwnd, _, err := u.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0x90000000, 0, 0, 201, 101, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer u.NewProc("DestroyWindow").Call(hwnd)
	u.NewProc("SetForegroundWindow").Call(hwnd)
	id := fmt.Sprint(hwnd)
	g := windowControls(windows.GetCurrentProcessId())
	if !g.focused(id) {
		t.Skip("no foreground desktop")
	}
	if !g.nativeKey(id, "W", true) {
		t.Fatal("scan code not accepted")
	}
	if !g.nativeKey(id, "W", false) {
		t.Fatal("key release not accepted")
	}
	type message struct {
		Window     uintptr
		ID         uint32
		Key, Flags uintptr
		Time       uint32
		X, Y       int32
		Private    uint32
	}
	peek := u.NewProc("PeekMessageW")
	for _, kind := range []uintptr{0x100, 0x101} {
		var event message
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			n, _, _ := peek.Call(uintptr(unsafe.Pointer(&event)), hwnd, kind, kind, 1)
			if n != 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if event.Key != 'W' || event.Flags>>16&255 != 0x11 {
			t.Fatalf("expected W scan code, got %+v", event)
		}
	}
}
