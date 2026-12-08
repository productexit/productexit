package service

import (
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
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
		for _, want := range []string{"SLB-1", "Marcus", "Priya", "not been reviewed by a lawyer", placeholderLaw, "Disputes\n", "Escrow.com"} {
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

// L-3: no template leaves anything for counsel, and once the parties have filled
// every field there is nothing left that would refuse a signature in production.
func TestAgreementTemplatesHaveNoCounselBlanks(t *testing.T) {
	base := AgreementTerms{
		BuyerName: "Marcus", SellerName: "Priya", ProductName: "ShipLog", Reference: "SLB-1", Price: "$60,000.00",
		InspectionDays: 7, SupportDays: 30, NonCompeteMonths: 12, Assets: "Source code", HandoverItems: []string{"GitHub repository"},
	}
	fromLOI := func(t AgreementTerms) AgreementTerms {
		t.FromLOI, t.Conditions, t.GoverningLaw, t.TargetClose = true, "Board approval", "Delaware", "May 1, 2027"
		return t
	}
	withNote := func(t AgreementTerms) AgreementTerms {
		t.SellerNote = "$10,000.00 of the price is deferred under the seller note accepted in the deal room."
		return t
	}
	withEarnout := func(t AgreementTerms) AgreementTerms {
		t.Earnout = "Earnout: a revenue share of 5.00%, measured every 3 months over 6 months, as accepted in the deal room."
		return t
	}
	variants := map[string]AgreementTerms{
		"plain": base, "loi": fromLOI(base), "note": withNote(base), "earnout": withEarnout(base),
		"loi+note+earnout": withEarnout(withNote(fromLOI(base))), "empty": {},
	}
	every := map[string]repos.AgreementFieldValue{}
	for _, d := range agreementFieldDefs {
		every[d.key] = repos.AgreementFieldValue{Value: "Filled " + d.key}
	}
	for _, saleType := range []string{models.SaleAsset, models.SaleShare} {
		for name, terms := range variants {
			if saleType == models.SaleShare && name != "empty" {
				terms.Jurisdiction = "England and Wales"
			}
			for _, kind := range models.AgreementKindsFor(saleType) {
				text := AgreementText(kind, terms)
				if toBeAgreedPlaceholder.MatchString(text) {
					t.Errorf("%s %s %s has a counsel blank: %v", saleType, name, kind, toBeAgreedPlaceholder.FindAllString(text, -1))
				}
				for _, b := range findBlanks(text) {
					if b.Class == models.BlankCounsel {
						t.Errorf("%s %s %s: counsel blank %q", saleType, name, kind, b.Text)
					}
				}
				if name == "empty" {
					continue
				}
				filled := applyAgreementFields(text, every)
				if hasPlaceholders(filled) {
					t.Errorf("%s %s %s still has blanks once every field is filled: %+v", saleType, name, kind, findBlanks(filled))
				}
				if kind == models.AgreementNonCompeteSupport {
					continue
				}
				for _, want := range []string{"Governing law\n", "Disputes\n", "Escrow.com", "Signing\n"} {
					if !strings.Contains(filled, want) {
						t.Errorf("%s %s %s is missing %q", saleType, name, kind, want)
					}
				}
			}
		}
	}
	// Each counsel point of the old templates now has wording.
	for kind, wants := range map[string][]string{
		"asset_purchase":              {"Excluded assets\n", "Liabilities\n", "Seller's warranties\n", "Buyer's warranties\n", "Indemnities\n", "Limits on liability\n", "Completion\n"},
		models.AgreementSharePurchase: {"Seller's warranties\n", "beneficial owner of the Shares", "paid every tax due", "Indemnities\n", "Limits on liability\n"},
		"ip_assignment":               {"Rights the Seller keeps\n", "Contractors and employees\n", "Warranties of ownership\n"},
		"transition_services":         {"Fees and timing\n", "included in the price", "14 days after escrow is funded", "Personal data\n"},
	} {
		text := AgreementText(kind, base)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s is missing %q", kind, want)
			}
		}
	}
	if got := AgreementText("asset_purchase", fromLOI(base)); !strings.Contains(got, "Governing law\nDelaware\n") {
		t.Errorf("the letter's governing law is not carried:\n%s", got)
	}
}

func TestWithoutEmails(t *testing.T) {
	got := withoutEmails("Mail Buyer@Example.com or support@shiplog.app", "buyer@example.com", "")
	if strings.Contains(strings.ToLower(got), "buyer@example.com") || !strings.Contains(got, "support@shiplog.app") {
		t.Fatalf("got %q", got)
	}
}
