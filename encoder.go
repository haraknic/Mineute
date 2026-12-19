package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os/exec"
	"time"
)

type videoFrame struct {
	data, init []byte
	codec      string
}

func latest(out chan videoFrame, f videoFrame) {
	select {
	case out <- f:
		return
	default:
	}
	select {
	case <-out:
	default:
	}
	out <- f
}

func encode(ctx context.Context, c Config, args []string, out chan videoFrame) {
	defer close(out)
	if c.GPU {
		for _, codec := range []string{"h264_nvenc", "h264_qsv", "h264_amf", "h264_vaapi"} {
			if ctx.Err() != nil {
				return
			}
			if runEncoder(ctx, c, args, codec, out) {
				break
			}
		}
	}
	if ctx.Err() == nil {
		runEncoder(ctx, c, args, "mjpeg", out)
	}
}

func encoderArgs(c Config, args []string, codec string) []string {
	width := c.Width
	if width == 0 {
		width = 1280
	}
	vf := fmt.Sprintf("scale=w='trunc(min(%d,iw)/2)*2':h=-2:flags=fast_bilinear", width)
	cmd := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if codec == "h264_vaapi" {
		cmd = append(cmd, "-vaapi_device", "/dev/dri/renderD128")
		vf += ",format=nv12,hwupload"
	}
	cmd = append(cmd, args...)
	cmd = append(cmd, "-an", "-vf", vf, "-c:v", codec, "-flush_packets", "1")
	if codec == "mjpeg" {
		q := c.Quality
		if q == 0 {
			q = 6
		}
		return append(cmd, "-threads", "2", "-q:v", fmt.Sprint(q), "-f", "image2pipe", "pipe:1")
	}
	switch codec {
	case "h264_nvenc":
		cmd = append(cmd, "-preset", "p1", "-tune", "ull", "-zerolatency", "1")
	case "h264_qsv":
		cmd = append(cmd, "-async_depth", "1", "-look_ahead", "0")
	case "h264_amf":
		cmd = append(cmd, "-usage", "ultralowlatency")
	}
	if codec != "h264_vaapi" {
		cmd = append(cmd, "-pix_fmt", "nv12")
	}
	// Every fragment must remain decodable if the previous one was dropped.
	return append(cmd, "-g", "1", "-bf", "0", "-b:v", fmt.Sprint(c.Bitrate)+"M", "-movflags", "+frag_every_frame+empty_moov+default_base_moof", "-f", "mp4", "pipe:1")
}

func runEncoder(ctx context.Context, c Config, args []string, codec string, out chan videoFrame) bool {
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(child, "ffmpeg", encoderArgs(c, args, codec)...)
	quiet(cmd)
	pipe, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		return false
	}
	defer cmd.Wait()
	defer cmd.Process.Kill()
	if codec == "mjpeg" {
		scan := bufio.NewScanner(pipe)
		scan.Buffer(nil, 8<<20)
		scan.Split(splitJPEG)
		for scan.Scan() {
			latest(out, videoFrame{data: bytes.Clone(scan.Bytes()), codec: codec})
		}
		return true
	}
	timeout := time.AfterFunc(5*time.Second, cancel)
	defer timeout.Stop()
	return fragments(pipe, func(f videoFrame) { timeout.Reset(5 * time.Second); f.codec = codec; latest(out, f) })
}

// Retain initialization separately so dropping an early frame never loses it.
func fragments(r io.Reader, emit func(videoFrame)) bool {
	var init, part []byte
	sent := false
	for {
		var header [8]byte
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return sent
		}
		n := int(binary.BigEndian.Uint32(header[:4]))
		if n < 8 || n+len(part) > 8<<20 {
			return sent
		}
		box := make([]byte, n)
		copy(box, header[:])
		if _, err := io.ReadFull(r, box[8:]); err != nil {
			return sent
		}
		part = append(part, box...)
		switch string(header[4:]) {
		case "moov":
			init = part
			part = nil
		case "mdat":
			if len(init) == 0 {
				return sent
			}
			emit(videoFrame{init: init, data: part})
			sent = true
			part = nil
		}
	}
}
