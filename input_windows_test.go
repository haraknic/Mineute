package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"runtime"
	"testing"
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
