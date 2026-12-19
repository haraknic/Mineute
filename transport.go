package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/pion/webrtc/v4"
)

// Unordered video only. Reliable commands, releases and queue membership
// stay on the authenticated socket. No relay, STUN service or TCP ICE.
type videoLink struct {
	pc  *webrtc.PeerConnection
	dc  *webrtc.DataChannel
	seq uint32
}

func udpPeer(lite bool, remote string) (*webrtc.PeerConnection, error) {
	var settings webrtc.SettingEngine
	settings.SetLite(lite)
	settings.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	if parsed := net.ParseIP(remote); parsed != nil {
		if parsed.IsLoopback() {
			settings.SetIncludeLoopbackCandidate(true)
		} else {
			settings.SetRemoteIPFilter(func(candidate net.IP) bool { return parsed.Equal(candidate) })
		}
	}
	return webrtc.NewAPI(webrtc.WithSettingEngine(settings)).NewPeerConnection(webrtc.Configuration{})
}

func localSDP(ctx context.Context, pc *webrtc.PeerConnection, description webrtc.SessionDescription) (string, error) {
	done := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(description); err != nil {
		return "", err
	}
	select {
	case <-done:
		return pc.LocalDescription().SDP, nil
	case <-time.After(3 * time.Second):
		return "", errors.New("ICE gathering timeout")
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
func offerVideo(ctx context.Context, ip string) (*videoLink, string, error) {
	pc, err := udpPeer(true, ip)
	if err != nil {
		return nil, "", err
	}
	ordered, retries := false, uint16(0)
	dc, err := pc.CreateDataChannel("video", &webrtc.DataChannelInit{Ordered: &ordered, MaxRetransmits: &retries})
	if err != nil {
		pc.Close()
		return nil, "", err
	}
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		pc.Close()
		return nil, "", err
	}
	sdp, err := localSDP(ctx, pc, offer)
	if err != nil {
		pc.Close()
		return nil, "", err
	}
	return &videoLink{pc: pc, dc: dc}, sdp, nil
}
func (l *videoLink) open() bool { return l != nil && l.dc.ReadyState() == webrtc.DataChannelStateOpen }
func (l *videoLink) close() {
	if l != nil {
		l.pc.Close()
	}
}

const chunkSize = 12 * 1024

func packetize(frame []byte, seq uint32, stamp int64, send func([]byte) error) error {
	if len(frame) == 0 || len(frame) > 8<<20 {
		return fmt.Errorf("bad frame length %d", len(frame))
	}
	for off := 0; off < len(frame); off += chunkSize {
		part := frame[off:min(off+chunkSize, len(frame))]
		b := make([]byte, 20+len(part))
		binary.BigEndian.PutUint32(b, seq)
		binary.BigEndian.PutUint32(b[4:], uint32(off))
		binary.BigEndian.PutUint32(b[8:], uint32(len(frame)))
		binary.BigEndian.PutUint64(b[12:], uint64(stamp))
		copy(b[20:], part)
		if err := send(b); err != nil {
			return err
		}
	}
	return nil
}
func (l *videoLink) write(data []byte, stamp time.Time) bool {
	if l.dc.BufferedAmount() > uint64(max(len(data), 48<<10)) {
		return false
	}
	l.seq++
	return packetize(data, l.seq, stamp.UnixMilli(), l.dc.Send) == nil
}

// Adjust the video budget from receiver delivery and local send pressure.
// Apply changes at frame boundaries without restarting capture.
type rateControl struct {
	ceiling, rate                  int
	sent, received, blocked, clean int
	last                           time.Time
	credit                         float64
}

func (r *rateControl) adjust() {
	if r.sent < 5 {
		r.sent = 0
		r.received = 0
		r.blocked = 0
		return
	}
	if r.blocked > r.sent/10 || r.received*100 < r.sent*80 {
		r.rate = max(2, r.rate*3/4)
		r.clean = 0
	} else if r.received*100 >= r.sent*93 {
		r.clean++
		if r.clean >= 2 {
			r.rate = min(r.ceiling, r.rate+max(1, r.rate/10))
			r.clean = 0
		}
	} else {
		r.clean = 0
	}
	r.sent = 0
	r.received = 0
	r.blocked = 0
}
func (r *rateControl) allow(now time.Time, size int) bool {
	budget := float64(r.rate) * 125000
	if r.last.IsZero() {
		r.credit = float64(size)
	}
	r.credit = min(max(float64(size), budget*.04), r.credit+now.Sub(r.last).Seconds()*budget)
	r.last = now
	if r.credit < float64(size) {
		return false
	}
	r.credit -= float64(size)
	return true
}
