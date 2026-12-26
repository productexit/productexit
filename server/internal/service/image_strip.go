package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"time"

	"golang.org/x/image/webp"

	"github.com/productexit/productexit/server/internal/gate"
)

// maxImagePixels bounds decoding so a small file can't expand into gigabytes.
// A 12-megapixel phone photo fits.
const maxImagePixels = 16_000_000

// Decoding takes four to eight bytes a pixel, so images are decoded one at a time.
var imageDecoding = gate.New(1, 15*time.Second).Using(8 * maxImagePixels)

var errBadImage = errors.New("undecodable image")

// stripImageMetadata removes EXIF, GPS, XMP and text metadata from an upload.
// JPEG and PNG are decoded and re-encoded in the same format (the standard
// encoders write none). WebP has no encoder in the dependencies, so its RIFF
// container is rewritten without the EXIF and XMP chunks.
func stripImageMetadata(ctx context.Context, data []byte, ext string) ([]byte, error) {
	leave, err := imageDecoding.Enter(ctx)
	if err != nil {
		return nil, err
	}
	defer leave()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if ext == ".webp" {
		cfg, err = webp.DecodeConfig(bytes.NewReader(data))
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxImagePixels {
		return nil, errBadImage
	}
	var out bytes.Buffer
	switch ext {
	case ".jpg":
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, errBadImage
		}
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 92}); err != nil {
			return nil, errBadImage
		}
	case ".png":
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, errBadImage
		}
		if err := png.Encode(&out, img); err != nil {
			return nil, errBadImage
		}
	case ".webp":
		return stripWebP(data)
	default:
		return nil, errBadImage
	}
	return out.Bytes(), nil
}

// decodeStored decodes a stored logo within the same limits, or returns nil.
func decodeStored(ctx context.Context, data []byte) image.Image {
	leave, err := imageDecoding.Enter(ctx)
	if err != nil {
		return nil
	}
	defer leave()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxImagePixels {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return img
}

// stripWebP copies a WebP file without its EXIF and XMP chunks and clears the
// matching VP8X flags. ICC profiles stay: they describe colour, not a person.
func stripWebP(data []byte) ([]byte, error) {
	if len(data) < 12 {
		return nil, errBadImage
	}
	out := make([]byte, 0, len(data))
	out = append(out, data[:12]...)
	for pos := 12; pos < len(data); {
		if pos+8 > len(data) {
			return nil, errBadImage
		}
		tag := string(data[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		end := pos + 8 + size + size%2
		if pos+8+size > len(data) {
			return nil, errBadImage
		}
		if end > len(data) {
			end = len(data)
		}
		chunk := data[pos:end]
		switch tag {
		case "EXIF", "XMP ":
		case "VP8X":
			chunk = append([]byte(nil), chunk...)
			if len(chunk) > 8 {
				chunk[8] &^= 0x08 | 0x04 // EXIF and XMP flags
			}
			out = append(out, chunk...)
		default:
			out = append(out, chunk...)
		}
		pos = end
	}
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8)) //nolint:gosec // RIFF sizes are 32-bit and the input is size-limited
	if _, err := webp.DecodeConfig(bytes.NewReader(out)); err != nil {
		return nil, errBadImage
	}
	return out, nil
}
