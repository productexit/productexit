package service

import (
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/repos"
)

func TestPromissoryNoteShowsCountersignatureOnlyOnceSigned(t *testing.T) {
	c := repos.DealLegalContext{Reference: "PE-1", SellerName: "Sam", BuyerName: "Ada"}
	accepted := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	n := repos.SellerNoteRow{PrincipalCents: 100000, RateBps: 600, TermMonths: 12, Frequency: "monthly",
		Status: "accepted", AcceptedName: "Sam Seller"}

	unsigned := string(promissoryNoteDocument(c, n, nil, accepted))
	if strings.Contains(unsigned, "Countersigned") {
		t.Fatalf("unsigned note mentions a countersignature:\n%s", unsigned)
	}

	signed := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	n.BuyerSignedName, n.BuyerSignedAt = "Ada Buyer", &signed
	doc := string(promissoryNoteDocument(c, n, nil, accepted))
	for _, want := range []string{"Accepted by the seller as: Sam Seller", "Countersigned by the buyer as: Ada Buyer", "Countersigned on: 4 March 2026"} {
		if !strings.Contains(doc, want) {
			t.Errorf("signed note is missing %q:\n%s", want, doc)
		}
	}
}
