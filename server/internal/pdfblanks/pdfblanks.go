// Package pdfblanks looks for unfilled blanks in a PDF a seller uploads as
// their own NDA: "[BRACKETED]" points and "____" lines. It is a best-effort
// check, not a parser of every PDF: it reads the text-showing operators of each
// page (and of form XObjects the page draws) as single-byte text, which works
// for PDFs exported from word processors with standard fonts. Text in embedded
// CID fonts, scanned pages and outlined text can't be read; Find reports those
// as unreadable so the seller is asked to check the file by eye.
package pdfblanks

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/productexit/productexit/server/internal/gate"
	"github.com/productexit/productexit/server/internal/pdfguard"
)

const (
	maxPages    = 60
	maxContent  = 8 << 20 // decoded content bytes read across all pages
	maxBlanks   = 20
	minLetters  = 40 // fewer readable letters than this means the text wasn't extracted
	minPrintPct = 85 // share of printable characters in readable text
)

// Result is what the check found.
type Result struct {
	// Readable is false when too little text could be extracted to say whether
	// the document has blanks.
	Readable bool
	// Blanks are the blanks found, in order, each at most once. A "____" line
	// is shown with the words just before it ("Governing law: ____").
	Blanks []string
}

// Find extracts the PDF's text and lists its blanks. A file pdfcpu can't open
// (encrypted, damaged) is unreadable, not an error. One that needs too much
// memory is pdfguard.ErrTooLarge and must not be kept.
func Find(c context.Context, pdf []byte) (Result, error) {
	text, ok, err := Text(c, pdf)
	if err != nil || !ok {
		return Result{}, err
	}
	return Result{Readable: true, Blanks: blanksIn(text)}, nil
}

// Text returns the text a PDF shows, page by page, and whether enough of it was
// readable to trust.
func Text(c context.Context, pdf []byte) (string, bool, error) {
	var text string
	err := pdfguard.Run(c, func(c context.Context) error {
		var err error
		text, err = extract(c, pdf)
		return err
	})
	if errors.Is(err, pdfguard.ErrTooLarge) || gate.Busy(err) || c.Err() != nil {
		return "", false, err
	}
	if err != nil {
		return "", false, nil //nolint:nilerr // a file pdfcpu can't open is unreadable, not an error
	}
	return text, readable(text), nil
}

func extract(c context.Context, pdf []byte) (string, error) {
	conf := pdfguard.Conf()
	conf.ValidationMode = model.ValidationRelaxed
	ctx, err := api.ReadAndValidate(c, bytes.NewReader(pdf), conf)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	budget := maxContent
	for page := 1; page <= ctx.PageCount && page <= maxPages && budget > 0; page++ {
		d, _, _, err := ctx.PageDict(c, page, true)
		if err != nil || d == nil {
			continue
		}
		if content, err := ctx.PageContent(d, page); err == nil {
			budget -= len(content)
			b.WriteString(showText(content))
			b.WriteByte('\n')
		}
		for _, content := range formContents(ctx, d, &budget) {
			b.WriteString(showText(content))
			b.WriteByte('\n')
		}
	}
	return b.String(), c.Err()
}

// formContents decodes the form XObjects in a page's resources (one level).
func formContents(ctx *model.Context, page types.Dict, budget *int) [][]byte {
	res, err := ctx.DereferenceDict(page["Resources"])
	if err != nil || res == nil {
		return nil
	}
	xobjects, err := ctx.DereferenceDict(res["XObject"])
	if err != nil || xobjects == nil {
		return nil
	}
	var out [][]byte
	for _, o := range xobjects {
		if *budget <= 0 {
			break
		}
		sd, _, err := ctx.DereferenceStreamDict(o)
		if err != nil || sd == nil {
			continue
		}
		if st := sd.Subtype(); st == nil || *st != "Form" {
			continue
		}
		if err := sd.DecodeWithLimit(ctx.DecodeLimit()); err != nil {
			continue
		}
		*budget -= len(sd.Content)
		out = append(out, sd.Content)
	}
	return out
}

func readable(text string) bool {
	letters, printable, total := 0, 0, 0
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		total++
		if r >= 0x20 && r < 0x7f || unicode.IsLetter(r) {
			printable++
		}
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= minLetters && printable*100 >= total*minPrintPct
}

var (
	// A bracketed point with at least two letters in it: "[NAME]", "[Date]",
	// "[insert address]". "[1]" and "[ ]" are not blanks.
	bracketed = regexp.MustCompile(`\[[^\[\]]{1,160}\]`)
	// A fill-in line of four or more underscores, with up to 40 characters of
	// the same line before it.
	underline = regexp.MustCompile(`([^\n_]{0,40})_{4,}`)
	spaces    = regexp.MustCompile(`\s+`)
)

// blanksIn lists the blanks in extracted text.
func blanksIn(text string) []string {
	type hit struct {
		at   int
		text string
	}
	var hits []hit
	for _, m := range bracketed.FindAllStringIndex(text, -1) {
		s := strings.TrimSpace(spaces.ReplaceAllString(text[m[0]:m[1]], " "))
		if countLetters(s) >= 2 {
			hits = append(hits, hit{m[0], s})
		}
	}
	for _, m := range underline.FindAllStringSubmatchIndex(text, -1) {
		label := strings.TrimSpace(spaces.ReplaceAllString(text[m[2]:m[3]], " "))
		s := "____"
		if label != "" {
			s = label + " ____"
		}
		hits = append(hits, hit{m[0], s})
	}
	// In document order.
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].at < hits[j-1].at; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, h := range hits {
		if seen[h.text] {
			continue
		}
		seen[h.text] = true
		out = append(out, h.text)
		if len(out) == maxBlanks {
			break
		}
	}
	return out
}

func countLetters(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

// showText returns the strings a content stream shows with Tj, TJ, ' and ".
// Strings are read as single-byte (WinAnsi/PDFDoc, close enough to Latin-1).
func showText(content []byte) string {
	var (
		out     strings.Builder
		strs    []string // string operands since the last operator
		inArray bool
		array   strings.Builder
	)
	n := len(content)
	for i := 0; i < n; {
		c := content[i]
		switch {
		case c == '%':
			for i < n && content[i] != '\n' && content[i] != '\r' {
				i++
			}
		case c == '(':
			s, next := literal(content, i)
			i = next
			if inArray {
				array.WriteString(s)
			} else {
				strs = append(strs, s)
			}
		case c == '<' && i+1 < n && content[i+1] == '<':
			i += 2
		case c == '>' && i+1 < n && content[i+1] == '>':
			i += 2
		case c == '<':
			s, next := hexString(content, i)
			i = next
			if inArray {
				array.WriteString(s)
			} else {
				strs = append(strs, s)
			}
		case c == '[':
			inArray = true
			array.Reset()
			i++
		case c == ']':
			inArray = false
			strs = append(strs, array.String())
			i++
		case isSpace(c):
			i++
		case c == '/':
			i++
			for i < n && !isSpace(content[i]) && !isDelim(content[i]) {
				i++
			}
			strs = strs[:0]
		default:
			start := i
			for i < n && !isSpace(content[i]) && !isDelim(content[i]) {
				i++
			}
			if i == start {
				i++
				continue
			}
			tok := string(content[start:i])
			if inArray {
				// A large negative adjustment inside TJ is a word gap.
				if len(tok) > 1 && tok[0] == '-' && len(strings.TrimLeft(tok[1:], "0123456789.")) == 0 && len(tok) >= 4 {
					array.WriteByte(' ')
				}
				continue
			}
			if tok[0] >= '0' && tok[0] <= '9' || tok[0] == '-' || tok[0] == '.' || tok[0] == '/' || tok[0] == '+' {
				continue // a number or a name operand
			}
			switch tok {
			case "Tj", "TJ":
				if len(strs) > 0 {
					out.WriteString(strs[len(strs)-1])
				}
			case "'", "\"":
				out.WriteByte('\n')
				if len(strs) > 0 {
					out.WriteString(strs[len(strs)-1])
				}
			case "Td", "TD", "Tm":
				out.WriteByte(' ')
			case "T*", "BT", "ET":
				out.WriteByte('\n')
			case "ID":
				// Inline image data runs to "EI".
				if j := bytes.Index(content[i:], []byte("EI")); j >= 0 {
					i += j + 2
				} else {
					i = n
				}
			}
			strs = strs[:0]
		}
	}
	return out.String()
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isDelim(c byte) bool {
	return strings.IndexByte("()<>[]{}/%", c) >= 0
}

// literal reads a (string) starting at content[i] == '('.
func literal(content []byte, i int) (string, int) {
	var b strings.Builder
	depth := 0
	n := len(content)
	for i < n {
		c := content[i]
		switch {
		case c == '\\' && i+1 < n:
			i++
			e := content[i]
			switch e {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'b', 'f':
			case '\r', '\n':
				if e == '\r' && i+1 < n && content[i+1] == '\n' {
					i++
				}
			default:
				if e >= '0' && e <= '7' {
					v := 0
					k := 0
					for k < 3 && i < n && content[i] >= '0' && content[i] <= '7' {
						v = v*8 + int(content[i]-'0')
						i++
						k++
					}
					b.WriteRune(rune(byte(v)))
					continue
				}
				b.WriteRune(rune(e))
			}
			i++
		case c == '(':
			depth++
			if depth > 1 {
				b.WriteByte(c)
			}
			i++
		case c == ')':
			depth--
			i++
			if depth == 0 {
				return b.String(), i
			}
			b.WriteByte(c)
		default:
			b.WriteRune(rune(c))
			i++
		}
	}
	return b.String(), i
}

// hexString reads a <hex string> starting at content[i] == '<'.
func hexString(content []byte, i int) (string, int) {
	i++
	var b strings.Builder
	hi, have := 0, false
	for i < len(content) && content[i] != '>' {
		v, ok := hexVal(content[i])
		i++
		if !ok {
			continue
		}
		if have {
			b.WriteByte(byte(hi<<4&0xf0 | v&0x0f)) //nolint:gosec // two hex digits, 0-255
			have = false
		} else {
			hi, have = v, true
		}
	}
	if have {
		b.WriteRune(rune(hi << 4))
	}
	return b.String(), i + 1
}

func hexVal(c byte) (int, bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	}
	return 0, false
}
