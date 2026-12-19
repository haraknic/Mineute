package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"github.com/pion/webrtc/v4"
	"strings"
	"testing"
	"time"
)

func TestTransport(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	link, sdp, e := offerVideo(ctx, "")
	if e != nil {
		t.Fatal(e)
	}
	defer link.close()
	pc, e := udpPeer(false, "")
	if e != nil {
		t.Fatal(e)
	}
	defer pc.Close()
	packets := make(chan []byte, 8)
	pc.OnDataChannel(func(d *webrtc.DataChannel) {
		d.OnMessage(func(m webrtc.DataChannelMessage) { packets <- m.Data })
	})
	answer, e := desktopAnswer(ctx, pc, sdp)
	if e != nil {
		t.Fatal(e)
	}
	if e = link.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer}); e != nil {
		t.Fatal(e)
	}
	for !link.open() {
		select {
		case <-ctx.Done():
			t.Fatal("UDP did not open")
		case <-time.After(20 * time.Millisecond):
		}
	}
	frame := bytes.Repeat([]byte("mineute"), 3200)
	if !link.write(frame, time.Now()) {
		t.Fatal("UDP did not send")
	}
	got := make([]byte, len(frame))
	for count := 0; count < len(frame); {
		select {
		case b := <-packets:
			if int(binary.BigEndian.Uint32(b[8:])) != len(frame) {
				t.Fatal("length")
			}
			count += copy(got[binary.BigEndian.Uint32(b[4:]):], b[20:])
		case <-ctx.Done():
			t.Fatal("UDP timed out")
		}
	}
	if !bytes.Equal(frame, got) {
		t.Fatal("frame mismatch")
	}
}
func TestAdaptive(t *testing.T) {
	r := rateControl{ceiling: 12, rate: 12, sent: 100, received: 50}
	r.adjust()
	if r.rate != 9 {
		t.Fatal(r)
	}
	for range 2 {
		r.sent = 60
		r.received = 60
		r.adjust()
	}
	if r.rate != 10 {
		t.Fatal(r)
	}
	now := time.Now()
	if !r.allow(now, 100000) || r.allow(now, 100000) || !r.allow(now.Add(time.Second), 100000) {
		t.Fatal("budget")
	}
}
func TestWGC(t *testing.T) {
	input := []string{"-framerate", "120", "-f", "gdigrab", "-i", "hwnd=432"}
	cfg := Config{FPS: 120, Bitrate: 12, Width: 1280}
	direct := strings.Join(encoderArgs(cfg, input, "h264_nvenc"), " ")
	if !strings.Contains(direct, "gfxcapture=hwnd=432:max_framerate=120") || !strings.Contains(direct, "scale_d3d11") || strings.Contains(direct, "hwdownload") {
		t.Fatal(direct)
	}
	if !strings.Contains(strings.Join(encoderArgs(cfg, input, "mjpeg"), " "), "hwdownload") {
		t.Fatal("missing CPU transfer")
	}
	cfg.systemTransfer = true
	fallback := strings.Join(encoderArgs(cfg, input, "h264_amf"), " ")
	if !strings.Contains(fallback, "hwdownload,format=bgra,scale") || !strings.Contains(fallback, "-pix_fmt nv12") || strings.Contains(fallback, "gdigrab") {
		t.Fatal(fallback)
	}
	cfg.LegacyCapture = true
	if !strings.Contains(strings.Join(encoderArgs(cfg, input, "mjpeg"), " "), "gdigrab") {
		t.Fatal("missing compatibility capture")
	}
}
func TestNativeInputRelease(t *testing.T) {
	var down []bool
	c := controls{cfg: Config{Keys: []string{"W"}}, held: map[string]bool{}, game: &gameProcess{nativeKey: func(w, k string, d bool) bool {
		if w != "game" || k != "W" {
			t.Fatal(w, k)
		}
		down = append(down, d)
		return true
	}, key: func(string, string, bool) { t.Fatal("duplicate window event") }}}
	c.enable("game")
	c.receive([]byte("1"))
	c.receive([]byte("1"))
	c.lostFocus()
	c.receive([]byte("0"))
	c.release()
	if len(down) != 2 || !down[0] || down[1] {
		t.Fatal(down)
	}
}
func TestDesktopOrigin(t *testing.T) {
	for _, bad := range []string{"http://127.0.0.1:9000", "http://example.org:9000", "https://user@example.org:9000", "http://192.168.1.2:9000/path"} {
		if _, e := desktopTarget(bad); e == nil {
			t.Fatal(bad)
		}
	}
	if target, e := desktopTarget("http://192.168.1.2:9019"); e != nil || target != "ws://192.168.1.2:9019/play" {
		t.Fatal(target, e)
	}
}
