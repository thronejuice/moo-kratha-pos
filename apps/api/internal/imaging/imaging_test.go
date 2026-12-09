package imaging

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func pngBytes(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func decodeSize(t *testing.T, data []byte) (int, int) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "jpeg" {
		t.Fatalf("output must be a JPEG: format=%q err=%v", format, err)
	}
	return cfg.Width, cfg.Height
}

func TestProcessScalesDownWideImagesKeepingAspect(t *testing.T) {
	out, err := Process(pngBytes(t, 1600, 1200, color.NRGBA{R: 200, A: 255}))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := decodeSize(t, out); w != 800 || h != 600 {
		t.Fatalf("got %dx%d, want 800x600", w, h)
	}
}

func TestProcessKeepsSmallImagesAtOriginalSize(t *testing.T) {
	out, err := Process(pngBytes(t, 100, 50, color.NRGBA{G: 200, A: 255}))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := decodeSize(t, out); w != 100 || h != 50 {
		t.Fatalf("got %dx%d, want 100x50", w, h)
	}
}

func TestProcessFlattensTransparencyOntoWhite(t *testing.T) {
	out, err := Process(pngBytes(t, 20, 20, color.NRGBA{A: 0}))
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(10, 10).RGBA()
	if r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Fatalf("transparent pixel should be white, got %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestProcessAcceptsJPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Process(b.Bytes()); err != nil {
		t.Fatalf("jpeg should be accepted: %v", err)
	}
}

func TestProcessRejects(t *testing.T) {
	cases := map[string]struct {
		data []byte
		want error
	}{
		"text file":         {[]byte("hello world, definitely not an image"), ErrUnsupported},
		"html with png ext": {[]byte("<html><script>alert(1)</script></html>"), ErrUnsupported},
		"gif":               {[]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), ErrUnsupported},
		"svg":               {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), ErrUnsupported},
		"truncated png":     {pngBytes(t, 50, 50, color.White)[:60], ErrCorrupt},
		"oversized":         {append(pngBytes(t, 10, 10, color.White), make([]byte, MaxBytes)...), ErrTooLarge},
		"empty":             {nil, ErrUnsupported},
	}
	for name, c := range cases {
		if _, err := Process(c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

func TestProcessRejectsDecompressionBomb(t *testing.T) {
	// 6000x6000 = 36M pixels of a single colour compresses to a few KB.
	data := pngBytes(t, 6000, 6000, color.NRGBA{A: 255})
	if len(data) > MaxBytes {
		t.Skip("test image unexpectedly large")
	}
	if _, err := Process(data); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("got %v, want ErrUnsupported", err)
	}
}

func TestStoreSaveServePathAndRemove(t *testing.T) {
	s, err := NewStore(filepath.Join(t.TempDir(), "nested"))
	if err != nil {
		t.Fatal(err)
	}
	name, err := s.Save([]byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	if !ValidFileName(name) {
		t.Fatalf("saved name %q should be valid", name)
	}
	p, ok := s.Path(name)
	if !ok {
		t.Fatal("path should resolve")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(name); err != nil {
		t.Fatalf("removing twice must not fail: %v", err)
	}
}

func TestPathRejectsTraversalAndStrangeNames(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../etc/passwd", "..", "", "a.jpg", "/abs.jpg", "0198a000-0000-7000-8000-000000000000.png", "0198a000-0000-7000-8000-000000000000.jpg/../x"} {
		if _, ok := s.Path(name); ok {
			t.Errorf("%q must be rejected", name)
		}
	}
}
