package filetype

import (
	"archive/zip"
	"bytes"
	"testing"
	"time"
)

func TestSniff(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13}
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xD9}
	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF")
	csv := []byte("month,mrr\n2026-01,1200\n")
	txt := []byte("The handover notes.\n")
	html := []byte("<html><script>alert(1)</script></html>")

	cases := []struct {
		name string
		in   []byte
		mime string
		ok   bool
	}{
		{"png", png, PNG, true},
		{"jpeg", jpeg, JPEG, true},
		{"pdf", pdf, PDF, true},
		{"csv", csv, CSV, true},
		{"txt", txt, TXT, true},
		{"html", html, "", false},
		{"script named later", []byte("#!/bin/sh\x00"), "", false},
		{"empty", nil, "", false},
		{"xlsx", xlsxBytes(t), XLSX, true},
		{"zip", zipBytes(t, "notes.txt", "hello"), ZIP, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mime, ok := Sniff(tc.in)
			if ok != tc.ok || mime != tc.mime {
				t.Fatalf("Sniff() = %q %v, want %q %v", mime, ok, tc.mime, tc.ok)
			}
		})
	}
}

func zipBytes(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func xlsxBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("[Content_Types].xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(`<Types><Override ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml" PartName="/xl/workbook.xml"/></Types>`)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A zip that lists thousands of compressed content-type parts used to take
// 21 seconds of CPU.
func TestZipWithManyContentTypeParts(t *testing.T) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	body := bytes.Repeat([]byte(" "), 1<<20)
	for range 500 {
		f, err := w.Create("[Content_Types].xml")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if mime, ok := Sniff(b.Bytes()); !ok || mime != ZIP {
		t.Fatalf("sniffed %q, %v", mime, ok)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("took %v", took)
	}

	b.Reset()
	w = zip.NewWriter(&b)
	for range maxZipEntries + 1 {
		if _, err := w.CreateRaw(&zip.FileHeader{Name: "a"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok := Sniff(b.Bytes()); ok {
		t.Fatal("a zip with too many entries was accepted")
	}
}
