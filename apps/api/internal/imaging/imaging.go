// Package imaging validates, normalises and stores uploaded images.
//
// The upload type is decided from the file content, never from the client's name or Content-Type.
// Every accepted image is decoded and re-encoded as JPEG, which also strips metadata (EXIF/GPS)
// and any payload hidden in the original file.
package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png" // register PNG decoder
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"

	"github.com/google/uuid"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register WebP decoder
)

const (
	// MaxBytes is the largest accepted upload.
	MaxBytes = 2 << 20
	// MaxWidth is the width images are scaled down to.
	MaxWidth = 800
	// maxPixels guards against decompression bombs (a tiny file that decodes to a huge bitmap).
	maxPixels   = 25_000_000
	jpegQuality = 85
)

// Errors returned for bad uploads.
var (
	ErrTooLarge    = errors.New("image is larger than 2 MB")
	ErrUnsupported = errors.New("image must be JPEG, PNG or WebP")
	ErrCorrupt     = errors.New("image could not be read")
)

// Process validates raw upload bytes and returns a JPEG no wider than MaxWidth.
func Process(raw []byte) ([]byte, error) {
	if len(raw) > MaxBytes {
		return nil, ErrTooLarge
	}
	switch http.DetectContentType(raw) {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return nil, ErrUnsupported
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrCorrupt
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, ErrUnsupported
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, ErrCorrupt
	}

	w, h := cfg.Width, cfg.Height
	if w > MaxWidth {
		h = max(1, h*MaxWidth/w)
		w = MaxWidth
	}
	// Flatten onto white so transparent PNG/WebP regions do not turn black in JPEG.
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("encode jpeg: %w", err)
	}
	return out.Bytes(), nil
}

var fileNamePattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.jpg$`)

// ValidFileName reports whether name is a file name produced by Store.Save.
// Use it before touching the file system with a name that came from a request.
func ValidFileName(name string) bool { return fileNamePattern.MatchString(name) }

// Store keeps processed images in a directory.
type Store struct{ dir string }

// NewStore creates the directory if needed.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Save writes data under a new random name and returns that name.
func (s *Store) Save(data []byte) (string, error) {
	name := uuid.NewString() + ".jpg"
	if err := os.WriteFile(filepath.Join(s.dir, name), data, 0o600); err != nil {
		return "", fmt.Errorf("write image: %w", err)
	}
	return name, nil
}

// Path returns the file path for a stored image, or false if name is not a valid stored name.
func (s *Store) Path(name string) (string, bool) {
	if !ValidFileName(name) {
		return "", false
	}
	return filepath.Join(s.dir, name), true
}

// Remove deletes a stored image. A missing file is not an error.
func (s *Store) Remove(name string) error {
	p, ok := s.Path(name)
	if !ok {
		return nil
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove image: %w", err)
	}
	return nil
}

// ReadLimited reads at most MaxBytes+1 bytes so oversized uploads are detected without buffering them fully.
func ReadLimited(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, MaxBytes+1))
}
