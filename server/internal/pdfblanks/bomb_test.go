package pdfblanks

import (
	"errors"
	"testing"

	"github.com/productexit/productexit/server/internal/pdfguard"
	"github.com/productexit/productexit/server/internal/pdfguard/pdfguardtest"
)

func TestBombsStayWithinMemory(t *testing.T) {
	for _, c := range [][2]int{{1, 400 << 20}, {80, 15 << 20}} {
		pdf := pdfguardtest.Bomb(c[0], c[1])
		var got Result
		var err error
		grew := pdfguardtest.PeakGrowth(t, func() { got, err = Find(t.Context(), pdf) })
		t.Logf("%d pages of %d MiB: grew %d MiB, %+v, %v", c[0], c[1]>>20, grew, got, err)
		if got.Readable || (err != nil && !errors.Is(err, pdfguard.ErrTooLarge)) || grew > 400 {
			t.Fatalf("grew %d MiB, %+v, %v", grew, got, err)
		}
	}
}
