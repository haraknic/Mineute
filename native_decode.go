//go:build windows || linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"golang.org/x/image/bmp"
	"image"
	"image/jpeg"
	"io"
	"os/exec"
	"time"
)

type reassembly struct {
	id      uint32
	seen    map[uint32]bool
	buf     []byte
	started time.Time
	offset  int64
}

func (r *reassembly) fresh(stamp int64) bool {
	lag := time.Now().UnixMilli() - stamp
	if r.offset == 0 || lag < r.offset-1 {
		r.offset = lag - 1
	}
	return lag-r.offset <= 55
}
func (r *reassembly) add(p []byte) []byte {
	if len(p) <= 20 {
		return nil
	}
	seq, off, size := binary.BigEndian.Uint32(p), binary.BigEndian.Uint32(p[4:]), binary.BigEndian.Uint32(p[8:])
	if size > 8<<20 || off >= size || off%chunkSize != 0 || int(min(uint32(chunkSize), size-off)) != len(p)-20 || seq < r.id {
		return nil
	}
	if seq != r.id {
		r.id = seq
		r.buf = make([]byte, size)
		r.seen = map[uint32]bool{}
		r.started = time.Now()
	}
	if len(r.buf) != int(size) || r.seen[off] {
		return nil
	}
	r.seen[off] = true
	copy(r.buf[off:], p[20:])
	if len(r.seen)*chunkSize < int(size) {
		return nil
	}
	frame := r.buf
	r.buf = nil
	if time.Since(r.started) > 55*time.Millisecond || !r.fresh(int64(binary.BigEndian.Uint64(p[12:]))) {
		return nil
	}
	return frame
}

// Convert independently decodable AVC samples to Annex B for the FFmpeg pipe.
func annexB(data []byte) []byte {
	if len(data) < 10 {
		return nil
	}
	n := int(binary.BigEndian.Uint16(data[1:]))
	if n < 7 || 3+n >= len(data) {
		return nil
	}
	conf, body := data[3:3+n], data[3+n:]
	if conf[4]&3 != 3 {
		return nil
	}
	out := []byte{0, 0, 0, 1, 9, 240}
	take := func(src []byte, k int) []byte {
		out = append(out, 0, 0, 0, 1)
		out = append(out, src[:k]...)
		return src[k:]
	}
	conf = conf[5:]
	for range 2 {
		if len(conf) < 1 {
			return nil
		}
		count := conf[0] & 31
		conf = conf[1:]
		for range count {
			if len(conf) < 2 {
				return nil
			}
			size := int(binary.BigEndian.Uint16(conf))
			conf = conf[2:]
			if size > len(conf) {
				return nil
			}
			conf = take(conf, size)
		}
	}
	for len(body) > 0 {
		if len(body) < 4 {
			return nil
		}
		size := int(binary.BigEndian.Uint32(body))
		body = body[4:]
		if size <= 0 || size > len(body) {
			return nil
		}
		body = take(body, size)
	}
	return out
}

type decoded struct {
	image image.Image
	ready time.Time
}

func latestDecoded(dst chan decoded, im image.Image) {
	select {
	case <-dst:
	default:
	}
	select {
	case dst <- decoded{im, time.Now()}:
	default:
	}
}
func decodeNative(ctx context.Context, in chan []byte, out chan decoded, failed chan struct{}) {
	var pipe io.WriteCloser
	var cmd *exec.Cmd
	var stopped chan struct{}
	var broken bool
	fallback := func() {
		if !broken {
			broken = true
			select {
			case failed <- struct{}{}:
			default:
			}
		}
	}
	defer func() {
		if pipe != nil {
			pipe.Close()
		}
		if cmd != nil && cmd.Process != nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-stopped:
			stopped = nil
			fallback()
		case data := <-in:
			if len(data) == 0 {
				continue
			}
			if data[0] != 2 {
				cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
				if err != nil || cfg.Width*cfg.Height > 12<<20 {
					continue
				}
				if im, e := jpeg.Decode(bytes.NewReader(data)); e == nil {
					latestDecoded(out, im)
				}
				continue
			}
			if broken {
				continue
			}
			b := annexB(data)
			if b == nil {
				fallback()
				continue
			}
			if pipe == nil {
				cmd = exec.CommandContext(ctx, "ffmpeg", "-loglevel", "error", "-probesize", "32", "-analyzeduration", "0", "-flags", "low_delay", "-threads", "1", "-f", "h264", "-i", "pipe:0", "-an", "-fps_mode", "passthrough", "-c:v", "bmp", "-threads", "1", "-flush_packets", "1", "-f", "image2pipe", "pipe:1")
				quiet(cmd)
				var err error
				pipe, err = cmd.StdinPipe()
				if err != nil {
					fallback()
					continue
				}
				frames, e := cmd.StdoutPipe()
				if e != nil || cmd.Start() != nil {
					fallback()
					continue
				}
				stopped = make(chan struct{})
				go func(done chan struct{}) {
					defer close(done)
					for {
						im, e := readBitmap(frames)
						if e != nil {
							return
						}
						latestDecoded(out, im)
					}
				}(stopped)
			}
			if _, e := pipe.Write(b); e != nil {
				fallback()
			}
		}
	}
}
func readBitmap(src io.Reader) (image.Image, error) {
	var h [6]byte
	if _, e := io.ReadFull(src, h[:]); e != nil {
		return nil, e
	}
	size := binary.LittleEndian.Uint32(h[2:])
	if size < 54 || size > 48<<20 {
		return nil, errors.New("invalid decoded bitmap")
	}
	b := make([]byte, size)
	copy(b, h[:])
	if _, e := io.ReadFull(src, b[6:]); e != nil {
		return nil, e
	}
	return bmp.Decode(bytes.NewReader(b))
}
