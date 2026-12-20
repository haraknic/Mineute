package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Stats struct {
	Recent  []string
	Blocked map[string]bool
	Uses    map[string]int
	Seconds map[string]int
}
type State struct {
	Stats
	Platform, Address, Error, Version string
}
type App struct {
	playing bool
	updates updater
	ctx     context.Context
	mu      sync.Mutex
	state   State
	file    string
	live    *session
}
type Config struct {
	Gamepad                                                 bool
	Playtime                                                int
	SoftwareAVC                                             bool
	uploadNV12                                              bool
	legacyAMF                                               bool
	systemTransfer                                          bool
	DisableRTC, DisableAdaptive, MessageKeys, LegacyCapture bool
	AudioBuffer                                             int
	SyncCursor                                              bool
	Path, Password, Domain, Audio                           string
	Port, FPS, Width, Quality, Bitrate                      int
	GPU, DisableMouse, DisableWindow                        bool
	Keys                                                    []string
}
type session struct {
	pad      *virtualPad
	used     map[string]time.Duration
	attempts int
	interval time.Time
	Config
	ctx    context.Context
	cancel context.CancelFunc
	server *http.Server
	queue  []*guest
	nets   []*net.IPNet
}

func NewApp() *App {
	a := &App{}
	d, err := os.UserConfigDir()
	if err == nil {
		a.file = filepath.Join(d, "Mineute", "history.json")
		b, _ := os.ReadFile(a.file)
		json.Unmarshal(b, &a.state.Stats)
	}
	a.state.Version = version
	a.state.Platform = runtime.GOOS
	if a.state.Blocked == nil {
		a.state.Blocked = map[string]bool{}
	}
	if a.state.Uses == nil {
		a.state.Uses = map[string]int{}
	}
	if a.state.Seconds == nil {
		a.state.Seconds = map[string]int{}
	}
	return a
}
func (a *App) save() {
	b, _ := json.Marshal(a.state.Stats)
	if os.MkdirAll(filepath.Dir(a.file), 0700) != nil || os.WriteFile(a.file, b, 0600) != nil {
		a.state.Error = "Could not save history and blocks"
	}
}
func (a *App) startup(c context.Context) { a.ctx = c }
func (a *App) Status() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, _ := json.Marshal(a.state)
	var copy State
	json.Unmarshal(b, &copy)
	return copy
}
func (a *App) Block(ip string, on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if net.ParseIP(ip) == nil {
		return
	}
	if on {
		a.state.Blocked[ip] = true
		if a.live != nil {
			for _, g := range a.live.queue {
				if g.ip == ip {
					g.conn.Close()
				}
			}
		}
	} else {
		delete(a.state.Blocked, ip)
	}
	a.save()
}
func (a *App) Pick() (string, error) {
	return wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "Choose a trusted game executable"})
}
func (a *App) Stop() { a.mu.Lock(); defer a.mu.Unlock(); a.stop() }
func (a *App) stop() {
	if s := a.live; s != nil {
		s.cancel()
		s.pad.close()
		s.server.Close()
		for _, g := range s.queue {
			g.conn.Close()
		}
		a.live = nil
		a.state.Address = ""
	}
}
func localNets() []*net.IPNet {
	var out []*net.IPNet
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			out = append(out, n)
		}
	}
	return out
}
func (a *App) Start(c Config) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.updates.applying {
		return errors.New("Restarting for an update")
	}
	if c.AudioBuffer != 60 && c.AudioBuffer != 160 {
		c.AudioBuffer = 100
	}
	if a.live != nil {
		return errors.New("Stop the current Mineute first")
	}
	if !validPlaytime(c.Playtime) {
		return errors.New("Unsupported playtime limit")
	}
	if len(c.Keys) != 8 || c.Port < 1024 || c.Port > 65535 || c.FPS < 10 || c.FPS > 120 {
		return errors.New("Check port, frame rate and controls")
	}
	if (c.Width != 960 && c.Width != 1280 && c.Width != 1920) || c.Quality < 3 || c.Quality > 15 || c.Bitrate < 2 || c.Bitrate > 60 {
		return errors.New("Invalid encoder settings")
	}
	for _, k := range c.Keys {
		if !allowed(k) {
			return errors.New("Unsupported key")
		}
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return errors.New("Install FFmpeg and add it to PATH first")
	}
	if !filepath.IsAbs(c.Path) || runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(c.Path), ".exe") {
		return errors.New("Choose a game executable")
	}
	s := &session{Config: c, nets: localNets()}
	var cert tls.Certificate
	var err error
	var addresses []string
	port := fmt.Sprintf(":%d", c.Port)
	if c.Domain != "" {
		if len(c.Password) < 12 {
			return errors.New("Use at least 12 characters")
		}
		cert, err = tls.LoadX509KeyPair(os.Getenv("MINEUTE_CERT"), os.Getenv("MINEUTE_KEY"))
		if err != nil {
			return fmt.Errorf("Set MINEUTE_CERT and MINEUTE_KEY to TLS certificate and key paths: %w", err)
		}
		if err = cert.Leaf.VerifyHostname(c.Domain); err != nil {
			return err
		}
		addresses = []string{"https://" + c.Domain + port}
	} else {
		for _, n := range s.nets {
			addresses = append(addresses, "http://"+n.IP.String()+port)
		}
		if len(addresses) == 0 {
			return errors.New("No private IPv4 network found")
		}
	}
	l, err := net.Listen("tcp4", port)
	if err != nil {
		return err
	}
	s.ctx, s.cancel = context.WithCancel(a.ctx)
	if c.Gamepad {
		s.pad, err = openPad()
		if err != nil {
			s.cancel()
			l.Close()
			return err
		}
	}
	game, err := launch(s.ctx, c.Path)
	if err != nil {
		s.cancel()
		s.pad.close()
		l.Close()
		return err
	}
	if c.MessageKeys {
		game.nativeKey = nil
	}
	root, _ := fs.Sub(assets, "frontend/dist")
	files := http.FileServer(http.FS(root))
	s.server = &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		a.mu.Lock()
		blocked := a.state.Blocked[ip]
		a.mu.Unlock()
		if blocked || !s.accept(ip, r.Host) {
			http.Error(w, "Forbidden", 403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' ws: wss:; img-src 'self' blob: data:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		if r.URL.Path == "/play" {
			a.join(s, game, ip, w, r)
			return
		}
		files.ServeHTTP(w, r)
	})}
	if c.Domain != "" {
		l = tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	}
	a.live = s
	a.state.Address = strings.Join(addresses, "  ")
	a.state.Error = ""
	go s.server.Serve(l)
	go func() {
		err := game.wait()
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.live == s {
			a.stop()
			if err != nil {
				a.state.Error = err.Error()
			}
		}
	}()
	return nil
}
func (s *session) accept(ip, host string) bool {
	h, p, e := net.SplitHostPort(host)
	if e != nil || p != fmt.Sprint(s.Port) {
		return false
	}
	if s.Domain != "" {
		return strings.EqualFold(h, s.Domain)
	}
	for _, n := range s.nets {
		if n.IP.String() == h && n.Contains(net.ParseIP(ip)) && net.ParseIP(ip).IsPrivate() {
			return true
		}
	}
	return false
}
func allowed(k string) bool {
	return len(k) == 1 && k[0] >= 'A' && k[0] <= 'Z' || k == "Space" || k == "Up" || k == "Down" || k == "Left" || k == "Right"
}
