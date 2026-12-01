package service

import (
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/repos"
)

func TestPromissoryNoteUsesDealCurrency(t *testing.T) {
	n := repos.SellerNoteRow{PrincipalCents: 1234500, RateBps: 500, TermMonths: 12, Frequency: "monthly"}
	rows := []repos.InstallmentRow{{Seq: 1, DueOn: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), PrincipalCents: 100000, InterestCents: 500}}
	eur := string(promissoryNoteDocument(repos.DealLegalContext{Currency: "EUR"}, n, rows, time.Now()))
	if !strings.Contains(eur, "EUR 12,345") || strings.Contains(eur, "$") {
		t.Fatalf("EUR note should show EUR amounts only:\n%s", eur)
	}
	usd := string(promissoryNoteDocument(repos.DealLegalContext{}, n, rows, time.Now()))
	if !strings.Contains(usd, "$12,345") {
		t.Fatalf("missing currency should fall back to USD:\n%s", usd)
	}
}
