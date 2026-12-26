package service

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func testImg() image.Image {
	m := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < 8; i++ {
		m.Set(i, i, color.RGBA{200, 10, 10, 255})
	}
	return m
}

func TestStripJPEGExif(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, testImg(), nil); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	payload := append([]byte("Exif\x00\x00"), []byte("GPSLatitude=40.7128N")...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	seg = append(seg, payload...)
	in := append(append(append([]byte{}, raw[:2]...), seg...), raw[2:]...)
	if !bytes.Contains(in, []byte("GPSLatitude")) {
		t.Fatal("fixture broken")
	}
	out, err := stripImageMetadata(t.Context(), in, ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("Exif")) || bytes.Contains(out, []byte("GPSLatitude")) {
		t.Fatal("metadata survived")
	}
	if _, err := jpeg.Decode(bytes.NewReader(out)); err != nil {
		t.Fatal(err)
	}
}

func TestStripPNGText(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, testImg()); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	data := []byte("Comment\x00GPSLatitude=40.7128N")
	chunk := make([]byte, 4, 12+len(data))
	binary.BigEndian.PutUint32(chunk, uint32(len(data)))
	chunk = append(chunk, []byte("tEXt")...)
	chunk = append(chunk, data...)
	crc := make([]byte, 4)
	binary.BigEndian.PutUint32(crc, crc32.ChecksumIEEE(chunk[4:]))
	chunk = append(chunk, crc...)
	in := append(append(append([]byte{}, raw[:33]...), chunk...), raw[33:]...)
	out, err := stripImageMetadata(t.Context(), in, ".png")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("tEXt")) || bytes.Contains(out, []byte("GPSLatitude")) {
		t.Fatal("text chunk survived")
	}
}

func TestStripRejectsGarbage(t *testing.T) {
	if _, err := stripImageMetadata(t.Context(), []byte{0xFF, 0xD8, 0xFF, 1, 2, 3}, ".jpg"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := stripImageMetadata(t.Context(), []byte("RIFF\x04\x00\x00\x00WEBP"), ".webp"); err == nil {
		t.Fatal("expected error")
	}
}

func TestStripRefusesHugeImages(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 5000, 4000))); err != nil {
		t.Fatal(err)
	}
	if _, err := stripImageMetadata(t.Context(), b.Bytes(), ".png"); err == nil {
		t.Fatal("a 20-megapixel image was decoded")
	}
	// The size a phone takes by default.
	b.Reset()
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 4032, 3024)), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := stripImageMetadata(t.Context(), b.Bytes(), ".jpg"); err != nil {
		t.Fatalf("a 12-megapixel photo: %v", err)
	}
}
