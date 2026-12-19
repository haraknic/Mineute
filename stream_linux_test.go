package main

import (
	"bytes"
	"context"
	"github.com/gorilla/websocket"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A looping image sequence exercises the production encoder without a GPU or desktop.
func TestStreamAndRelease(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.jpg")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 160, 90)), nil); err != nil {
		t.Fatal(err)
	}
	f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s := &session{ctx: ctx, Config: Config{Keys: []string{"W"}, FPS: 10}}
	a := &App{live: s, file: filepath.Join(dir, "stats.json"), state: State{Stats: Stats{Seconds: map[string]int{}, Uses: map[string]int{}}}}
	events := make(chan bool, 2)
	game := &gameProcess{
		window:  func() string { return "game" },
		capture: func(string) []string { return []string{"-re", "-loop", "1", "-f", "image2", "-i", path} },
		key: func(w, k string, down bool) {
			if w == "game" && k == "W" {
				events <- down
			}
		},
	}
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		a.join(s, game, "192.168.0.2", w, r)
	}))
	defer server.Close()
	c, _, e := websocket.DefaultDialer.Dial("ws"+server.URL[4:], http.Header{"Origin": {server.URL}})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	c.WriteMessage(1, nil)
	if _, _, e = c.ReadMessage(); e != nil {
		t.Fatal(e)
	}
	if _, b, e := c.ReadMessage(); e != nil || !bytes.Contains(b, []byte("mjpeg")) {
		t.Fatalf("encoder: %s %v", b, e)
	}
	_, b, e := c.ReadMessage()
	if e != nil {
		t.Fatal(e)
	}
	im, e := jpeg.Decode(bytes.NewReader(b))
	if e != nil || im.Bounds().Dx() != 160 {
		t.Fatalf("frame decode failed %v %q", e, b[:min(80, len(b))])
	}
	// Fill the two-frame budget. Input must still work while video is paused.
	if _, _, e := c.ReadMessage(); e != nil {
		t.Fatal(e)
	}
	c.WriteMessage(1, []byte("1"))
	for _, down := range []bool{true, false} {
		select {
		case got := <-events:
			if got != down {
				t.Fatal(got)
			}
		case <-ctx.Done():
			t.Fatal("missing input event")
		}
		c.Close()
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("stream did not stop")
	}
	if len(s.queue) != 0 || len(a.state.Uses) != 1 {
		t.Fatal("history or cleanup failed")
	}
}

// Hosted Linux runners lack a GPU. Selecting hardware must still produce frames.
func TestNoHardwareFallback(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("requires a CPU-only CI runner")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	frames := make(chan videoFrame, 1)
	go encode(ctx, Config{GPU: true, Width: 960, Bitrate: 8, Quality: 6}, []string{"-re", "-f", "lavfi", "-i", "color=blue:s=320x180:r=10"}, frames)
	select {
	case f := <-frames:
		if f.codec != "mjpeg" {
			t.Fatalf("expected CPU fallback on hosted runner, got %q", f.codec)
		}
		if _, err := jpeg.Decode(bytes.NewReader(f.data)); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("no CPU fallback")
	}
}
