package pdfstamp

import (
	"testing"

	"github.com/productexit/productexit/server/internal/pdfguard/pdfguardtest"
)

// A file under a megabyte used to take 1.4 GB, more than the server has.
func TestBombsStayWithinMemory(t *testing.T) {
	for _, c := range []struct {
		name        string
		pages, size int
	}{
		{"one huge stream", 1, 400 << 20},
		{"many streams under the limit", 80, 15 << 20},
	} {
		t.Run(c.name, func(t *testing.T) {
			pdf := pdfguardtest.Bomb(c.pages, c.size)
			var err error
			grew := pdfguardtest.PeakGrowth(t, func() { _, err = Confidential(t.Context(), pdf, "x") })
			t.Logf("%d KB file: heap grew %d MiB, err = %v", len(pdf)>>10, grew, err)
			if err == nil || grew > 400 {
				t.Fatalf("grew %d MiB, err = %v", grew, err)
			}
		})
	}
	// An ordinary document of many pages still works.
	if _, err := Confidential(t.Context(), pdfguardtest.Bomb(60, 1<<20), "x"); err != nil {
		t.Fatal(err)
	}
}
