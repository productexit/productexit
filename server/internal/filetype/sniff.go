// Package filetype decides what an uploaded data-room file is from its bytes.
package filetype

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"unicode/utf8"
)

// Allowed data-room types. The name is the sniffed MIME type.
const (
	PDF  = "application/pdf"
	PNG  = "image/png"
	JPEG = "image/jpeg"
	GIF  = "image/gif"
	WEBP = "image/webp"
	CSV  = "text/csv"
	XLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	DOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	TXT  = "text/plain"
	ZIP  = "application/zip"
)

// Sniff reports the MIME type of an allowed file. ok is false for anything else,
// including a file whose name claims a type its bytes don't have.
func Sniff(b []byte) (mime string, ok bool) {
	if len(b) == 0 {
		return "", false
	}
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return PDF, true
	case bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return PNG, true
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return JPEG, true
	case bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a")):
		return GIF, true
	case len(b) > 12 && bytes.HasPrefix(b, []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return WEBP, true
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		return zipKind(b)
	default:
		return textKind(b)
	}
}

// IsImage reports whether mime is a data-room image, which is served unmodified.
func IsImage(mime string) bool {
	switch mime {
	case PNG, JPEG, GIF, WEBP:
		return true
	default:
		return false
	}
}

const maxZipEntries = 50_000

func zipKind(b []byte) (string, bool) {
	// Every entry costs memory, and a zip can list a million in a few megabytes.
	if bytes.Count(b, []byte("PK\x01\x02")) > maxZipEntries {
		return "", false
	}
	r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", false
	}
	xlsx, docx, typed := false, false, false
	for _, f := range r.File {
		name := f.Name
		switch {
		case name == "[Content_Types].xml":
			// An Office file has one. Reading each of thousands would take minutes.
			if typed {
				continue
			}
			typed = true
			body, err := readZip(f, 1<<20)
			if err != nil {
				return "", false
			}
			if strings.Contains(body, "spreadsheetml") {
				xlsx = true
			}
			if strings.Contains(body, "wordprocessingml") {
				docx = true
			}
		case strings.HasPrefix(name, "xl/"):
			xlsx = true
		case strings.HasPrefix(name, "word/"):
			docx = true
		}
	}
	switch {
	case xlsx:
		return XLSX, true
	case docx:
		return DOCX, true
	default:
		return ZIP, true
	}
}

func readZip(f *zip.File, limit int64) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer func() { _ = rc.Close() }()
	buf, err := io.ReadAll(io.LimitReader(rc, limit))
	return string(buf), err
}

func textKind(b []byte) (string, bool) {
	if !utf8.Valid(b) || bytes.Contains(b, []byte{0}) {
		return "", false
	}
	// HTML, XML and scripts are not diligence documents we will serve inline.
	trim := bytes.TrimSpace(b)
	if len(trim) > 0 && (trim[0] == '<' || bytes.HasPrefix(bytes.ToLower(trim), []byte("<!doctype"))) {
		return "", false
	}
	controls := 0
	for _, r := range string(b) {
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			controls++
		}
	}
	if controls > 0 {
		return "", false
	}
	s := string(b)
	if strings.ContainsAny(s, ",\t;") && strings.ContainsAny(s, "\n\r") {
		return CSV, true
	}
	return TXT, true
}
