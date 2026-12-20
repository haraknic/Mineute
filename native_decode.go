//go:build windows || linux

package main

import (
	"bufio"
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

// Frame lengths let FFmpeg finish decoding without waiting for another start code.
type decoderStream struct {
	config []byte
	stamp  uint32
}

func (s *decoderStream) packet(p []byte) []byte {
	if len(p) < 10 || p[0] != 2 || len(p) > 8<<20 {
		return nil
	}
	n := int(binary.BigEndian.Uint16(p[1:]))
	if n < 7 || 3+n >= len(p) {
		return nil
	}
	conf, body := p[3:3+n], p[3+n:]
	if conf[0] != 1 || conf[4]&3 != 3 {
		return nil
	}
	for rest := body; len(rest) > 0; {
		if len(rest) < 4 {
			return nil
		}
		size := int(binary.BigEndian.Uint32(rest))
		if size <= 0 || size > len(rest)-4 {
			return nil
		}
		rest = rest[4+size:]
	}
	b := make([]byte, 0, len(p)+64)
	if s.config == nil {
		b = append(b, 'F', 'L', 'V', 1, 1, 0, 0, 0, 9, 0, 0, 0, 0)
	}
	tag := func(kind byte, payload []byte) {
		m := len(payload) + 5
		b = append(b, 9, byte(m>>16), byte(m>>8), byte(m), byte(s.stamp>>16), byte(s.stamp>>8), byte(s.stamp), byte(s.stamp>>24), 0, 0, 0, 0x17, kind, 0, 0, 0)
		b = append(b, payload...)
		b = binary.BigEndian.AppendUint32(b, uint32(11+m))
	}
	if !bytes.Equal(s.config, conf) {
		s.config = bytes.Clone(conf)
		tag(0, conf)
	}
	tag(1, body)
	// Decoder runs unpaced. Only monotonic ordering matters here.
	s.stamp += 10
	return b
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
	var stream decoderStream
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
			b := stream.packet(data)
			if b == nil {
				fallback()
				continue
			}
			if pipe == nil {
				cmd = exec.CommandContext(ctx, "ffmpeg", "-loglevel", "error", "-probesize", "32", "-analyzeduration", "1", "-fpsprobesize", "0", "-flags", "low_delay", "-threads", "1", "-f", "flv", "-i", "pipe:0", "-an", "-fps_mode", "passthrough", "-c:v", "bmp", "-pix_fmt", "bgr24", "-threads", "1", "-flush_packets", "1", "-f", "image2pipe", "pipe:1")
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
					defer frames.Close()
					reader := bufio.NewReaderSize(frames, 64<<10)
					for {
						im, e := readBitmap(reader)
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

// Decode directly from the buffered pipe. Keep the reader between frames
// because a read may include the start of the next bitmap.
func readBitmap(src *bufio.Reader) (image.Image, error) {
	h, err := src.Peek(26)
	if err != nil {
		return nil, err
	}
	size := binary.LittleEndian.Uint32(h[2:])
	width := int64(int32(binary.LittleEndian.Uint32(h[18:])))
	height := int64(int32(binary.LittleEndian.Uint32(h[22:])))
	if height < 0 {
		height = -height
	}
	// Bound the RGBA allocation separately from the bitmap byte count.
	if size < 54 || size > 48<<20 || width <= 0 || height == 0 || width*height > 12<<20 {
		return nil, errors.New("invalid decoded bitmap")
	}
	frame := &io.LimitedReader{R: src, N: int64(size)}
	im, err := bmp.Decode(frame)
	if err != nil {
		return nil, err
	}
	if frame.N != 0 {
		return nil, errors.New("unexpected bitmap size")
	}
	return im, nil
}
