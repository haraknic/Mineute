package main

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"
)

// Keep stdin open after exactly one frame. A muxer or decoder waiting for
// a second frame will time out even if its steady-state throughput is high.
func TestSingleFrameLatency(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	args := encoderArgs(Config{Width: 960, Bitrate: 12}, []string{"-f", "rawvideo", "-video_size", "320x180", "-pixel_format", "nv12", "-framerate", "60", "-i", "pipe:0"}, "libx264")
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var logs bytes.Buffer
	cmd.Stderr = &logs
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	packets := make(chan []byte, 1)
	go func() {
		defer close(done)
		readAVC(output, func(f videoFrame) { packets <- f.data })
	}()
	defer func() {
		cancel()
		input.Close()
		<-done
		cmd.Wait()
		if t.Failed() {
			t.Log(logs.String())
		}
	}()
	images := make(chan decoded, 1)
	failed := make(chan struct{}, 1)
	in := make(chan []byte, 1)
	go decodeNative(ctx, in, images, failed)
	for i := 1; i <= 2; i++ {
		if _, err := input.Write(bytes.Repeat([]byte{byte(90 * i)}, 320*180*3/2)); err != nil {
			t.Fatal(err)
		}
		select {
		case packet := <-packets:
			in <- packet
		case <-done:
			t.Fatal("encoder stopped")
		case <-ctx.Done():
			t.Fatal("encoder buffered frame", i)
		}
		select {
		case f := <-images:
			if f.image.Bounds().Dx() != 320 {
				t.Fatal(f.image.Bounds())
			}
		case <-failed:
			t.Fatal("decoder failed")
		case <-ctx.Done():
			t.Fatal("decoder buffered frame", i)
		}
	}
}
