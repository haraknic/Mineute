package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

func openPad() (*virtualPad, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	name := filepath.Join(filepath.Dir(exe), "ViGEmClient.dll")
	b, e := os.ReadFile(name)
	if e != nil || fmt.Sprintf("%X", sha256.Sum256(b)) != "5FD323A2DDB39E2966D55EB595B782BA1A5E71B01DB07B3A780D9B242FE6DACE" {
		return nil, errors.New("Install the full Mineute package for virtual gamepad support, or switch to keyboard mapping")
	}
	lib, e := windows.LoadDLL(name)
	if e != nil {
		return nil, e
	}
	alloc := lib.MustFindProc("vigem_alloc")
	free := lib.MustFindProc("vigem_free")
	disconnect := lib.MustFindProc("vigem_disconnect")
	release := lib.MustFindProc("vigem_target_free")
	remove := lib.MustFindProc("vigem_target_remove")
	update := lib.MustFindProc("vigem_target_x360_update")
	client, _, _ := alloc.Call()
	if client == 0 {
		lib.Release()
		return nil, errors.New("Gamepad client unavailable")
	}
	const ok = 0x20000000
	if code, _, _ := lib.MustFindProc("vigem_connect").Call(client); uint32(code) != ok {
		free.Call(client)
		lib.Release()
		return nil, errors.New("Virtual gamepad needs the ViGEmBus driver on this host. Switch to keyboard mapping to play without it.")
	}
	target, _, _ := lib.MustFindProc("vigem_target_x360_alloc").Call()
	cleanup := func() {
		if target != 0 {
			release.Call(target)
		}
		disconnect.Call(client)
		free.Call(client)
		lib.Release()
	}
	if target == 0 {
		cleanup()
		return nil, errors.New("Could not allocate virtual gamepad")
	}
	if code, _, _ := lib.MustFindProc("vigem_target_add").Call(client, target); uint32(code) != ok {
		cleanup()
		return nil, errors.New("Could not connect the virtual gamepad")
	}
	return &virtualPad{update: func(p padState) {
		// XUSB_REPORT is passed by reference for a 12-byte value on Windows x64.
		report := struct {
			Buttons        uint16
			LT, RT         uint8
			LX, LY, RX, RY int16
		}{p.xboxButtons(), p.Triggers[0], p.Triggers[1], p.Axes[0], -p.Axes[1], p.Axes[2], -p.Axes[3]}
		update.Call(client, target, uintptr(unsafe.Pointer(&report)))
	}, destroy: func() { remove.Call(client, target); cleanup() }}, nil
}
