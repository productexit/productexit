package pdfblanks

import (
	"slices"
	"testing"
)

const filler = "This mutual non-disclosure agreement covers confidential information about the business."

func TestFindBlanks(t *testing.T) {
	pdf := SimplePDF(
		"MUTUAL NON-DISCLOSURE AGREEMENT",
		filler,
		"Recipient: [RECIPIENT LEGAL NAME]",
		"Governing law: ________",
		"See clause [1] and the (parenthesised) note.",
		"Recipient: [RECIPIENT LEGAL NAME]",
	)
	got, _ := Find(t.Context(), pdf)
	if !got.Readable {
		t.Fatal("simple PDF should be readable")
	}
	want := []string{"[RECIPIENT LEGAL NAME]", "Governing law: ____"}
	if !slices.Equal(got.Blanks, want) {
		t.Fatalf("blanks = %q, want %q", got.Blanks, want)
	}
}

func TestFindNoBlanks(t *testing.T) {
	got, _ := Find(t.Context(), SimplePDF("NDA between Acme Ltd and Ada Lovelace", filler, "Governed by the laws of England."))
	if !got.Readable || len(got.Blanks) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestUnreadable(t *testing.T) {
	if got, _ := Find(t.Context(), []byte("%PDF-1.4 not really")); got.Readable {
		t.Fatal("garbage should be unreadable")
	}
	// A page with almost no text (a scan) can't be checked.
	if got, _ := Find(t.Context(), SimplePDF("x")); got.Readable {
		t.Fatal("near-empty page should be unreadable")
	}
}

func TestShowTextOperators(t *testing.T) {
	got := showText([]byte(`BT /F1 12 Tf [(Na)-20(me)-300(\133NAME\135)] TJ <5B4F4B5D> Tj ET`))
	if got != "\nName [NAME][OK]\n" {
		t.Fatalf("showText = %q", got)
	}
}
