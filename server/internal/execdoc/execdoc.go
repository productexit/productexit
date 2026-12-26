// Package execdoc renders the executed copy of a signed document: the signed
// text, a signature page and an audit certificate. It is pure Go and does no
// I/O.
//
// The text, names and browser details are written by users. They are cleaned of
// control and direction-changing characters, and every page says which section
// it belongs to in a band that body text can't draw, so nothing a user types
// can pass for a signature or certificate page.
package execdoc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/productexit/productexit/server/internal/gate"
	"github.com/productexit/productexit/server/internal/pdfguard"
)

// How a signer's SHA-256 was taken.
const (
	HashOfText = "text"
	HashOfFile = "pdf"
)

// NotRecorded is printed where no audit data exists for a signature.
const NotRecorded = "Not recorded. This signature was made before Product Exit kept signature audit records."

// Document is one party's executed copy.
type Document struct {
	Title     string // e.g. "Asset purchase agreement"
	Reference string // deal reference or listing id
	ID        string // the executed document's id, the same on both parties' copies
	CopyFor   string // "Buyer" or "Seller"

	// Text is the signed text, exactly. TextSHA256 is its hash.
	Text       string
	TextSHA256 string
	// Variants are the texts a signer was shown that differ from Text, such as a
	// letter whose signature lines were still blank.
	Variants []Variant

	Signers []Signer
	Notes   []string // plain statements for the certificate

	// Original is the seller's own NDA, when the signature is on a file. The
	// certificate is added after its pages.
	Original       []byte
	OriginalName   string
	OriginalSHA256 string

	GeneratedAt time.Time
}

// Variant is a text a signer was shown that differs from the executed text.
type Variant struct {
	Label  string
	Text   string
	SHA256 string
}

// Signer is one required signature.
type Signer struct {
	Role     string // "Buyer" or "Seller"
	Name     string // as typed
	SignedAt time.Time

	// Recorded is false when no audit record exists; the fields below are then empty.
	Recorded       bool
	ConsentVersion string
	SHA256         string
	HashOf         string // HashOfText or HashOfFile

	// ShowNetwork prints the IP address and browser: only on the signer's own copy.
	ShowNetwork bool
	IP          string
	UserAgent   string
}

// The largest original file kept inside the copy as an attachment, so the
// recorded hash can be checked against it.
const maxEmbeddedOriginal = 7 << 20

// Render returns the PDF. The exact signed texts are also attached to it as
// files, byte for byte, so their hashes can be checked.
func Render(c context.Context, d Document) ([]byte, error) {
	if len(d.Signers) == 0 {
		return nil, errors.New("execdoc: a document needs a signer")
	}
	if d.Original != nil {
		return renderOverFile(c, d)
	}
	if strings.TrimSpace(d.Text) == "" {
		return nil, errors.New("execdoc: a document needs its text")
	}
	pdf, err := draw(d, layoutFull(d))
	if err != nil {
		return nil, err
	}
	return attach(c, pdf, textFiles(d), d.GeneratedAt)
}

type file struct {
	name, desc string
	data       []byte
}

func textFiles(d Document) []file {
	files := []file{{"signed-text.txt", "The signed text, exactly. SHA-256 " + d.TextSHA256, []byte(d.Text)}}
	for i, v := range d.Variants {
		files = append(files, file{fmt.Sprintf("text-as-presented-%d.txt", i+1), v.Label + ". SHA-256 " + v.SHA256, []byte(v.Text)})
	}
	return files
}

// renderOverFile adds the certificate after the seller's own PDF. A file that
// can't be combined (encrypted or damaged) is attached to the certificate
// instead.
func renderOverFile(c context.Context, d Document) ([]byte, error) {
	var files []file
	if d.Text != "" {
		files = textFiles(d)
	}
	embed := len(d.Original) <= maxEmbeddedOriginal
	pages, countErr := pageCount(c, d.Original)
	if notItsFault(c, countErr) {
		return nil, countErr
	}
	if countErr == nil {
		note := []string{fmt.Sprintf("The first %d page(s) of this PDF are the file as the seller uploaded it. "+
			"Only the pages after page %d were written by Product Exit, whatever the earlier pages look like.", pages, pages)}
		if embed {
			note = append(note, "The uploaded file is also attached to this PDF, byte for byte, as signed-nda.pdf.")
		}
		cert, err := draw(d, layoutCertificate(d, note))
		if err != nil {
			return nil, err
		}
		attached := files
		if embed {
			attached = append(attached[:len(attached):len(attached)], originalFile(d))
		}
		out, err := merge(c, d.Original, cert)
		if err == nil {
			out, err = attach(c, out, attached, d.GeneratedAt)
		}
		if err == nil || notItsFault(c, err) {
			return out, err
		}
	}
	// The fallback never reads the seller's file, and always carries it.
	cert, err := draw(d, layoutCertificate(d, []string{
		"The seller's PDF could not be combined with this certificate, so it is attached to this PDF as signed-nda.pdf.",
	}))
	if err != nil {
		return nil, err
	}
	return attach(c, cert, append(files, originalFile(d)), d.GeneratedAt)
}

// notItsFault reports an error that says nothing about the file: the server was
// busy or stopping. The document is tried again instead of settling for the
// fallback, because a finished copy never changes.
func notItsFault(c context.Context, err error) bool {
	return err != nil && (gate.Busy(err) || c.Err() != nil)
}

func originalFile(d Document) file {
	return file{"signed-nda.pdf", "The signed file as uploaded. SHA-256 " + d.OriginalSHA256, d.Original}
}

// pageCount and merge read a user's file, so they run under pdfguard's limits,
// and a panic in the PDF library is an error here.
func pageCount(c context.Context, pdf []byte) (n int, err error) {
	err = pdfguard.Run(c, func(c context.Context) error {
		n, err = api.PageCount(c, bytes.NewReader(pdf), conf())
		return err
	})
	if err == nil && n < 1 {
		err = errors.New("execdoc: the file has no pages")
	}
	return n, err
}

func merge(c context.Context, first, second []byte) (out []byte, err error) {
	var buf bytes.Buffer
	err = pdfguard.Run(c, func(c context.Context) error {
		return api.MergeRaw(c, []io.ReadSeeker{bytes.NewReader(first), bytes.NewReader(second)}, &buf, false, conf())
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func attach(c context.Context, pdf []byte, files []file, when time.Time) (out []byte, err error) {
	if len(files) == 0 {
		return pdf, nil
	}
	err = pdfguard.Run(c, func(c context.Context) error {
		out, err = attachTo(c, pdf, files, when)
		return err
	})
	return out, err
}

func attachTo(c context.Context, pdf []byte, files []file, when time.Time) ([]byte, error) {
	ctx, err := api.ReadValidateAndOptimize(c, bytes.NewReader(pdf), conf(), nil)
	if err != nil {
		return nil, fmt.Errorf("execdoc: read the PDF: %w", err)
	}
	for _, f := range files {
		a := model.Attachment{Reader: bytes.NewReader(f.data), ID: f.name, FileName: f.name, Desc: f.desc, ModTime: &when}
		if err := ctx.AddAttachment(c, a, false); err != nil {
			return nil, fmt.Errorf("execdoc: attach %s: %w", f.name, err)
		}
	}
	var buf bytes.Buffer
	if err := api.WriteContext(c, ctx, &buf); err != nil {
		return nil, fmt.Errorf("execdoc: write the PDF: %w", err)
	}
	return buf.Bytes(), nil
}

func conf() *model.Configuration { return pdfguard.Conf() }
