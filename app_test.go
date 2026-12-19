package main

import (
	"context"
	"github.com/gorilla/websocket"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocal(t *testing.T) {
	ip, n, _ := net.ParseCIDR("192.168.2.8/24")
	n.IP = ip
	s := session{Config: Config{Port: 9000}, nets: []*net.IPNet{n}}
	for _, tc := range []struct {
		ip, h string
		want  bool
	}{
		{"192.168.2.42", "192.168.2.8:9000", true},
		{"192.168.3.42", "192.168.2.8:9000", false},
		{"192.168.2.42", "example.org:9000", false},
		{"8.8.8.8", "192.168.2.8:9000", false},
	} {
		if s.accept(tc.ip, tc.h) != tc.want {
			t.Error(tc)
		}
	}
}
func TestKeys(t *testing.T) {
	for _, k := range []string{"Ctrl", "Win", "Alt", "F4", "Escape", "A B", ";", ""} {
		if allowed(k) {
			t.Error(k)
		}
	}
	for _, k := range []string{"W", "Space", "Left"} {
		if !allowed(k) {
			t.Error(k)
		}
	}
}
func TestExclusive(t *testing.T) {
	a := App{live: &session{}}
	if err := a.Start(Config{}); err == nil || !strings.Contains(err.Error(), "Stop") {
		t.Fatal(err)
	}
}
func TestVideo(t *testing.T) {
	if n, _, _ := splitJPEG([]byte{255, 216, 1, 255}, false); n != 0 {
		t.Fatal(n)
	}
	if n, b, _ := splitJPEG([]byte{255, 216, 1, 255, 217, 255}, false); n != 5 || len(b) != 5 {
		t.Fatal(n)
	}
}
func TestQueue(t *testing.T) {
	s := &session{ctx: context.Background(), Config: Config{Password: "a test password", Domain: "example.org"}}
	a := App{live: s, file: filepath.Join(t.TempDir(), "stats"), state: State{Stats: Stats{Blocked: map[string]bool{}}}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.join(s, &gameProcess{window: func() string { return "" }}, r.URL.Path[1:], w, r)
	}))
	defer server.Close()
	dial := func(ip, p string) *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial("ws"+server.URL[4:]+"/"+ip, http.Header{"Origin": {"https" + server.URL[4:]}})
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(7 * time.Second))
		c.WriteMessage(1, []byte(p))
		t.Cleanup(func() { c.Close() })
		return c
	}
	read := func(c *websocket.Conn, want string) {
		_, b, e := c.ReadMessage()
		if e != nil || !strings.Contains(string(b), want) {
			t.Fatalf("%s %v", b, e)
		}
	}
	read(dial("10.0.0.1", "bad"), "Incorrect")
	first := dial("10.0.0.1", s.Password)
	read(first, `"position":0`)
	second := dial("10.0.0.2", s.Password)
	read(second, `"position":1`)
	a.Block("10.0.0.1", true)
	read(second, `"position":0`)
}
