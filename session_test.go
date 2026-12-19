package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPlaytime(t *testing.T) {
	for _, v := range []int{0, 1, 5, 10, 15, 30, 60, 90, 120, 360} {
		if !validPlaytime(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []int{-1, 2, 61, 361} {
		if validPlaytime(v) {
			t.Fatal(v)
		}
	}
	s := session{Config: Config{Playtime: 1}}
	s.charge("one", 25*time.Second)
	if s.remaining("one") != 35*time.Second || s.remaining("two") != time.Minute {
		t.Fatal("IP budgets")
	}
	s.charge("one", 35*time.Second)
	if s.remaining("one") > 0 {
		t.Fatal("reconnect extended playtime")
	}
}
func TestControllerIsolation(t *testing.T) {
	focus := true
	var last padState
	var downs int
	pad := &virtualPad{update: func(p padState) { last = p }, destroy: func() {}}
	c := controls{game: &gameProcess{focused: func(string) bool { return focus }, key: func(_, _ string, d bool) {
		if d {
			downs++
		}
	}}, pad: pad, held: map[string]bool{}}
	c.enable("game")
	for _, bad := range []string{`{"Key":"Win+R"}`, `{"Key":"R","Win":true,"Down":true}`, `{"Key":"Meta"}`, `{"Key":"Alt"}`, `{"Key":"Control"}`, `{"Pad":{},"Key":"W"}`} {
		if c.receive([]byte(bad)) {
			t.Fatal(bad)
		}
	}
	p := padState{Buttons: 0x9001, Axes: [4]int16{-123, 456, 790, 23}, Triggers: [2]uint8{123, 255}}
	b, _ := json.Marshal(inputEvent{Pad: &p})
	if !c.receive(b) || last != p || last.xboxButtons() != 0x1009 || downs != 0 {
		t.Fatal(last)
	}
	waiting := controls{pad: pad}
	waiting.release()
	if last != p {
		t.Fatal("queued guest affected current player")
	}
	focus = false
	c.lostFocus()
	c.receive(b)
	c.receive([]byte(`{"Key":"R","Down":true}`))
	if last != (padState{}) || downs != 0 {
		t.Fatal("background input")
	}
	focus = true
	c.receive(b)
	c.release()
	if last != (padState{}) {
		t.Fatal("stuck controller")
	}
	c.enable("game")
	c.expires = time.Now().Add(-time.Second)
	c.receive(b)
	if last != (padState{}) {
		t.Fatal("expired input")
	}
}
