package main

import (
	"context"
	"image"
	"image/jpeg"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Package CI runs this after building the actual webview bundle. All HTTP
// endpoints use a temporary loopback listener and a generated image.
func TestBuiltPlayer(t *testing.T) {
	if os.Getenv("MINEUTE_LIVE") != "1" {
		t.Skip("requires packaged frontend and Chrome")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.jpg")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 320, 180)), nil); e != nil {
		t.Fatal(e)
	}
	f.Close()
	s := &session{ctx: ctx, Config: Config{Keys: []string{"W", "A", "S", "D", "Space", "Q", "E", "R"}, FPS: 30, Bitrate: 12}}
	a := &App{ctx: ctx, live: s, file: filepath.Join(dir, "history.json"), state: State{Stats: Stats{Uses: map[string]int{}, Seconds: map[string]int{}}}}
	events := make(chan string, 16)
	game := &gameProcess{
		window:  func() string { return "fixture" },
		capture: func(string) []string { return []string{"-re", "-loop", "1", "-f", "image2", "-i", path} },
		nativeKey: func(w, k string, d bool) bool {
			if !d {
				k = "-" + k
			}
			events <- k
			return true
		},
	}
	root, _ := fs.Sub(assets, "frontend/dist")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(root)))
	mux.HandleFunc("/play", func(w http.ResponseWriter, r *http.Request) { a.join(s, game, "127.0.0.1", w, r) })
	mux.HandleFunc("/bridge", func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{}
		ui, e := up.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer ui.Close()
		playDesktop(ctx, ui, "http://"+r.Host, "ws://"+r.Host+"/play")
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	cmd := exec.CommandContext(ctx, "node", "frontend/live.test.mjs", server.URL)
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("%v %s", e, out)
	}
	var keys []string
	for len(events) > 0 {
		keys = append(keys, <-events)
	}
	if strings.Join(keys, ",") != "W,-W,Escape,-Escape,W,-W,Escape,-Escape" {
		t.Fatal(keys)
	}
}
