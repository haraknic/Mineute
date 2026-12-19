package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"io"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"time"
)

type gameProcess struct {
	refocus   func(string)
	nativeKey func(string, string, bool) bool
	focused   func(string) bool
	mouse     func(string, pointer, pointer)
	manage    func(string, string)
	wait      func() error
	window    func() string
	key       func(string, string, bool)
	capture   func(string) []string
}

func validPlaytime(n int) bool {
	switch n {
	case 0, 1, 5, 10, 15, 30, 60, 90, 120, 360:
		return true
	}
	return false
}
func (s *session) remaining(ip string) time.Duration {
	return time.Duration(s.Playtime)*time.Minute - s.used[ip]
}
func (s *session) charge(ip string, d time.Duration) {
	if s.Playtime == 0 {
		return
	}
	if s.used == nil {
		s.used = map[string]time.Duration{}
	}
	s.used[ip] += d
}

const expired = "Playtime used up for this IP on this Mineute."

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
	if s.Playtime != 0 && s.remaining(ip) <= 0 {
		a.mu.Unlock()
		c.WriteJSON(map[string]string{"error": expired})
		return
	}
	s.queue = append(s.queue, g)
	a.mu.Unlock()
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	ctrl := controls{pad: s.pad, game: game, cfg: s.Config, held: map[string]bool{}, resized: make(chan struct{}, 1)}
	ping := make(chan struct{}, 1)
	var canGPU, wantsUDP atomic.Bool
	c.SetReadLimit(32768)
	answers := make(chan string, 1)
	reports := make(chan int, 1)
	disableUDP := make(chan struct{}, 1)
	var link *videoLink
	defer func() { link.close() }()
	var negotiated, answered bool

	ceiling := s.Bitrate
	if !s.GPU {
		ceiling = max(ceiling, 80)
	}
	rate := rateControl{rate: ceiling, ceiling: ceiling}
	var reportTime time.Time
	silentReports := 0
	var canSend bool
	var lastFocus *bool
	var outstanding atomic.Int32
	fallback := make(chan struct{}, 1)
	go func() {
		defer cancel()
		for {
			c.SetReadDeadline(time.Now().Add(12 * time.Second))
			_, b, err := c.ReadMessage()
			if err != nil {
				return
			}
			msg := string(b)
			if strings.HasPrefix(msg, "answer:") {
				select {
				case answers <- msg[7:]:
				default:
				}
				continue
			}
			if strings.HasPrefix(msg, "report:") {
				n, e := strconv.Atoi(msg[7:])
				if e == nil && n >= 0 && n <= 500 {
					select {
					case reports <- n:
					default:
					}
				}
				continue
			}
			if len(b) > 512 {
				return
			}
			switch msg {
			case "rtc":
				wantsUDP.Store(true)
			case "tcp":
				select {
				case disableUDP <- struct{}{}:
				default:
				}
			case "256":
				select {
				case ping <- struct{}{}:
				default:
				}
			case "ack":
				for n := outstanding.Load(); n > 0; n = outstanding.Load() {
					if outstanding.CompareAndSwap(n, n-1) {
						break
					}
				}
			case "gpu":
				canGPU.Store(true)
			case "cpu":
				canGPU.Store(false)
				select {
				case fallback <- struct{}{}:
				default:
				}
			default:
				if !ctrl.receive(b) {
					return
				}
			}
		}
	}()
	var start time.Time
	var expires <-chan time.Time
	var limit time.Duration
	var until time.Time
	var window string
	defer func() {
		ctrl.release()
		a.mu.Lock()
		defer a.mu.Unlock()
		s.queue = slices.DeleteFunc(s.queue, func(q *guest) bool { return q == g })
		if !start.IsZero() {
			s.charge(ip, time.Since(start))
			a.state.Seconds[start.Format("2006-01-02")] += int(time.Since(start).Seconds())
			a.save()
		}
	}()
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	var frames chan videoFrame
	var stopCapture context.CancelFunc
	var codec string
	var restart <-chan time.Time
	var paused bool
	startCapture := func() {
		if stopCapture != nil {
			stopCapture()
		}
		captureCtx, stop := context.WithCancel(ctx)
		stopCapture = stop
		codec = ""
		outstanding.Store(0)
		cfg := s.Config
		cfg.GPU = cfg.GPU && canGPU.Load()
		if cfg.GPU && !s.DisableAdaptive {
			cfg.Bitrate = min(cfg.Bitrate, rate.rate)
		}
		frames = make(chan videoFrame, 1)
		go encode(captureCtx, cfg, append([]string{"-framerate", fmt.Sprint(s.FPS)}, game.capture(window)...), frames)
	}
	var sound chan []byte
	pos := -1
	for {
		c.SetWriteDeadline(time.Now().Add(4 * time.Second))
		select {
		case <-ctx.Done():
			return
		case <-expires:
			c.WriteJSON(map[string]string{"error": expired})
			return
		case <-disableUDP:
			link.close()
			link = nil
			negotiated = true
			canSend = false
		case answer := <-answers:
			if link != nil && !answered {
				answered = true
				if link.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer}) != nil {
					link.close()
					link = nil
				}
			}
		case shown := <-reports:
			if !reportTime.IsZero() && time.Since(reportTime) > 700*time.Millisecond {
				if link.open() && rate.sent >= 5 && shown == 0 {
					silentReports++
				} else {
					silentReports = 0
				}
				if silentReports >= 2 {
					link.close()
					link = nil
					negotiated = true
				}
				rate.received = shown
				if !s.DisableAdaptive {
					rate.adjust()
				}
				reportTime = time.Now()
			}
		case <-ping:
			if c.WriteJSON(map[string]any{"pong": true, "udp": link.open(), "mbps": rate.rate}) != nil {
				return
			}
		case <-fallback:
			if frames != nil && codec != "mjpeg" && codec != "" {
				startCapture()
			}
		case <-ctrl.resized:
			ctrl.mu.Lock()
			paused = ctrl.minimized
			ctrl.mu.Unlock()
			stopCapture()
			frames = nil
			restart = nil
			if !paused {
				restart = time.After(350 * time.Millisecond)
			}
		case <-restart:
			restart = nil
			startCapture()
		case <-tick.C:
			if window != "" && game.focused != nil {
				ok := game.focused(window)
				if !ok {
					ctrl.lostFocus()
					if game.refocus != nil && !paused && !start.IsZero() && (until.IsZero() || time.Now().Before(until)) {
						game.refocus(window)
					}
				}
				if lastFocus == nil || ok != *lastFocus {
					lastFocus = &ok
					if c.WriteJSON(map[string]bool{"focused": ok}) != nil {
						return
					}
				}
			}
			if pos == 0 && !negotiated && wantsUDP.Load() && !s.DisableRTC {
				negotiated = true
				l, sdp, err := offerVideo(ctx, ip)
				if err == nil {
					link = l
					if c.WriteJSON(map[string]string{"offer": sdp}) != nil {
						return
					}
				}
			}
			if restart != nil || paused {
				continue
			}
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
				if c.WriteJSON(map[string]any{"gamepad": s.pad != nil, "audioBuffer": s.AudioBuffer, "position": pos, "keys": s.Keys, "windows": game.manage != nil && !s.DisableWindow, "mouse": game.mouse != nil && !s.DisableMouse}) != nil {
					return
				}
			}
			if i != 0 {
				continue
			}
			if s.Playtime > 0 {
				a.mu.Lock()
				limit = s.remaining(ip)
				a.mu.Unlock()
				if limit <= 0 {
					c.WriteJSON(map[string]string{"error": expired})
					return
				}
			}
			window = game.window()
			if window == "" {
				continue
			}
			startCapture()
			if s.Audio != "" {
				sound = make(chan []byte, 12)
				go audio(ctx, s.Audio, sound)
			}
		case frame, ok := <-frames:
			if !ok {
				if restart != nil || len(ctrl.resized) > 0 {
					frames = nil
					continue
				}
				c.WriteJSON(map[string]string{"error": "Capture stopped. Check FFmpeg and windowed mode."})
				return
			}
			canSend = link.open()
			if time.Since(frame.ready) > max(20*time.Millisecond, 2*time.Second/time.Duration(s.FPS)) {
				continue
			}
			if !canSend && outstanding.Load() >= 2 {
				rate.blocked++
				continue
			}
			if start.IsZero() {
				start = time.Now()
				if limit > 0 {
					until = start.Add(limit)
					expires = time.After(limit)
					ctrl.mu.Lock()
					ctrl.expires = until
					ctrl.mu.Unlock()
					if c.WriteJSON(map[string]int{"playSeconds": int(limit.Round(time.Second) / time.Second)}) != nil {
						return
					}
				}
				ctrl.enable(window)
				a.mu.Lock()
				a.state.Uses[start.Format("2006-01-02")]++
				recent := append([]string{ip}, a.state.Recent...)
				a.state.Recent = recent[:min(40, len(recent))]
				a.save()
				a.mu.Unlock()
			}
			if frame.codec != codec {
				codec = frame.codec
				if codec == "mjpeg" && rate.ceiling < 80 {
					rate.ceiling = 80
					rate.rate = 80
				}
				if reportTime.IsZero() {
					reportTime = time.Now()
				}
				if c.WriteJSON(map[string]string{"encoder": codec, "capture": frame.capture}) != nil {
					return
				}
			}
			data := frame.data
			if codec != "mjpeg" {
				data = accessUnit(frame)
				if len(data) == 0 {
					canGPU.Store(false)
					startCapture()
					continue
				}
			}
			if !s.DisableAdaptive && !rate.allow(time.Now(), len(data)) {
				continue
			}
			rate.sent++
			if canSend {
				if !link.write(data, frame.ready) {
					rate.blocked++
				}
				continue
			}
			if wantsUDP.Load() {
				packet := make([]byte, 9+len(data))
				packet[0] = 3
				binary.BigEndian.PutUint64(packet[1:], uint64(frame.ready.UnixMilli()))
				copy(packet[9:], data)
				data = packet
			}
			outstanding.Add(1)
			if c.WriteMessage(websocket.BinaryMessage, data) != nil {
				return
			}
		case pcm, ok := <-sound:
			if !ok {
				sound = nil
				if c.WriteJSON(map[string]bool{"audioFailed": true}) != nil {
					return
				}
				continue
			}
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
func audio(ctx context.Context, device string, out chan []byte) {
	defer close(out)
	args := audioArgs(device)
	if captureAudio(ctx, args, out) || ctx.Err() != nil {
		return
	}
	// Some DirectShow drivers reject a custom buffer duration.
	if len(args) > 4 && args[2] == "-audio_buffer_size" {
		captureAudio(ctx, append(args[:2:2], args[4:]...), out)
	}
}
func captureAudio(ctx context.Context, args []string, out chan []byte) bool {
	cmd := exec.CommandContext(ctx, "ffmpeg", append(args, "-ac", "2", "-ar", "48000", "-flush_packets", "1", "-f", "s16le", "pipe:1")...)
	quiet(cmd)
	p, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		return false
	}
	defer cmd.Wait()
	started := false
	for {
		b := make([]byte, 3841)
		if _, e := io.ReadFull(p, b[1:]); e != nil {
			return started
		}
		started = true
		select {
		case out <- b:
		case <-ctx.Done():
			return true
		}
	}
}
