package main

import (
	"bytes"
	"encoding/json"
	"strconv"
	"sync"
	"time"
)

// Coordinates are fractions of the image, never screen coordinates.
type pointer struct {
	syncCursor     bool
	X, Y           float64
	Buttons, Wheel int
}
type inputEvent struct {
	Pad    *padState
	Mouse  *pointer
	Window string
	Key    string
	Down   bool
}

func (e inputEvent) valid() bool {
	if e.Pad != nil {
		return e.Mouse == nil && e.Window == "" && e.Key == "" && !e.Down
	}
	if e.Mouse != nil {
		p := e.Mouse
		return e.Window == "" && e.Key == "" && p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1 && p.Buttons >= 0 && p.Buttons <= 7 && p.Wheel >= -1 && p.Wheel <= 1
	}
	if e.Key != "" {
		return e.Window == "" && (allowed(e.Key) || len(e.Key) == 1 && e.Key[0] >= '0' && e.Key[0] <= '9' || e.Key == "Shift" || e.Key == "Escape" || e.Key == "Return" || e.Key == "Tab" || e.Key == "BackSpace")
	}
	switch e.Window {
	case "focus", "maximize", "restore", "minimize":
		return true
	}
	return false
}

type controls struct {
	pad       *virtualPad
	expires   time.Time
	mu        sync.Mutex
	game      *gameProcess
	cfg       Config
	window    string
	mouse     pointer
	held      map[string]bool
	native    map[string]bool
	resized   chan struct{}
	minimized bool
}

func (c *controls) enable(w string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.window = w
}
func (c *controls) key(k string, d bool) {
	if c.held[k] != d {
		if c.native == nil {
			c.native = map[string]bool{}
		}
		if d && c.game.nativeKey != nil && c.game.nativeKey(c.window, k, true) {
			c.native[k] = true
		} else if !d && c.native[k] {
			c.game.nativeKey(c.window, k, false)
			delete(c.native, k)
		} else {
			c.game.key(c.window, k, d)
		}
		c.held[k] = d
	}
}
func (c *controls) lostFocus() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.neutral()
}
func (c *controls) neutral() {
	if c.window != "" {
		c.pad.send(padState{})
	}
	for k := range c.held {
		c.key(k, false)
	}
	if c.mouse.Buttons != 0 {
		p := c.mouse
		p.syncCursor = false
		p.Buttons = 0
		p.Wheel = 0
		c.game.mouse(c.window, c.mouse, p)
		c.mouse = p
	}
}
func (c *controls) release() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.neutral()
	if c.minimized && c.game.manage != nil {
		c.game.manage(c.window, "restore")
		c.minimized = false
	}
	c.window = ""
}
func (c *controls) receive(b []byte) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.window == "" || (!c.expires.IsZero() && !time.Now().Before(c.expires)) {
		return true
	}
	blocked := c.minimized || c.game.focused != nil && !c.game.focused(c.window)
	if n, err := strconv.Atoi(string(b)); err == nil {
		if n < 0 || n > 255 {
			return false
		}
		for i, k := range c.cfg.Keys {
			c.key(k, !blocked && n&(1<<i) != 0)
		}
		return true
	}
	var e inputEvent
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if !json.Valid(b) || decoder.Decode(&e) != nil || !e.valid() {
		return false
	}
	switch {
	case e.Pad != nil:
		if !blocked && !c.minimized {
			c.pad.send(*e.Pad)
		}
	case e.Mouse != nil:
		if !blocked && !c.cfg.DisableMouse && c.game.mouse != nil {
			e.Mouse.syncCursor = c.cfg.SyncCursor && !c.minimized
			c.game.mouse(c.window, c.mouse, *e.Mouse)
			c.mouse = *e.Mouse
		}
	case e.Key != "":
		c.key(e.Key, !blocked && e.Down)
	default:
		if (!blocked || c.minimized || e.Window == "focus") && !c.cfg.DisableWindow && c.game.manage != nil {
			c.minimized = e.Window == "minimize"
			select {
			case c.resized <- struct{}{}:
			default:
			}
			c.game.manage(c.window, e.Window)
		}
	}
	return true
}
