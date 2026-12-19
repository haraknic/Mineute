package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestGameInput(t *testing.T) {
	var keys []bool
	var buttons []int
	var action string
	c := controls{game: &gameProcess{
		key: func(w, k string, d bool) {
			if w != "selected" || k != "Escape" {
				t.Fatal(w, k)
			}
			keys = append(keys, d)
		},
		mouse: func(w string, old, p pointer) {
			if w != "selected" {
				t.Fatal(w)
			}
			buttons = append(buttons, p.Buttons)
		},
		manage: func(w, s string) { action = s },
	}, held: map[string]bool{}, resized: make(chan struct{}, 1)}
	click := []byte(`{"Mouse":{"X":0.25,"Y":1,"Buttons":1}}`)
	c.receive(click)
	if len(buttons) != 0 {
		t.Fatal("waiting player sent input")
	}
	c.enable("selected")
	for _, bad := range []string{`{"Mouse":{"X":1.1}}`, `{"Mouse":{"Buttons":8}}`, `{"Key":"Win"}`, `{"Window":"close"}`, `{"Window":"maximize","Key":"W"}`, "257"} {
		if c.receive([]byte(bad)) {
			t.Fatal(bad)
		}
	}
	c.receive(click)
	c.receive([]byte(`{"Key":"Escape","Down":true}`))
	c.receive([]byte(`{"Window":"maximize"}`))
	c.release()
	if action != "maximize" || len(keys) != 2 || !keys[0] || keys[1] || len(buttons) != 2 || buttons[0] != 1 || buttons[1] != 0 {
		t.Fatal(action, keys, buttons)
	}
	c.enable("selected")
	c.cfg.DisableMouse = true
	c.cfg.DisableWindow = true
	c.receive(click)
	c.receive([]byte(`{"Window":"restore"}`))
	if len(buttons) != 2 || action != "maximize" {
		t.Fatal("disabled controls")
	}
}
func TestLatestFrame(t *testing.T) {
	q := make(chan videoFrame, 1)
	for i := range 100 {
		latest(q, videoFrame{data: []byte{byte(i)}})
	}
	if (<-q).data[0] != 99 {
		t.Fatal("stale frame")
	}
}
func TestFragments(t *testing.T) {
	stream := "\x00\x00\x00\x08ftyp\x00\x00\x00\x08moov\x00\x00\x00\x08moof\x00\x00\x00\x08mdat"
	var got videoFrame
	if !fragments(bytes.NewBufferString(stream), func(f videoFrame) { got = f }) || len(got.init) != 16 || len(got.data) != 16 {
		t.Fatal(got)
	}
	if fragments(strings.NewReader("\xff\xff\xff\xffmdat"), func(videoFrame) { t.Fatal("oversize") }) {
		t.Fatal("invalid length")
	}
}
func TestCPUDefault(t *testing.T) {
	args := strings.Join(encoderArgs(Config{}, nil, "mjpeg"), " ")
	if !strings.Contains(args, "-c:v mjpeg") || !strings.Contains(args, "-q:v 6") {
		t.Fatal(args)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	cancel()
	out := make(chan videoFrame, 1)
	encode(ctx, Config{GPU: true}, nil, out)
	if _, ok := <-out; ok {
		t.Fatal("cancelled encoder emitted data")
	}
}
