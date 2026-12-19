package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type launchPlayer struct{ Socket, Password, Address string }

// Each playback window has its own native graphics/event loop. Neither the
// connection capability nor password is exposed in process arguments.
func (a *App) NativePlay(origin, password string) error {
	a.mu.Lock()
	if a.playing || a.updates.applying {
		a.mu.Unlock()
		return errors.New("Playback or update already running")
	}
	a.playing = true
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.playing = false; a.mu.Unlock() }()
	socket, e := a.DesktopSocket(origin)
	if e != nil {
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	var address string
	if strings.HasPrefix(origin, "http://") {
		address = strings.TrimPrefix(origin, "http://")
	}
	b, _ := json.Marshal(launchPlayer{socket, password, address})
	cmd := exec.CommandContext(a.ctx, exe, "--mineute-player")
	cmd.Stdin = bytes.NewReader(b)
	var result bytes.Buffer
	cmd.Stdout = &result
	if e = cmd.Run(); e != nil {
		if result.Len() > 0 {
			return fmt.Errorf("Player: %.250s", result.String())
		}
		return fmt.Errorf("Native player stopped: %w", e)
	}
	return nil
}
func playerMode() bool {
	if len(os.Args) != 2 || os.Args[1] != "--mineute-player" {
		return false
	}
	var args launchPlayer
	if json.NewDecoder(os.Stdin).Decode(&args) != nil || !strings.HasPrefix(args.Socket, "ws://127.0.0.1:") {
		return true
	}
	if err := runNative(args); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	return true
}
