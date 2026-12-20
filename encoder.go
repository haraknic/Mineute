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
	data    []byte
	ready   time.Time
	capture string
	codec   string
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
		if c.SoftwareAVC && !c.GPU && runEncoder(ctx, c, args, "libx264", out) {
			return
		}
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
					if runHardware(ctx, c, args, codec, out) {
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
	if c.SoftwareAVC && !c.GPU && runEncoder(ctx, c, args, "libx264", out) {
		return
	}
	if c.GPU {
		for _, codec := range []string{"h264_nvenc", "h264_qsv", "h264_amf", "h264_vaapi"} {
			if ctx.Err() != nil {
				return
			}
			if runHardware(ctx, c, args, codec, out) {
				break
			}
		}
	}
	if ctx.Err() == nil {
		runEncoder(ctx, c, args, "mjpeg", out)
	}
}

func runHardware(ctx context.Context, c Config, args []string, codec string, out chan videoFrame) bool {
	// For software-converted Windows frames, provide a D3D11 surface so
	// AMF can enforce its one-surface queue limit even on integrated GPUs.
	if codec == "h264_amf" && wgcWindow(args) != "" && (c.LegacyCapture || c.systemTransfer) {
		upload := c
		upload.uploadNV12 = true
		if runEncoder(ctx, upload, args, codec, out) {
			return true
		}
	}
	if ctx.Err() != nil || runEncoder(ctx, c, args, codec, out) {
		return true
	}
	// FFmpeg 6/7 may lack AMF's async_depth or latency switches.
	if codec == "h264_amf" && captureMode(c, args, codec) != "WGC · D3D11" && ctx.Err() == nil {
		c.legacyAMF = true
		return runEncoder(ctx, c, args, codec, out)
	}
	return false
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
	if c.uploadNV12 {
		cmd = append(cmd, "-init_hw_device", "d3d11va=mineute", "-filter_hw_device", "mineute")
		vf += ",format=nv12,hwupload"
	}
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
		return append(cmd, "-threads", "2", "-thread_type", "slice", "-q:v", fmt.Sprint(q), "-f", "image2pipe", "pipe:1")
	}
	switch codec {
	case "h264_nvenc":
		cmd = append(cmd, "-preset", "p1", "-tune", "ull", "-zerolatency", "1", "-delay", "0", "-rc-lookahead", "0")
	case "h264_qsv":
		cmd = append(cmd, "-async_depth", "1", "-look_ahead", "0", "-preset", "veryfast")
	case "h264_amf":
		cmd = append(cmd, "-usage", "ultralowlatency")
		if !c.legacyAMF {
			cmd = append(cmd, "-async_depth", "1", "-quality", "speed", "-latency", "1", "-preanalysis", "0")
		}
	case "h264_vaapi":
		cmd = append(cmd, "-async_depth", "1")
	case "libx264":
		cmd = append(cmd, "-preset", "ultrafast", "-tune", "zerolatency")
	}
	if !direct && !c.uploadNV12 && codec != "h264_vaapi" {
		cmd = append(cmd, "-pix_fmt", "nv12")
	}
	// Every frame must remain decodable if the previous one was dropped.
	return append(cmd, "-g", "1", "-bf", "0", "-b:v", fmt.Sprint(c.Bitrate)+"M", "-flags", "+low_delay", "-flvflags", "no_duration_filesize", "-f", "flv", "pipe:1")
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
		// Skip bytes already scanned, keeping one byte for a split EOI marker.
		offset := 0
		scan.Split(func(b []byte, eof bool) (int, []byte, error) {
			n, _, err := splitJPEG(b[offset:], eof)
			if n == 0 {
				offset = max(0, len(b)-1)
				return 0, nil, err
			}
			n += offset
			offset = 0
			return n, b[:n], err
		})
		for scan.Scan() {
			sent = true
			timeout.Stop()
			latest(out, videoFrame{data: bytes.Clone(scan.Bytes()), codec: codec, capture: mode})
		}
		return sent
	}
	return readAVC(pipe, func(f videoFrame) { timeout.Stop(); f.capture = mode; f.codec = codec; latest(out, f) })
}

// Single-track FLV provides a length immediately for each encoded packet.
// Keep only the AVC configuration and sample in Mineute's existing wire format.
func readAVC(r io.Reader, emit func(videoFrame)) bool {
	var header [13]byte
	if _, err := io.ReadFull(r, header[:]); err != nil || string(header[:4]) != "FLV\x01" || binary.BigEndian.Uint32(header[5:]) != 9 {
		return false
	}
	var config []byte
	sent := false
	var tag [11]byte
	var prev [4]byte
	for {
		if _, err := io.ReadFull(r, tag[:]); err != nil {
			return sent
		}
		n := int(binary.BigEndian.Uint32(tag[:4]) & 0xffffff)
		if n > 8<<20 {
			return sent
		}
		var frame []byte
		if tag[0] != 9 {
			if _, err := io.CopyN(io.Discard, r, int64(n)); err != nil {
				return sent
			}
		} else {
			var avc [5]byte
			if n < 5 {
				return sent
			}
			if _, err := io.ReadFull(r, avc[:]); err != nil || avc[0] != 0x17 {
				return sent
			}
			switch avc[1] {
			case 0:
				if n-5 < 7 || n-5 > 65535 {
					return sent
				}
				config = make([]byte, n-5)
				if _, err := io.ReadFull(r, config); err != nil || config[0] != 1 || config[4]&3 != 3 {
					return sent
				}
			case 1:
				if len(config) == 0 || n <= 5 || n-5+len(config)+3 > 8<<20 {
					return sent
				}
				frame = make([]byte, 3+len(config)+n-5)
				frame[0] = 2
				binary.BigEndian.PutUint16(frame[1:], uint16(len(config)))
				copy(frame[3:], config)
				if _, err := io.ReadFull(r, frame[3+len(config):]); err != nil {
					return sent
				}
			default:
				return sent
			}
		}
		if _, err := io.ReadFull(r, prev[:]); err != nil || binary.BigEndian.Uint32(prev[:]) != uint32(n+11) {
			return sent
		}
		if frame != nil {
			emit(videoFrame{data: frame})
			sent = true
		}
	}
}
