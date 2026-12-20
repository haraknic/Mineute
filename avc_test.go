package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestLowDelayOptions(t *testing.T) {
	for codec, flag := range map[string]string{"h264_amf": "-async_depth 1", "h264_nvenc": "-delay 0", "h264_qsv": "-async_depth 1", "h264_vaapi": "-async_depth 1", "libx264": "-tune zerolatency"} {
		args := strings.Join(encoderArgs(Config{Bitrate: 12}, nil, codec), " ")
		for _, required := range []string{flag, "-flags +low_delay", "-f flv", "-g 1 -bf 0", "-flush_packets 1"} {
			if !strings.Contains(args, required) {
				t.Fatal(codec, required)
			}
		}
	}
}
func TestInvalidAVC(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("FLV"), append([]byte("FLV\x01\x01\x00\x00\x00\x09\x00\x00\x00\x00"), 9, 255, 255, 255, 0, 0, 0, 0, 0, 0, 0)} {
		if readAVC(bytes.NewReader(data), func(videoFrame) { t.Fatal("unexpected output") }) {
			t.Fatal("invalid data accepted")
		}
	}
}
