package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"github.com/gorilla/websocket"
	"io"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"time"
)

type gameProcess struct {
	wait    func() error
	window  func() string
	key     func(string, string, bool)
	capture func(string) []string
}
type guest struct {
	ip   string
	conn *websocket.Conn
}

func (a *App) join(s *session, game *gameProcess, ip string, w http.ResponseWriter, r *http.Request) {
	scheme := "http"
	if s.Domain != "" {
		scheme = "https"
	}
	if r.Header.Get("Origin") != scheme+"://"+r.Host {
		http.Error(w, "Invalid origin", 403)
		return
	}
	up := websocket.Upgrader{}
	c, e := up.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	defer c.Close()
	if s.Domain != "" {
		a.mu.Lock()
		now := time.Now()
		if now.Sub(s.interval) >= time.Minute {
			s.interval = now
			s.attempts = 0
		}
		s.attempts++
		limited := s.attempts > 30
		a.mu.Unlock()
		if limited {
			c.WriteJSON(map[string]string{"error": "Too many connections. Wait one minute."})
			return
		}
	}
	c.SetReadLimit(512)
	c.SetReadDeadline(time.Now().Add(8 * time.Second))
	_, pw, e := c.ReadMessage()
	if e != nil {
		return
	}
	x, y := sha256.Sum256(pw), sha256.Sum256([]byte(s.Password))
	if s.Domain != "" && subtle.ConstantTimeCompare(x[:], y[:]) != 1 {
		time.Sleep(time.Second)
		c.WriteJSON(map[string]any{"error": "Incorrect password"})
		return
	}
	g := &guest{ip, c}
	a.mu.Lock()
	if a.live != s || a.state.Blocked[ip] || len(s.queue) >= 32 {
		a.mu.Unlock()
		return
	}
	s.queue = append(s.queue, g)
	a.mu.Unlock()
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	inputs := make(chan int, 2)
	go func() {
		defer cancel()
		for {
			c.SetReadDeadline(time.Now().Add(12 * time.Second))
			_, b, err := c.ReadMessage()
			if err != nil {
				return
			}
			n, err := strconv.Atoi(string(b))
			if err != nil || n < 0 || n > 256 {
				return
			}
			select {
			case inputs <- n:
			case <-ctx.Done():
				return
			}
		}
	}()
	var start time.Time
	var window string
	held := 0
	apply := func(mask int) {
		for i, k := range s.Keys {
			if (held^mask)&(1<<i) != 0 {
				game.key(window, k, mask&(1<<i) != 0)
			}
		}
		held = mask
	}
	defer func() {
		apply(0)
		a.mu.Lock()
		defer a.mu.Unlock()
		s.queue = slices.DeleteFunc(s.queue, func(q *guest) bool { return q == g })
		if !start.IsZero() {
			a.state.Seconds[start.Format("2006-01-02")] += int(time.Since(start).Seconds())
			a.save()
		}
	}()
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	var frames chan []byte
	var sound chan []byte
	pos := -1
	for {
		c.SetWriteDeadline(time.Now().Add(4 * time.Second))
		select {
		case <-ctx.Done():
			return
		case n := <-inputs:
			if n == 256 {
				if c.WriteJSON(map[string]bool{"pong": true}) != nil {
					return
				}
			} else if !start.IsZero() {
				apply(n)
			}
		case <-tick.C:
			if frames != nil {
				if game.window() != window {
					return
				}
				continue
			}
			a.mu.Lock()
			i := slices.Index(s.queue, g)
			a.mu.Unlock()
			if i != pos {
				pos = i
				if c.WriteJSON(map[string]any{"position": pos, "keys": s.Keys}) != nil {
					return
				}
			}
			if i != 0 {
				continue
			}
			window = game.window()
			if window == "" {
				continue
			}
			frames = make(chan []byte, 1)
			go video(ctx, append([]string{"-framerate", fmt.Sprint(s.FPS)}, game.capture(window)...), frames)
			if s.Audio != "" {
				sound = make(chan []byte, 5)
				go audio(ctx, s.Audio, sound)
			}
		case frame, ok := <-frames:
			if !ok {
				c.WriteJSON(map[string]string{"error": "Capture stopped. Check FFmpeg and windowed mode."})
				return
			}
			if start.IsZero() {
				start = time.Now()
				a.mu.Lock()
				a.state.Uses[start.Format("2006-01-02")]++
				recent := append([]string{ip}, a.state.Recent...)
				a.state.Recent = recent[:min(40, len(recent))]
				a.save()
				a.mu.Unlock()
			}
			if c.WriteMessage(websocket.BinaryMessage, frame) != nil {
				return
			}
		case pcm := <-sound:
			if c.WriteMessage(websocket.BinaryMessage, pcm) != nil {
				return
			}
		}
	}
}
func splitJPEG(b []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.Index(b, []byte{255, 217}); i >= 0 {
		return i + 2, b[:i+2], nil
	}
	return 0, nil, nil
}
func video(ctx context.Context, args []string, out chan []byte) {
	defer close(out)

	cmd := exec.CommandContext(ctx, "ffmpeg", append(args, "-vf", "scale=w='min(1280,iw)':h=-2", "-q:v", "6", "-f", "image2pipe", "-vcodec", "mjpeg", "pipe:1")...)
	quiet(cmd)
	pipe, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		return
	}
	defer cmd.Wait()
	defer cmd.Process.Kill()
	scan := bufio.NewScanner(pipe)
	scan.Buffer(nil, 8<<20)
	scan.Split(splitJPEG)
	for scan.Scan() {
		select {
		case out <- bytes.Clone(scan.Bytes()):
		default:
		}
	}
}
func audio(ctx context.Context, device string, out chan []byte) {
	cmd := exec.CommandContext(ctx, "ffmpeg", append(audioArgs(device), "-ac", "2", "-ar", "48000", "-f", "s16le", "pipe:1")...)
	quiet(cmd)
	p, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		return
	}
	defer cmd.Wait()
	for {
		b := make([]byte, 3841)
		if _, e := io.ReadFull(p, b[1:]); e != nil {
			return
		}
		select {
		case out <- b:
		default:
		}
	}
}
