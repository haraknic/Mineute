package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

type videoFrame struct {
	data, init []byte
	ready      time.Time
	capture    string
	codec      string
}

func latest(out chan videoFrame, f videoFrame) {
	f.ready = time.Now()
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
	if wgcWindow(args) != "" && !c.LegacyCapture {
		if c.GPU {
			// Some adapters support hardware H.264 but reject shared BGRA
			// textures. Keep WGC and retry with system-memory conversion.
		hardware:
			for _, transfer := range []bool{false, true} {
				c.systemTransfer = transfer
				codecs := []string{"h264_nvenc", "h264_amf"}
				if transfer {
					codecs = []string{"h264_amf", "h264_nvenc", "h264_qsv"}
				}
				for _, codec := range codecs {
					if ctx.Err() != nil {
						return
					}
					if runEncoder(ctx, c, args, codec, out) {
						break hardware
					}
				}
			}
		}
		if ctx.Err() != nil || runEncoder(ctx, c, args, "mjpeg", out) {
			return
		}
		c.LegacyCapture = true
	}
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

func wgcWindow(args []string) string {
	if len(args) == 6 && args[3] == "gdigrab" && strings.HasPrefix(args[5], "hwnd=") {
		return strings.TrimPrefix(args[5], "hwnd=")
	}
	return ""
}
func captureMode(c Config, args []string, codec string) string {
	if wgcWindow(args) == "" {
		return "X11"
	}
	if c.LegacyCapture {
		return "GDI"
	}
	if c.systemTransfer && codec != "mjpeg" {
		return "WGC · system memory"
	}
	if codec == "h264_nvenc" || codec == "h264_amf" {
		return "WGC · D3D11"
	}
	return "WGC"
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
	direct := captureMode(c, args, codec) == "WGC · D3D11"
	if id := wgcWindow(args); id != "" && !c.LegacyCapture {
		source := fmt.Sprintf("gfxcapture=hwnd=%s:max_framerate=%d:capture_border=0:capture_cursor=0:resize_mode=scale_aspect", id, c.FPS)
		if direct {
			vf = fmt.Sprintf("scale_d3d11=width='trunc(min(%d,iw)/2)*2':height='trunc(ih*min(%d,iw)/iw/2)*2':format=nv12", width, width)
		} else {
			vf = "hwdownload,format=bgra," + vf
		}
		cmd = append(cmd, "-filter_complex", source+","+vf)
	} else {
		cmd = append(cmd, args...)
		cmd = append(cmd, "-vf", vf)
	}
	cmd = append(cmd, "-an", "-c:v", codec, "-flush_packets", "1", "-fps_mode", "passthrough")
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
	if !direct && codec != "h264_vaapi" {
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
	mode := captureMode(c, args, codec)
	timeout := time.AfterFunc(5*time.Second, cancel)
	defer timeout.Stop()
	if codec == "mjpeg" {
		sent := false
		scan := bufio.NewScanner(pipe)
		scan.Buffer(nil, 8<<20)
		scan.Split(splitJPEG)
		for scan.Scan() {
			sent = true
			timeout.Stop()
			latest(out, videoFrame{data: bytes.Clone(scan.Bytes()), codec: codec, capture: mode})
		}
		return sent
	}
	return fragments(pipe, func(f videoFrame) { timeout.Stop(); f.capture = mode; f.codec = codec; latest(out, f) })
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

// Only the AVC decoder configuration and the compressed access unit travel
// over the wire. FFmpeg's container is used locally for packet boundaries.
func accessUnit(f videoFrame) []byte {
	at := bytes.Index(f.init, []byte("avcC"))
	if at < 4 {
		return nil
	}
	n := int(binary.BigEndian.Uint32(f.init[at-4:])) - 8
	if n < 7 || n > 65535 || at+4+n > len(f.init) {
		return nil
	}
	for b := f.data; len(b) >= 8; {
		size := int(binary.BigEndian.Uint32(b))
		if size < 8 || size > len(b) {
			return nil
		}
		if string(b[4:8]) == "mdat" {
			out := make([]byte, 3+n+size-8)
			out[0] = 2
			binary.BigEndian.PutUint16(out[1:], uint16(n))
			copy(out[3:], f.init[at+4:at+4+n])
			copy(out[3+n:], b[8:size])
			return out
		}
		b = b[size:]
	}
	return nil
}
