// Package pdfstamp marks a downloaded PDF with the buyer's name.
package pdfstamp

import (
	"bytes"
	"context"
	"strings"
	"unicode"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/productexit/productexit/server/internal/pdfguard"
)

// Confidential stamps every page with a light diagonal mark and a footer line
// such as "Confidential · Priya Shah · 24 Nov 2026". Images are not passed here.
func Confidential(ctx context.Context, pdf []byte, line string) (out []byte, err error) {
	err = pdfguard.Run(ctx, func(ctx context.Context) error {
		out, err = stamp(ctx, pdf, line)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func stamp(ctx context.Context, pdf []byte, line string) ([]byte, error) {
	line = oneLine(line)
	conf := pdfguard.Conf()
	diag, err := api.TextWatermark(ctx, "Confidential", "font:Helvetica, points:48, scale:1 abs, pos:c, rot:45, fillc:#9ca3af, op:0.18", true, false, types.POINTS, conf)
	if err != nil {
		return nil, err
	}
	var mid bytes.Buffer
	if err := api.AddWatermarks(ctx, bytes.NewReader(pdf), &mid, nil, diag, conf); err != nil {
		return nil, err
	}
	footer, err := api.TextWatermark(ctx, line, "font:Helvetica, points:9, scale:1 abs, pos:bc, off:0 18, fillc:#374151, op:1, rot:0", true, false, types.POINTS, conf)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := api.AddWatermarks(ctx, bytes.NewReader(mid.Bytes()), &out, nil, footer, conf); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// oneLine keeps the stamp on a single Helvetica-safe line.
func oneLine(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case r < 32 || r > 255 || unicode.IsControl(r):
			b.WriteByte('?')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if len(out) > 180 {
		out = out[:180]
	}
	if out == "" {
		return "Confidential"
	}
	return out
}
