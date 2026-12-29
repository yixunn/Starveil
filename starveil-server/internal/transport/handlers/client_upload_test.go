package handlers

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func pngFixture(t *testing.T, alpha uint8) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	fill := color.NRGBA{R: 32, G: 160, B: 220, A: alpha}
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png fixture: %v", err)
	}
	return buf.Bytes()
}

func TestNormalizeClientImageReencodesValidImage(t *testing.T) {
	got, err := normalizeClientImage(bytes.NewReader(pngFixture(t, 0xff)))
	if err != nil {
		t.Fatalf("valid png rejected: %v", err)
	}
	if got.ext != ".jpg" || got.contentType != "image/jpeg" {
		t.Fatalf("opaque image should be normalized to jpeg, got %s %s", got.ext, got.contentType)
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(got.data)); err != nil || format != "jpeg" {
		t.Fatalf("normalized bytes are not jpeg: format=%q err=%v", format, err)
	}
	if bytes.HasPrefix(got.data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatal("original PNG bytes must not be persisted as-is")
	}
}

func TestNormalizeClientImageKeepsTransparencyAsWebP(t *testing.T) {
	got, err := normalizeClientImage(bytes.NewReader(pngFixture(t, 0x80)))
	if err != nil {
		t.Fatalf("valid transparent png rejected: %v", err)
	}
	if got.ext != ".webp" || got.contentType != "image/webp" {
		t.Fatalf("alpha image should be normalized to webp, got %s %s", got.ext, got.contentType)
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(got.data)); err != nil || format != "webp" {
		t.Fatalf("normalized bytes are not webp: format=%q err=%v", format, err)
	}
}

func TestNormalizeClientImageRejectsInvalidAndOversizeInput(t *testing.T) {
	for _, raw := range [][]byte{
		nil,
		[]byte("not an image"),
		bytes.Repeat([]byte{0}, maxClientImageBytes+1),
	} {
		if _, err := normalizeClientImage(bytes.NewReader(raw)); err == nil {
			t.Fatalf("invalid image input of %d bytes was accepted", len(raw))
		}
	}
}
