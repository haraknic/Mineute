//go:build windows || linux

package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"io"
	"testing"

	"golang.org/x/image/bmp"
)

func TestNativeBitmapUpload(t *testing.T) {
	// Odd widths exercise BMP row padding, and two frames share one pipe read.
	var stream bytes.Buffer
	originals := []*image.RGBA{image.NewRGBA(image.Rect(0, 0, 3, 2)), image.NewRGBA(image.Rect(0, 0, 5, 3))}
	for _, src := range originals {
		for y := range src.Rect.Dy() {
			for x := range src.Rect.Dx() {
				src.SetRGBA(x, y, color.RGBA{R: byte(x * 25), G: byte(y * 50), B: 120, A: 255})
			}
		}
		if err := bmp.Encode(&stream, src); err != nil {
			t.Fatal(err)
		}
	}
	reader := bufio.NewReader(&stream)
	var view gameView
	for _, want := range originals {
		im, err := readBitmap(reader)
		if err != nil {
			t.Fatal(err)
		}
		rgba, ok := im.(*image.RGBA)
		if !ok || rgba.Rect != want.Rect {
			t.Fatalf("unexpected bitmap %T %v", im, im.Bounds())
		}
		pixels := view.uploadPixels(im)
		if !bytes.Equal(pixels, want.Pix) {
			t.Fatal("wrong color, orientation, or row stride")
		}
		if &pixels[0] != &rgba.Pix[0] || view.pixels != nil {
			t.Fatal("packed frame was copied")
		}
	}
	if _, err := readBitmap(reader); err != io.EOF {
		t.Fatalf("extra frame: %v", err)
	}
}

func TestNativeBitmapBounds(t *testing.T) {
	var encoded bytes.Buffer
	if err := bmp.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		offset int
		value  uint32
	}{
		{2, 54}, {2, uint32(encoded.Len() + 1)}, {2, 49 << 20}, {18, 0}, {22, 0}, {18, 1 << 30},
	} {
		b := bytes.Clone(encoded.Bytes())
		binary.LittleEndian.PutUint32(b[tc.offset:], tc.value)
		if _, err := readBitmap(bufio.NewReader(bytes.NewReader(b))); err == nil {
			t.Fatalf("accepted invalid bitmap %+v", tc)
		}
	}
}

func TestNativeConversionBuffer(t *testing.T) {
	parent := image.NewRGBA(image.Rect(0, 0, 5, 4))
	parent.SetRGBA(2, 2, color.RGBA{G: 70, A: 128})
	padded := parent.SubImage(image.Rect(1, 1, 4, 3))
	yuv := image.NewYCbCr(image.Rect(0, 0, 6, 4), image.YCbCrSubsampleRatio420)
	var view gameView
	for _, src := range []image.Image{padded, yuv} {
		b := src.Bounds()
		want := image.NewRGBA(b)
		draw.Draw(want, b, src, b.Min, draw.Src)
		pixels := view.uploadPixels(src)
		if !bytes.Equal(pixels, want.Pix) {
			t.Fatalf("bad conversion of %T", src)
		}
		if &view.uploadPixels(src)[0] != &pixels[0] {
			t.Fatal("conversion buffer not reused")
		}
	}
}
