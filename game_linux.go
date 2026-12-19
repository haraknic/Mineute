package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func quiet(*exec.Cmd)             {}
func audioArgs(d string) []string { return []string{"-f", "pulse", "-i", d} }
func launch(ctx context.Context, path string) (*gameProcess, error) {
	if os.Getenv("DISPLAY") == "" {
		return nil, errors.New("An X11 display is required")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		return nil, err
	}
	display, err := xgb.NewConn()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "bwrap", "--die-with-parent", "--new-session", "--unshare-net", "--ro-bind", "/", "/", "--dev-bind", "/dev", "/dev", "--tmpfs", "/tmp", "--ro-bind", "/tmp/.X11-unix", "/tmp/.X11-unix", "--setenv", "HOME", "/tmp", "--chdir", filepath.Dir(path), path)
	if err := cmd.Start(); err != nil {
		display.Close()
		return nil, err
	}
	window := func() string {
		// Bubblewrap can remain as a monitor above the actual game.
		pid := fmt.Sprint(cmd.Process.Pid)
		for depth := 0; depth < 3; depth++ {
			children, _ := os.ReadFile(fmt.Sprintf("/proc/%s/task/%s/children", pid, pid))
			fields := strings.Fields(string(children))
			exe, _ := os.Readlink("/proc/" + pid + "/exe")
			if filepath.Base(exe) != "bwrap" || len(fields) == 0 {
				break
			}
			pid = fields[0]
		}
		b, _ := exec.CommandContext(ctx, "xdotool", "search", "--onlyvisible", "--pid", pid).Output()
		if ids := strings.Fields(string(b)); len(ids) > 0 {
			return ids[0]
		}
		return ""
	}
	focused := func(id string) bool {
		w, e := xproto.GetInputFocus(display).Reply()
		return e == nil && w != nil && fmt.Sprint(w.Focus) == id
	}
	return &gameProcess{refocus: func(id string) {
		b, err := exec.CommandContext(ctx, "xdotool", "getactivewindow", "getwindowpid").Output()
		pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		if err == nil && pid > 0 && pid != os.Getpid() && window() == id {
			exec.CommandContext(ctx, "xdotool", "windowactivate", id).Run()
		}
	}, focused: focused, nativeKey: func(id, k string, down bool) bool {
		if down {
			n, err := strconv.ParseUint(id, 10, 32)
			if err != nil || window() != id {
				return false
			}
			state, err := xproto.QueryPointer(display, xproto.Window(n)).Reply()
			if err != nil || state == nil || state.Mask&(xproto.ModMaskControl|xproto.ModMask1|xproto.ModMask4) != 0 || !focused(id) {
				return false
			}
		}
		if k == "Space" || len(k) == 1 {
			k = strings.ToLower(k)
		}
		if k == "Shift" {
			k = "Shift_L"
		}
		action := "keyup"
		if down {
			action = "keydown"
		}
		return exec.Command("xdotool", action, k).Run() == nil
	}, wait: func() error { defer display.Close(); return cmd.Wait() }, window: window,
		mouse: func(id string, old, p pointer) {
			n, err := strconv.ParseUint(id, 10, 32)
			if err != nil || n == 0 {
				return
			}
			w := xproto.Window(n)
			geo, err := xproto.GetGeometry(display, xproto.Drawable(w)).Reply()
			if err != nil || geo == nil {
				return
			}
			x, y := int16(p.X*float64(geo.Width-1)), int16(p.Y*float64(geo.Height-1))
			root, err := xproto.TranslateCoordinates(display, w, geo.Root, x, y).Reply()
			if err != nil || root == nil {
				return
			}
			state := uint16(old.Buttons&1|(old.Buttons&2)<<1|(old.Buttons&4)>>1) << 8
			move := xproto.MotionNotifyEvent{Root: geo.Root, Event: w, EventX: x, EventY: y, RootX: root.DstX, RootY: root.DstY, SameScreen: true, State: state}
			xproto.SendEvent(display, false, w, xproto.EventMaskPointerMotion, string(move.Bytes()))
			button := func(b xproto.Button, down bool) {
				e := xproto.ButtonPressEvent{Root: geo.Root, Event: w, EventX: x, EventY: y, RootX: root.DstX, RootY: root.DstY, SameScreen: true, State: state, Detail: b}
				if down {
					xproto.SendEvent(display, false, w, xproto.EventMaskButtonPress, string(e.Bytes()))
					state |= 1 << (7 + b)
				} else {
					xproto.SendEvent(display, false, w, xproto.EventMaskButtonRelease, string(xproto.ButtonReleaseEvent(e).Bytes()))
					state &^= 1 << (7 + b)
				}
			}
			for i, b := range []xproto.Button{1, 3, 2} {
				if (old.Buttons^p.Buttons)&(1<<i) != 0 {
					button(b, p.Buttons&(1<<i) != 0)
				}
			}
			if p.Wheel != 0 {
				b := xproto.Button(4)
				if p.Wheel < 0 {
					b = 5
				}
				button(b, true)
				button(b, false)
			}
		},
		key: func(w, k string, d bool) {
			if window() != w || w == "" {
				return
			}
			action := "keyup"
			if d {
				action = "keydown"
			}
			if k == "Space" || len(k) == 1 {
				k = strings.ToLower(k)
			}
			if k == "Shift" {
				k = "Shift_L"
			}
			exec.CommandContext(ctx, "xdotool", action, "--window", w, k).Run()
		},
		capture: func(w string) []string { return []string{"-f", "x11grab", "-window_id", w, "-i", os.Getenv("DISPLAY")} },
	}, nil
}
