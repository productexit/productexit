package execdoc

import (
	"fmt"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/text/unicode/norm"
)

// The Go fonts, which cover Latin, Greek, Cyrillic and the common currency signs.
var fontData = map[string][]byte{fontRegular: goregular.TTF, fontBold: gobold.TTF, fontMono: gomono.TTF}

const (
	fontRegular = "go"
	fontBold    = "gobold"
	fontMono    = "gomono"
)

var parsedFonts = sync.OnceValues(func() ([]*sfnt.Font, error) {
	out := make([]*sfnt.Font, 0, len(fontData))
	for _, name := range []string{fontRegular, fontBold, fontMono} {
		f, err := sfnt.Parse(fontData[name])
		if err != nil {
			return nil, fmt.Errorf("execdoc: font %s: %w", name, err)
		}
		out = append(out, f)
	}
	return out, nil
})

// cleaner makes user text safe and printable. substituted is set when a
// character had to be written as its code point.
type cleaner struct {
	buf         sfnt.Buffer
	substituted bool
}

func (c *cleaner) printable(r rune) bool {
	fonts, err := parsedFonts()
	if err != nil {
		return false
	}
	for _, f := range fonts {
		if i, err := f.GlyphIndex(&c.buf, r); err != nil || i == 0 {
			return false
		}
	}
	return true
}

// line returns s as one printable line. Line breaks and other white space become
// spaces; control, formatting (including bidirectional overrides and zero-width
// characters) and unsupported characters are written as [U+XXXX], so nothing is
// hidden or reordered.
func (c *cleaner) line(s string) string {
	var b strings.Builder
	for _, r := range norm.NFC.String(strings.ToValidUTF8(s, "\uFFFD")) {
		switch {
		case r == '\n' || r == '\r' || r == '\t' || unicode.Is(unicode.Zs, r) || r == '\u2028' || r == '\u2029':
			b.WriteByte(' ')
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || !c.printable(r):
			c.substituted = true
			fmt.Fprintf(&b, "[U+%04X]", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// block returns the lines of a multi-line text, each cleaned.
func (c *cleaner) block(s string) []string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n", "\t", "    ").Replace(s)
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(c.line(l), " ")
	}
	return lines
}
