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

func quiet(c *exec.Cmd)           { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
func audioArgs(d string) []string { return []string{"-f", "dshow", "-i", "audio=" + d} }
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
	u := windows.NewLazySystemDLL("user32.dll")
	top, next, visible, post := u.NewProc("GetTopWindow"), u.NewProc("GetWindow"), u.NewProc("IsWindowVisible"), u.NewProc("PostMessageW")
	owns := func(h uintptr) bool {
		var pid uint32
		windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
		return pid == pi.ProcessId
	}
	return &gameProcess{
		wait: func() error {
			defer close(done)
			defer windows.CloseHandle(pi.Process)
			_, err := windows.WaitForSingleObject(pi.Process, windows.INFINITE)
			return err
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
			vk := map[string]uintptr{"Space": 32, "Left": 37, "Up": 38, "Right": 39, "Down": 40}[k]
			if vk == 0 {
				vk = uintptr(k[0])
			}
			scan, _, _ := u.NewProc("MapVirtualKeyW").Call(vk, 0)
			msg, l := uintptr(256), 1|scan<<16
			if !down {
				msg++
				l |= 0xc0000000
			}
			post.Call(uintptr(h), msg, vk, l)
		},
		capture: func(w string) []string { return []string{"-f", "gdigrab", "-i", "hwnd=" + w} },
	}, nil
}
