//go:build windows || linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"github.com/gorilla/websocket"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestNativePackets(t *testing.T) {
	r := reassembly{}
	b := make([]byte, 21)
	binary.BigEndian.PutUint32(b, 2)
	binary.BigEndian.PutUint32(b[8:], 1)
	binary.BigEndian.PutUint64(b[12:], uint64(time.Now().UnixMilli()))
	b[20] = 99
	if !bytes.Equal(r.add(b), []byte{99}) || r.add(b) != nil {
		t.Fatal("duplicate")
	}
	binary.BigEndian.PutUint32(b, 1)
	if r.add(b) != nil {
		t.Fatal("out of order")
	}
	sample := []byte{2, 0, 7, 1, 0, 0, 0, 255, 224, 0, 0, 0, 0, 1, 65}
	var stream decoderStream
	var got videoFrame
	if !readAVC(bytes.NewReader(stream.packet(sample)), func(f videoFrame) { got = f }) || !bytes.Equal(got.data, sample) || stream.packet(sample[:14]) != nil {
		t.Fatal("AVC packet roundtrip")
	}
}
func TestNativeWindow(t *testing.T) {
	if url := os.Getenv("MINEUTE_WINDOW_TEST"); url != "" {
		err := runNative(launchPlayer{Socket: url})
		if err == nil || err.Error() != "rendered" {
			t.Fatal(err)
		}
		return
	}
	if os.Getenv("MINEUTE_LIVE") != "1" {
		t.Skip("requires display")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 160, 90)), nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{}
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		c.WriteMessage(2, buf.Bytes())
		for {
			_, b, err := c.ReadMessage()
			if err != nil {
				return
			}
			if strings.HasPrefix(string(b), "report:") && string(b) != "report:0" {
				c.WriteJSON(map[string]string{"error": "rendered"})
				return
			}
		}
	}))
	defer server.Close()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestNativeWindow$")
	cmd.Env = append(os.Environ(), "MINEUTE_WINDOW_TEST=ws"+server.URL[4:])
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
}
