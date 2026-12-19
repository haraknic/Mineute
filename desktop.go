package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// The desktop shell only renders local assets. A single-use loopback socket
// passes encoded bytes and controls to the native Go network client.
func desktopTarget(origin string) (string, error) {
	u, e := url.Parse(origin)
	if e != nil || u.User != nil || u.Hostname() == "" || u.Port() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.String() != origin {
		return "", errors.New("enter the host address including port")
	}
	switch u.Scheme {
	case "http":
		if ip := net.ParseIP(u.Hostname()); ip == nil || ip.To4() == nil || !ip.IsPrivate() {
			return "", errors.New("local host must be a private IPv4 address")
		}
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return "", errors.New("invalid address")
	}
	u.Path = "/play"
	return u.String(), nil
}
func (a *App) DesktopSocket(origin string) (string, error) {
	target, e := desktopTarget(origin)
	if e != nil {
		return "", e
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return "", e
	}
	token := make([]byte, 32)
	if _, e = rand.Read(token); e != nil {
		listener.Close()
		return "", e
	}
	path := "/" + hex.EncodeToString(token)
	server := &http.Server{ReadHeaderTimeout: 3 * time.Second}
	var once sync.Once
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path || r.Host != listener.Addr().String() || !websocket.IsWebSocketUpgrade(r) {
			http.NotFound(w, r)
			return
		}
		once.Do(func() {
			up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
			ui, e := up.Upgrade(w, r, nil)
			if e != nil {
				return
			}
			defer ui.Close()
			listener.Close()
			playDesktop(a.ctx, ui, origin, target)
		})
	})
	time.AfterFunc(15*time.Second, func() { server.Close() })
	go server.Serve(listener)
	return "ws://" + listener.Addr().String() + path, nil
}
func playDesktop(parent context.Context, ui *websocket.Conn, origin, target string) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	dial := websocket.Dialer{HandshakeTimeout: 6 * time.Second}
	host, _, e := dial.DialContext(ctx, target, http.Header{"Origin": {origin}})
	if e != nil {
		ui.WriteJSON(map[string]string{"error": "Unable to reach the host. Check the address, certificate and IP block list."})
		return
	}
	defer host.Close()
	ui.SetReadLimit(32768)
	host.SetReadLimit(9 << 20)
	var upstream, downstream sync.Mutex
	send := func(to *websocket.Conn, mu *sync.Mutex, kind int, p []byte) error {
		mu.Lock()
		defer mu.Unlock()
		to.SetWriteDeadline(time.Now().Add(3 * time.Second))
		return to.WriteMessage(kind, p)
	}
	go func() {
		defer cancel()
		defer host.Close()
		for {
			kind, b, e := ui.ReadMessage()
			if e != nil || send(host, &upstream, kind, b) != nil {
				return
			}
		}
	}()
	var peer *webrtc.PeerConnection
	defer func() {
		if peer != nil {
			peer.Close()
		}
	}()
	for {
		kind, b, e := host.ReadMessage()
		if e != nil {
			return
		}
		if kind == websocket.TextMessage && strings.HasPrefix(string(b), `{"offer":`) {
			var offer struct{ Offer string }
			if peer != nil || len(b) > 32768 || json.Unmarshal(b, &offer) != nil {
				return
			}
			peer, e = udpPeer(false, host.UnderlyingConn().RemoteAddr().(*net.TCPAddr).IP.String())
			if e == nil {
				peer.OnDataChannel(func(dc *webrtc.DataChannel) {
					if dc.Label() != "video" {
						dc.Close()
						return
					}
					dc.OnMessage(func(m webrtc.DataChannelMessage) {
						if len(m.Data) <= chunkSize+20 {
							if send(ui, &downstream, 2, append([]byte{4}, m.Data...)) != nil {
								cancel()
								host.Close()
							}
						}
					})
				})
				sdp, err := desktopAnswer(ctx, peer, offer.Offer)
				if err == nil {
					if send(host, &upstream, 1, []byte("answer:"+sdp)) != nil {
						return
					}
					continue
				}
			}
			if send(host, &upstream, 1, []byte("tcp")) != nil {
				return
			}
			continue
		}
		if send(ui, &downstream, kind, b) != nil {
			return
		}
	}
}
func desktopAnswer(ctx context.Context, pc *webrtc.PeerConnection, offer string) (string, error) {
	if e := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); e != nil {
		return "", e
	}
	answer, e := pc.CreateAnswer(nil)
	if e != nil {
		return "", e
	}
	return localSDP(ctx, pc, answer)
}
