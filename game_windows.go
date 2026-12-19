package main

import (
	"context"
	"fmt"
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"unsafe"
)

func quiet(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
func audioArgs(d string) []string {
	return []string{"-f", "dshow", "-audio_buffer_size", "40", "-i", "audio=" + d}
}
func launch(ctx context.Context, path string) (*gameProcess, error) {
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return nil, e
	}
	success := false
	defer func() {
		if !success {
			windows.CloseHandle(job)
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS | windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	limits.BasicLimitInformation.ActiveProcessLimit = 1
	_, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if e != nil {
		return nil, e
	}
	var restrictions uint32 = 0xfc
	_, e = windows.SetInformationJobObject(job, 4, uintptr(unsafe.Pointer(&restrictions)), 4)
	if e != nil {
		return nil, e
	}
	exe, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return nil, e
	}
	dir, _ := windows.UTF16PtrFromString(filepath.Dir(path))
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if e = windows.CreateProcess(exe, nil, nil, nil, false, windows.CREATE_SUSPENDED, nil, dir, &si, &pi); e != nil {
		return nil, e
	}
	defer windows.CloseHandle(pi.Thread)
	if e = windows.AssignProcessToJobObject(job, pi.Process); e == nil {
		_, e = windows.ResumeThread(pi.Thread)
	}
	if e != nil {
		windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Process)
		return nil, e
	}
	success = true
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
		case <-done:
		}
		windows.CloseHandle(job)
	}()
	game := windowControls(pi.ProcessId)
	game.wait = func() error {
		defer close(done)
		defer windows.CloseHandle(pi.Process)
		_, err := windows.WaitForSingleObject(pi.Process, windows.INFINITE)
		return err
	}
	return game, nil
}

// INPUT has a pointer-aligned union sized for MOUSEINPUT on Windows x64.
type scanInput struct {
	Kind        uint32
	_           uint32
	VK, Scan    uint16
	Flags, Time uint32
	_           uint32
	Extra       uintptr
	_           [8]byte
}

func virtualKey(k string) uintptr {
	if len(k) == 1 {
		return uintptr(k[0])
	}
	return map[string]uintptr{"Shift": 16, "Escape": 27, "Tab": 9, "Return": 13, "BackSpace": 8, "Space": 32, "Left": 37, "Up": 38, "Right": 39, "Down": 40}[k]
}
func windowControls(processID uint32) *gameProcess {
	u := windows.NewLazySystemDLL("user32.dll")
	top, next, visible, post := u.NewProc("GetTopWindow"), u.NewProc("GetWindow"), u.NewProc("IsWindowVisible"), u.NewProc("PostMessageW")
	owns := func(h uintptr) bool {
		var pid uint32
		windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
		return pid == processID
	}
	rect, screen := u.NewProc("GetClientRect"), u.NewProc("ClientToScreen")
	show, focus := u.NewProc("ShowWindowAsync"), u.NewProc("SetForegroundWindow")
	fg, inject, keyState := u.NewProc("GetForegroundWindow"), u.NewProc("SendInput"), u.NewProc("GetAsyncKeyState")
	focused := func(id string) bool {
		h, _, _ := fg.Call()
		return h != 0 && owns(h) && fmt.Sprint(h) == id
	}
	canRefocus := func() bool {
		active, _, _ := fg.Call()
		if active == 0 {
			return false
		}
		var pid uint32
		windows.GetWindowThreadProcessId(windows.HWND(active), &pid)
		return pid != 0 && pid != windows.GetCurrentProcessId()
	}
	return &gameProcess{
		refocus: func(id string) {
			h, err := strconv.ParseUint(id, 10, 64)
			if err != nil || !owns(uintptr(h)) || !canRefocus() {
				return
			}
			focus.Call(uintptr(h))
		},
		focused: focused,
		nativeKey: func(id, k string, down bool) bool {
			vk := virtualKey(k)
			if vk == 0 || !(allowed(k) || k == "Shift" || k == "Escape" || k == "Return" || k == "Tab" || k == "BackSpace" || len(k) == 1 && k[0] >= 48 && k[0] <= 57) {
				return false
			}
			if down {
				// Do not combine remote input with shortcuts held on the host.
				for _, m := range []uintptr{17, 18, 91, 92} {
					if v, _, _ := keyState.Call(m); v&0x8000 != 0 {
						return false
					}
				}
				if !focused(id) {
					return false
				}
			}
			scan, _, _ := u.NewProc("MapVirtualKeyW").Call(vk, 0)
			if scan == 0 {
				return false
			}
			inp := scanInput{Kind: 1, Scan: uint16(scan), Flags: 8}
			if vk >= 37 && vk <= 40 {
				inp.Flags |= 1
			}
			if !down {
				inp.Flags |= 2
			}
			sent, _, _ := inject.Call(1, uintptr(unsafe.Pointer(&inp)), unsafe.Sizeof(inp))
			return sent == 1
		},
		manage: func(id, action string) {
			n, _ := strconv.ParseUint(id, 10, 64)
			h := uintptr(n)
			if !owns(h) {
				return
			}
			if !focused(id) && !canRefocus() {
				return
			}
			switch action {
			case "minimize":
				show.Call(h, 6)
			case "maximize":
				show.Call(h, 3)
			case "restore":
				show.Call(h, 9)
			case "focus":
				if minimized, _, _ := u.NewProc("IsIconic").Call(h); minimized != 0 {
					show.Call(h, 9)
				}
				focus.Call(h)
			}
		},
		mouse: func(id string, old, p pointer) {
			n, _ := strconv.ParseUint(id, 10, 64)
			h := uintptr(n)
			if !owns(h) {
				return
			}
			var r [4]int32
			if ok, _, _ := rect.Call(h, uintptr(unsafe.Pointer(&r[0]))); ok == 0 || r[2] < 1 || r[3] < 1 {
				return
			}
			xy := [2]int32{int32(p.X * float64(r[2]-1)), int32(p.Y * float64(r[3]-1))}
			packed := func() uintptr { return uintptr(uint16(xy[0])) | uintptr(uint16(xy[1]))<<16 }
			// Foreground-only cursor sync supports games which poll GetCursorPos.
			if p.syncCursor {
				point := xy
				fg, _, _ := u.NewProc("GetForegroundWindow").Call()
				if fg == h {
					if ok, _, _ := screen.Call(h, uintptr(unsafe.Pointer(&point[0]))); ok != 0 {
						packedPoint := uintptr(uint32(point[0])) | uintptr(uint32(point[1]))<<32
						hit, _, _ := u.NewProc("WindowFromPoint").Call(packedPoint)
						if hit == h {
							u.NewProc("SetCursorPos").Call(uintptr(point[0]), uintptr(point[1]))
						}
					}
				}
			}
			flags := uintptr(p.Buttons&3 | (p.Buttons&4)<<2)
			post.Call(h, 0x200, flags, packed())
			for i, m := range []uintptr{0x201, 0x204, 0x207} {
				if (old.Buttons^p.Buttons)&(1<<i) != 0 {
					if p.Buttons&(1<<i) == 0 {
						m++
					}
					post.Call(h, m, flags, packed())
				}
			}
			if p.Wheel != 0 {
				screen.Call(h, uintptr(unsafe.Pointer(&xy[0])))
				post.Call(h, 0x20a, flags|uintptr(uint16(120*p.Wheel))<<16, packed())
			}
		},

		window: func() string {
			for h, _, _ := top.Call(0); h != 0; h, _, _ = next.Call(h, 2) {
				if owns(h) {
					if v, _, _ := visible.Call(h); v != 0 {
						return fmt.Sprint(h)
					}
				}
			}
			return ""
		},
		key: func(id, k string, down bool) {
			h, _ := strconv.ParseUint(id, 10, 64)
			if !owns(uintptr(h)) {
				return
			}
			vk := virtualKey(k)
			if vk == 0 {
				return
			}
			scan, _, _ := u.NewProc("MapVirtualKeyW").Call(vk, 0)
			msg, l := uintptr(256), 1|scan<<16
			if vk >= 37 && vk <= 40 {
				l |= 1 << 24
			}
			if !down {
				msg++
				l |= 0xc0000000
			}
			post.Call(uintptr(h), msg, vk, l)
		},
		capture: func(w string) []string { return []string{"-f", "gdigrab", "-i", "hwnd=" + w} },
	}
}
