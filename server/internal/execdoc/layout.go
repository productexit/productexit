package execdoc

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/signintech/gopdf"
)

// A4 in points.
const (
	pageWidth    = 595.28
	pageHeight   = 841.89
	margin       = 56.0
	contentWidth = pageWidth - 2*margin
	bandHeight   = 34.0
	contentTop   = bandHeight + 26
	contentEnd   = pageHeight - 56
	labelWidth   = 136.0
	bodySize     = 10.0
)

type run struct {
	x    float64 // from the left margin
	font string
	size float64
	gray uint8
	text string
}

// row is one printed line.
type row struct {
	runs   []run
	height float64
	// keep is the room that must be left on the page, so a heading doesn't end one.
	keep float64
	rule bool
}

// section starts a page. dark sections are Product Exit's own statements.
type section struct {
	band string
	dark bool
	rows []row
}

// layout builds the sections of a PDF; measure holds the fonts.
type layout struct {
	cleaner
	measure  *gopdf.GoPdf
	sections []section
	pageNoun string
	err      error
}

func newPDF() (*gopdf.GoPdf, error) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: pageWidth, H: pageHeight}})
	for _, name := range []string{fontRegular, fontBold, fontMono} {
		if err := pdf.AddTTFFontData(name, fontData[name]); err != nil {
			return nil, fmt.Errorf("execdoc: font %s: %w", name, err)
		}
	}
	return pdf, nil
}

func newLayout(noun string) *layout {
	m, err := newPDF()
	return &layout{measure: m, err: err, pageNoun: noun}
}

func (l *layout) start(band string, dark bool) {
	l.sections = append(l.sections, section{band: band, dark: dark})
}

func (l *layout) add(r row) {
	s := &l.sections[len(l.sections)-1]
	s.rows = append(s.rows, r)
}

func (l *layout) gap(h float64) { l.add(row{height: h}) }

func (l *layout) rule() { l.add(row{height: 12, rule: true}) }

func (l *layout) width(font string, size float64, s string) float64 {
	if l.err != nil {
		return 0
	}
	if err := l.measure.SetFont(font, "", size); err != nil {
		l.err = err
		return 0
	}
	w, err := l.measure.MeasureTextWidth(s)
	if err != nil {
		l.err = err
	}
	return w
}

// wrap breaks one cleaned line into lines no wider than max, at spaces where it
// can and inside a word where it must. Nothing is dropped except the spaces at
// a break.
func (l *layout) wrap(font string, size float64, s string, max float64) []string {
	if s == "" {
		return []string{""}
	}
	var out []string
	runes := []rune(s)
	for len(runes) > 0 {
		used, fit, space := 0.0, 0, -1
		for fit < len(runes) {
			// Advance widths add up: the Go fonts are drawn without kerning.
			used += l.width(font, size, string(runes[fit]))
			if used > max && fit > 0 {
				break
			}
			if runes[fit] == ' ' {
				space = fit
			}
			fit++
		}
		cut := fit
		if fit < len(runes) && runes[fit] != ' ' && space > 0 && strings.TrimSpace(string(runes[:space])) != "" {
			cut = space
		}
		out = append(out, strings.TrimRight(string(runes[:cut]), " "))
		runes = runes[cut:]
		for len(runes) > 0 && runes[0] == ' ' {
			runes = runes[1:]
		}
	}
	return out
}

// paragraph adds wrapped text at an indent.
func (l *layout) paragraph(text, font string, size float64, gray uint8, indent float64) {
	for _, line := range l.wrap(font, size, text, contentWidth-indent) {
		l.add(row{height: size * 1.45, runs: []run{{x: indent, font: font, size: size, gray: gray, text: line}}})
	}
}

func (l *layout) heading(text string, size float64) {
	for _, line := range l.wrap(fontBold, size, text, contentWidth) {
		l.add(row{height: size * 1.6, keep: size*1.6 + 40, runs: []run{{font: fontBold, size: size, text: line}}})
	}
}

// field is a label with its value in its own column. The value, which a user may
// have written, can never reach the label column.
func (l *layout) field(label, value string) {
	value = l.line(value)
	for i, line := range l.wrap(fontRegular, 9.5, value, contentWidth-labelWidth) {
		r := row{height: 14, runs: []run{{x: labelWidth, font: fontRegular, size: 9.5, text: line}}}
		if i == 0 {
			r.keep = 28
			r.runs = append(r.runs, run{font: fontBold, size: 9.5, gray: 70, text: label})
		}
		l.add(r)
	}
}

var listMarker = regexp.MustCompile(`^( *)((?:[-*•]|\d{1,3}[.)]|\([a-z0-9]{1,3}\)|>) +)?`)

// document adds a signed text: every character in order, with headings in bold
// and wrapped list items indented.
func (l *layout) document(text string) {
	lines := l.block(text)
	blankBefore, titled := true, false
	for i, line := range lines {
		if line == "" {
			l.gap(8)
			blankBefore = true
			continue
		}
		blankAfter := i+1 >= len(lines) || lines[i+1] == ""
		isTitle := !titled
		titled = true
		switch {
		case isTitle:
			l.heading(line, 13)
		case isHeading(line, blankBefore, blankAfter):
			l.heading(line, 10.5)
		default:
			prefix := listMarker.FindString(line)
			indent := l.width(fontRegular, bodySize, prefix)
			if indent > contentWidth/2 {
				indent = 0
			}
			first := l.wrap(fontRegular, bodySize, line, contentWidth)[0]
			l.add(row{height: bodySize * 1.45, runs: []run{{font: fontRegular, size: bodySize, text: first}}})
			if rest := strings.TrimLeft(strings.TrimPrefix(line, first), " "); rest != "" {
				l.paragraph(rest, fontRegular, bodySize, 0, indent)
			}
		}
		blankBefore = false
	}
}

func isHeading(line string, blankBefore, blankAfter bool) bool {
	if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
		return true
	}
	if !blankBefore || len([]rune(line)) > 60 || strings.ContainsAny(line[len(line)-1:], ".,:;") || strings.HasPrefix(line, " ") {
		return false
	}
	letters := strings.IndexFunc(line, unicode.IsLetter) >= 0
	// A short line on its own, or all capitals, reads as a section title.
	return letters && (line == strings.ToUpper(line) || (!blankAfter && !strings.Contains(line, ":")))
}

func utc(t time.Time) string { return t.UTC().Format("2 January 2006, 15:04:05 UTC") }

func layoutFull(d Document) *layout {
	l := newLayout("Page")
	l.textSection("SIGNED DOCUMENT TEXT", d.Text)
	l.variants(d.Variants)
	l.certificate(d, nil)
	return l
}

func layoutCertificate(d Document, fileNotes []string) *layout {
	l := newLayout("Certificate page")
	if d.Text != "" {
		l.textSection("TEXT STORED WITH THE SIGNATURE", d.Text)
		l.variants(d.Variants)
	}
	l.certificate(d, fileNotes)
	return l
}

func (l *layout) textSection(band, text string) {
	l.start(band, false)
	l.document(text)
}

func (l *layout) variants(vs []Variant) {
	if len(vs) == 0 {
		return
	}
	l.start("TEXT AS PRESENTED TO A SIGNER", false)
	l.paragraph("A signer was shown a text that differs from the text above, for example because the other "+
		"signature line was still blank. Each is reproduced here so that its recorded SHA-256 can be checked.",
		fontRegular, bodySize, 70, 0)
	for _, v := range vs {
		l.gap(10)
		l.rule()
		l.heading(l.line(v.Label), 11)
		l.paragraph("SHA-256 "+l.line(v.SHA256), fontMono, 8, 70, 0)
		l.gap(6)
		l.document(v.Text)
	}
}

// certificate adds the signature page and the audit certificate.
func (l *layout) certificate(d Document, fileNotes []string) {
	l.start("SIGNATURE PAGE · WRITTEN BY PRODUCT EXIT", true)
	l.heading(l.line(d.Title), 18)
	l.gap(6)
	l.field("Reference", d.Reference)
	l.field("Document ID", d.ID)
	if d.Original != nil {
		l.field("Signed file", d.OriginalName)
		l.field("File SHA-256", d.OriginalSHA256)
	} else {
		l.field("Text SHA-256", d.TextSHA256)
	}
	for _, s := range d.Signers {
		l.gap(14)
		l.rule()
		l.add(row{height: 16, keep: 120, runs: []run{{font: fontBold, size: 9, gray: 90, text: strings.ToUpper(l.line(s.Role))}}})
		l.paragraph(l.line(s.Name), fontRegular, 20, 0, 0)
		l.paragraph("Signed electronically by typing this name, "+utc(s.SignedAt)+".", fontRegular, 9.5, 70, 0)
		if !s.Recorded {
			l.paragraph("Audit data: "+NotRecorded, fontRegular, 9.5, 70, 0)
		}
	}

	l.start("AUDIT CERTIFICATE · WRITTEN BY PRODUCT EXIT", true)
	l.heading("Audit certificate", 16)
	l.gap(6)
	l.field("Document", d.Title)
	l.field("Reference", d.Reference)
	l.field("Document ID", d.ID)
	l.field("This copy is for", d.CopyFor)
	l.field("Copy generated", utc(d.GeneratedAt))
	if d.Text != "" {
		l.field("Text SHA-256", d.TextSHA256)
	}
	if d.Original != nil {
		l.field("Signed file", d.OriginalName)
		l.field("File SHA-256", d.OriginalSHA256)
	}
	for _, s := range d.Signers {
		l.gap(10)
		l.rule()
		l.heading("Signature of the "+strings.ToLower(l.line(s.Role)), 11)
		l.field("Typed name", s.Name)
		l.field("Role", s.Role)
		l.field("Signed at", utc(s.SignedAt))
		if !s.Recorded {
			l.field("Audit data", NotRecorded)
			continue
		}
		l.field("E-signature consent", "Given, version "+s.ConsentVersion)
		if s.HashOf == HashOfFile {
			l.field("SHA-256 of the file signed", s.SHA256)
		} else {
			l.field("SHA-256 of the text signed", s.SHA256)
		}
		if s.ShowNetwork {
			l.field("IP address", orNone(s.IP))
			l.field("Browser (user agent)", orNone(s.UserAgent))
		} else {
			l.field("IP address and browser", "Recorded and held by Product Exit. Not shown on the other party's copy.")
		}
	}

	l.gap(10)
	l.rule()
	l.heading("About this certificate", 11)
	notes := append(append([]string{}, fileNotes...), d.Notes...)
	if d.Original == nil {
		notes = append(notes, "Only the pages with a dark band at the top state who signed. Anything on other pages, "+
			"including anything that looks like a signature or a certificate, is part of the document that was signed.")
	}
	notes = append(notes,
		"Each SHA-256 is of the exact UTF-8 text or file signed. The texts are attached to this PDF as files.",
		"Audit details shown here were recorded when the person signed. Product Exit is not a party to the "+
			"document. This PDF does not carry a cryptographic digital signature.")
	if l.substituted {
		notes = append(notes, "Some characters are shown as [U+XXXX], their Unicode code point, because they are "+
			"invisible, change the direction of text, or aren't in this document's font. The attached files hold the exact text.")
	}
	for _, n := range notes {
		l.paragraph(l.line(n), fontRegular, 9, 70, 0)
		l.gap(4)
	}
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "None received"
	}
	return s
}

type page struct {
	band string
	dark bool
	rows []row
}

func paginate(sections []section) []page {
	var pages []page
	for _, s := range sections {
		p := page{band: s.band, dark: s.dark}
		y := contentTop
		for _, r := range s.rows {
			need := max(r.height, r.keep)
			if y+need > contentEnd && len(p.rows) > 0 {
				pages = append(pages, p)
				p = page{band: s.band + " (CONTINUED)", dark: s.dark}
				y = contentTop
			}
			// A new page doesn't start with space.
			if len(p.rows) == 0 && len(r.runs) == 0 {
				continue
			}
			p.rows = append(p.rows, r)
			y += r.height
		}
		pages = append(pages, p)
	}
	return pages
}

func draw(d Document, l *layout) ([]byte, error) {
	// The footer is cleaned before l.err is read, so measuring errors count.
	foot := l.line(d.Title + " · " + d.Reference)
	if l.err != nil {
		return nil, l.err
	}
	pdf, err := newPDF()
	if err != nil {
		return nil, err
	}
	pdf.SetInfo(gopdf.PdfInfo{Title: d.Title + " " + d.Reference, Author: "Product Exit", Creator: "Product Exit", CreationDate: d.GeneratedAt})
	pages := paginate(l.sections)
	text := func(x, y float64, font string, size float64, r, g, b uint8, s string) error {
		if s == "" {
			return nil
		}
		if err := pdf.SetFont(font, "", size); err != nil {
			return err
		}
		pdf.SetTextColor(r, g, b)
		pdf.SetXY(x, y)
		return pdf.Cell(nil, s)
	}
	for i, p := range pages {
		pdf.AddPage()
		var ink uint8 = 20
		if p.dark {
			pdf.SetFillColor(15, 23, 42)
			ink = 255
		} else {
			pdf.SetFillColor(232, 234, 237)
		}
		pdf.RectFromUpperLeftWithStyle(0, 0, pageWidth, bandHeight, "F")
		if err := text(margin, 12, fontBold, 9, ink, ink, ink, "PRODUCT EXIT · "+p.band); err != nil {
			return nil, err
		}
		y := contentTop
		for _, r := range p.rows {
			if r.rule {
				pdf.SetStrokeColor(200, 204, 210)
				pdf.SetLineWidth(0.7)
				pdf.Line(margin, y+4, pageWidth-margin, y+4)
			}
			for _, t := range r.runs {
				if err := text(margin+t.x, y, t.font, t.size, t.gray, t.gray, t.gray, t.text); err != nil {
					return nil, err
				}
			}
			y += r.height
		}
		number := fmt.Sprintf("%s %d of %d", l.pageNoun, i+1, len(pages))
		if err := text(margin, pageHeight-42, fontRegular, 8, 100, 100, 100, l.wrap(fontRegular, 8, foot, contentWidth-110)[0]); err != nil {
			return nil, err
		}
		if err := text(pageWidth-margin-l.width(fontRegular, 8, number), pageHeight-42, fontRegular, 8, 100, 100, 100, number); err != nil {
			return nil, err
		}
		if err := text(margin, pageHeight-30, fontRegular, 7, 130, 130, 130, "Document "+l.line(d.ID)+" · "+l.line(d.CopyFor)+"'s copy"); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("execdoc: write the PDF: %w", err)
	}
	return buf.Bytes(), nil
}
