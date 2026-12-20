//go:build windows || linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	e "github.com/hajimehoshi/ebiten/v2"
	sound "github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os/exec"
	"sync"
	"time"
)

type stereo struct {
	sync.Mutex
	data   []byte
	primed bool
	target int
}

func (s *stereo) push(data []byte) {
	s.Lock()
	defer s.Unlock()
	s.data = append(s.data, data...)
	if len(s.data) > s.target+48000 {
		s.data = s.data[len(s.data)-s.target:]
	}
}
func (s *stereo) Read(dst []byte) (int, error) {
	s.Lock()
	defer s.Unlock()
	clear(dst)
	if !s.primed && len(s.data) >= s.target {
		s.primed = true
	}
	if s.primed {
		n := copy(dst, s.data)
		s.data = s.data[n:]
		if n < len(dst) {
			s.primed = false
		}
	}
	return len(dst), nil
}

type notice struct {
	Gamepad                                bool
	Position                               *int
	Keys                                   []string
	PlaySeconds, AudioBuffer               int
	Windows, Mouse, UDP, Pong, AudioFailed bool
	Focused                                *bool
	Error, Encoder, Capture                string
}
type gameView struct {
	audioFailed                       bool
	gamepad                           bool
	lastPad                           padState
	ws                                *websocket.Conn
	frames                            chan decoded
	notices                           chan notice
	failed                            chan struct{}
	pcm                               *stereo
	music                             *sound.Player
	texture                           *e.Image
	pixels                            *image.RGBA
	keys                              map[e.Key]string
	held                              map[string]bool
	mapped                            []string
	mouse                             pointer
	allowMouse, windows, focused, udp bool
	label, codec, address             string
	drawn, fps, ms                    int
	expires, ping                     time.Time
}

func runNative(cfg launchPlayer) error {
	c, _, err := websocket.DefaultDialer.Dial(cfg.Socket, nil)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetReadLimit(9 << 20)
	g := &gameView{ws: c, frames: make(chan decoded, 1), notices: make(chan notice, 32), failed: make(chan struct{}, 1), label: "Connecting...", address: cfg.Address, focused: true, held: map[string]bool{}, pcm: &stereo{target: 19200}}
	g.keys = map[e.Key]string{e.KeySpace: "Space", e.KeyEnter: "Return", e.KeyTab: "Tab", e.KeyEscape: "Escape", e.KeyBackspace: "BackSpace", e.KeyArrowUp: "Up", e.KeyArrowDown: "Down", e.KeyArrowLeft: "Left", e.KeyArrowRight: "Right", e.KeyShift: "Shift"}
	for i := range 26 {
		g.keys[e.KeyA+e.Key(i)] = string(rune('A' + i))
	}
	for i := range 10 {
		g.keys[e.KeyDigit0+e.Key(i)] = fmt.Sprint(i)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	compressed := make(chan []byte, 1)
	go decodeNative(ctx, compressed, g.frames, g.failed)
	g.send(cfg.Password)
	g.send("rtc")
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		g.send("gpu")
	}
	go g.read(ctx, compressed)
	e.SetWindowSize(1152, 648)
	e.SetWindowResizingMode(e.WindowResizingModeEnabled)
	e.SetWindowTitle("Mineute " + version + "  |  F11 fullscreen  ·  F8 focus game  ·  F9 maximize  ·  F10 restore")
	if icon, err := png.Decode(bytes.NewReader(appIcon)); err == nil {
		e.SetWindowIcon([]image.Image{icon})
	}
	e.SetTPS(240)
	e.SetRunnableOnUnfocused(true)
	return e.RunGame(g)
}
func (g *gameView) send(msg any) {
	g.ws.SetWriteDeadline(time.Now().Add(time.Second))
	if s, ok := msg.(string); ok {
		g.ws.WriteMessage(1, []byte(s))
	} else {
		g.ws.WriteJSON(msg)
	}
}
func (g *gameView) read(ctx context.Context, in chan []byte) {
	defer close(g.notices)
	var r reassembly
	for {
		kind, b, err := g.ws.ReadMessage()
		if err != nil {
			return
		}
		if kind == 1 {
			var n notice
			if json.Unmarshal(b, &n) != nil {
				return
			}
			if n.AudioBuffer >= 60 && n.AudioBuffer <= 160 {
				g.pcm.Lock()
				g.pcm.target = n.AudioBuffer * 192
				g.pcm.Unlock()
			}
			select {
			case g.notices <- n:
			case <-ctx.Done():
				return
			}
			continue
		}
		if len(b) == 0 {
			continue
		}
		switch b[0] {
		case 0:
			if len(b) == 3841 {
				g.pcm.push(b[1:])
			}
			continue
		case 4:
			b = r.add(b[1:])
		case 3:
			if len(b) < 10 {
				return
			}
			if !r.fresh(int64(binary.BigEndian.Uint64(b[1:]))) {
				b = nil
			} else {
				b = b[9:]
			}
			select {
			case g.notices <- notice{Encoder: "ack"}:
			case <-ctx.Done():
				return
			}
		default:
			select {
			case g.notices <- notice{Encoder: "ack"}:
			case <-ctx.Done():
				return
			}
		}
		if len(b) > 0 {
			select {
			case <-in:
			default:
			}
			in <- b
		}
	}
}
func (g *gameView) handle(n notice) error {
	if n.AudioFailed {
		g.audioFailed = true
	}
	if n.Error != "" {
		return errors.New(n.Error)
	}
	if n.Position != nil {
		g.gamepad = n.Gamepad
		g.mapped = n.Keys
		g.allowMouse = n.Mouse
		g.windows = n.Windows
		g.label = "Waiting for game window..."
		if *n.Position > 0 {
			g.label = fmt.Sprintf("You are number %d in line. Please wait...", *n.Position)
		}
	}
	if n.PlaySeconds > 0 {
		g.expires = time.Now().Add(time.Duration(n.PlaySeconds) * time.Second)
	}
	if n.Focused != nil {
		g.focused = *n.Focused
	}
	if n.Encoder == "ack" {
		g.send("ack")
	} else if n.Encoder != "" {
		g.codec = n.Capture + " / " + n.Encoder
	}
	if n.Pong {
		g.ms = int(time.Since(g.ping).Milliseconds())
		g.udp = n.UDP
	}
	return nil
}
func (g *gameView) Update() error {
	for i := 0; i < 32; i++ {
		select {
		case n, ok := <-g.notices:
			if !ok {
				return errors.New("Disconnected")
			}
			if err := g.handle(n); err != nil {
				return err
			}
		case <-g.failed:
			g.send("cpu")
		default:
			i = 32
		}
	}
	if g.music == nil {
		g.pcm.Lock()
		start := len(g.pcm.data) > 0
		g.pcm.Unlock()
		if start {
			ac := sound.CurrentContext()
			if ac == nil {
				ac = sound.NewContext(48000)
			}
			if p, err := ac.NewPlayer(g.pcm); err == nil {
				g.music = p
				p.SetBufferSize(20 * time.Millisecond)
				p.Play()
			}
		}
	}
	if time.Since(g.ping) >= time.Second {
		g.ping = time.Now()
		g.fps = g.drawn
		g.drawn = 0
		g.send(fmt.Sprintf("report:%d", g.fps))
		g.send("256")
	}
	if inpututil.IsKeyJustPressed(e.KeyF11) {
		e.SetFullscreen(!e.IsFullscreen())
	}
	if g.texture != nil {
		g.controls()
	}
	return nil
}
func (g *gameView) controls() {
	active := e.IsFocused() && !e.IsKeyPressed(e.KeyMeta) && !e.IsKeyPressed(e.KeyControl) && !e.IsKeyPressed(e.KeyAlt)
	if active && g.windows {
		for k, a := range map[e.Key]string{e.KeyF8: "focus", e.KeyF9: "maximize", e.KeyF10: "restore", e.KeyF7: "minimize"} {
			if inpututil.IsKeyJustPressed(k) {
				g.send(inputEvent{Window: a})
			}
		}
	}
	padKeys := map[string]bool{}
	ids := e.AppendGamepadIDs(nil)
	if g.gamepad {
		var p padState
		if active && len(ids) > 0 {
			id := ids[0]
			for i := range 16 {
				if e.IsStandardGamepadButtonPressed(id, e.StandardGamepadButton(i)) {
					p.Buttons |= 1 << i
				}
			}
			for i := range p.Axes {
				p.Axes[i] = int16(e.StandardGamepadAxisValue(id, e.StandardGamepadAxis(i)) * 32767)
			}
			for i := range p.Triggers {
				p.Triggers[i] = uint8(e.StandardGamepadButtonValue(id, e.StandardGamepadButton(i+6)) * 255)
			}
		}
		if !g.focused {
			p = padState{}
		}
		if p != g.lastPad {
			g.send(inputEvent{Pad: &p})
			g.lastPad = p
		}
	} else if active && len(ids) > 0 && len(g.mapped) == 8 {
		id := ids[0]
		for i, b := range []e.StandardGamepadButton{e.StandardGamepadButtonLeftTop, e.StandardGamepadButtonLeftLeft, e.StandardGamepadButtonLeftBottom, e.StandardGamepadButtonLeftRight, 0, 1, 2, 3} {
			padKeys[g.mapped[i]] = e.IsStandardGamepadButtonPressed(id, b)
		}
		x, y := e.StandardGamepadAxisValue(id, 0), e.StandardGamepadAxisValue(id, 1)
		for i, pressed := range []bool{y < -0.45, x < -0.45, y > .45, x > .45} {
			if pressed {
				padKeys[g.mapped[i]] = true
			}
		}
	}
	for code, key := range g.keys {
		down := active && (e.IsKeyPressed(code) || padKeys[key])
		if g.held[key] != down {
			g.send(inputEvent{Key: key, Down: down})
			g.held[key] = down
		}
	}
	if !g.allowMouse {
		return
	}
	x, y := e.CursorPosition()
	w, h := g.texture.Bounds().Dx(), g.texture.Bounds().Dy()
	p := pointer{X: min(1, max(0, float64(x)/float64(w))), Y: min(1, max(0, float64(y)/float64(h)))}
	if active {
		if e.IsMouseButtonPressed(e.MouseButtonLeft) {
			p.Buttons |= 1
		}
		if e.IsMouseButtonPressed(e.MouseButtonRight) {
			p.Buttons |= 2
		}
		if e.IsMouseButtonPressed(e.MouseButtonMiddle) {
			p.Buttons |= 4
		}
		_, wheel := e.Wheel()
		if wheel != 0 {
			p.Wheel = int(math.Copysign(1, wheel))
		}
	} else {
		p.X = g.mouse.X
		p.Y = g.mouse.Y
	}
	if p != g.mouse || p.Wheel != 0 {
		g.send(inputEvent{Mouse: &p})
		p.Wheel = 0
		g.mouse = p
	}
}
func (g *gameView) Layout(w, h int) (int, int) {
	if g.texture != nil {
		return g.texture.Bounds().Dx(), g.texture.Bounds().Dy()
	}
	return max(w, 1), max(h, 1)
}

// FFmpeg's 24-bit bitmaps decode to tightly packed, premultiplied RGBA.
// Reuse that backing array for the upload. JPEG and padded rows need conversion.
func (g *gameView) uploadPixels(src image.Image) []byte {
	b := src.Bounds()
	if rgba, ok := src.(*image.RGBA); ok && rgba.Stride == 4*b.Dx() {
		return rgba.Pix[:rgba.Stride*b.Dy()]
	}
	if g.pixels == nil || g.pixels.Bounds() != b {
		g.pixels = image.NewRGBA(b)
	}
	draw.Draw(g.pixels, b, src, b.Min, draw.Src)
	return g.pixels.Pix
}

func (g *gameView) Draw(screen *e.Image) {
	select {
	case f := <-g.frames:
		b := f.image.Bounds()
		if g.texture == nil || g.texture.Bounds() != b {
			if g.texture != nil {
				g.texture.Deallocate()
			}
			g.texture = e.NewImage(b.Dx(), b.Dy())
			g.pixels = nil
		}
		g.texture.WritePixels(g.uploadPixels(f.image))
		g.drawn++
	default:
	}
	if g.texture == nil {
		ebitenutil.DebugPrintAt(screen, g.label, 24, 24)
		return
	}
	screen.DrawImage(g.texture, nil)
	mode := "TCP"
	if g.udp {
		mode = "WebRTC UDP"
	}
	label := fmt.Sprintf("%d FPS  %d ms  %s  %s  %s", g.fps, g.ms, mode, g.codec, g.address)
	if !g.expires.IsZero() {
		label += "  " + time.Until(g.expires).Round(time.Second).String() + " left"
	}
	if g.audioFailed {
		label += " | Audio capture failed"
	}
	if !g.focused {
		label += "  | Game input paused"
	}
	ebitenutil.DebugPrintAt(screen, label, 8, 8)
}
