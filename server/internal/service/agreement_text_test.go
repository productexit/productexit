package service

import (
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/models"
)

func TestAgreementTextCoversEveryKind(t *testing.T) {
	terms := AgreementTerms{
		BuyerName: "Marcus", SellerName: "Priya", ProductName: "ShipLog", Reference: "SLB-1", Price: "EUR 60,000",
		InspectionDays: 7, SupportDays: 30, NonCompeteMonths: 12,
		Assets: "Source code", HandoverItems: []string{"GitHub repository"},
	}
	for _, kind := range models.AllAgreementKinds {
		got := AgreementText(kind, terms)
		if !strings.Contains(got, "ShipLog") {
			t.Errorf("%s text = %q", kind, got)
		}
		if kind == models.AgreementNonCompeteSupport {
			continue
		}
		for _, want := range []string{"SLB-1", "Marcus", "Priya", "not been approved by a lawyer", placeholderLaw, placeholderDisputes} {
			if !strings.Contains(got, want) {
				t.Errorf("%s is missing %q\n%s", kind, want, got)
			}
		}
		if len([]rune(got)) > 20_000 {
			t.Errorf("%s is too long to store: %d", kind, len([]rune(got)))
		}
	}
	if got := AgreementText("unknown", terms); got != "" {
		t.Errorf("unknown kind = %q", got)
	}

	for _, kind := range []string{"asset_purchase", models.AgreementSharePurchase} {
		got := AgreementText(kind, terms)
		for _, want := range []string{"EUR 60,000", "7 days", "Source code", "GitHub repository", "seller note", "earnout"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s is missing %q", kind, want)
			}
		}
	}

	terms.FromLOI, terms.GoverningLaw, terms.Conditions = true, "Delaware", "Board approval"
	terms.SellerNote, terms.Earnout, terms.Jurisdiction = "EUR 10,000 is deferred.", "Earnout: a revenue share of 5.00%.", "England"
	got := AgreementText(models.AgreementSharePurchase, terms)
	for _, want := range []string{"Delaware", "Board approval", "EUR 10,000 is deferred.", "revenue share of 5.00%", "Registered in: England", "[COMPANY LEGAL NAME]"} {
		if !strings.Contains(got, want) {
			t.Errorf("share purchase is missing %q\n%s", want, got)
		}
	}
	if strings.Contains(got, placeholderLaw) {
		t.Error("the agreed governing law should replace the placeholder")
	}
}

func TestWithoutEmails(t *testing.T) {
	got := withoutEmails("Mail Buyer@Example.com or support@shiplog.app", "buyer@example.com", "")
	if strings.Contains(strings.ToLower(got), "buyer@example.com") || !strings.Contains(got, "support@shiplog.app") {
		t.Fatalf("got %q", got)
	}
}
