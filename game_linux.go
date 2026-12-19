package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	cmd := exec.CommandContext(ctx, "bwrap", "--die-with-parent", "--new-session", "--unshare-net", "--ro-bind", "/", "/", "--dev-bind", "/dev", "/dev", "--tmpfs", "/tmp", "--ro-bind", "/tmp/.X11-unix", "/tmp/.X11-unix", "--setenv", "HOME", "/tmp", "--chdir", filepath.Dir(path), path)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	window := func() string {
		b, _ := exec.CommandContext(ctx, "xdotool", "search", "--onlyvisible", "--pid", fmt.Sprint(cmd.Process.Pid)).Output()
		if ids := strings.Fields(string(b)); len(ids) > 0 {
			return ids[0]
		}
		return ""
	}
	return &gameProcess{wait: cmd.Wait, window: window,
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
			exec.CommandContext(ctx, "xdotool", action, "--window", w, k).Run()
		},
		capture: func(w string) []string { return []string{"-f", "x11grab", "-window_id", w, "-i", os.Getenv("DISPLAY")} },
	}, nil
}
