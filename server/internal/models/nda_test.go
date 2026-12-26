package models

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func sampleDetail() ListingDetail {
	mrr := int64(100_00)
	cost := int64(20_00)
	commits := 500
	return ListingDetail{
		Name: "Acme", LogoURL: "/api/v1/logos/x", Description: "Secret sauce", SaleReason: "Tired",
		Socials:     []SocialLink{{Platform: "x", URL: "https://x.com/acme"}},
		Links:       []LabeledLink{{Label: "Docs", URL: "https://acme.dev"}},
		Images:      []MediaImage{{ID: uuid.New(), URL: "/img"}},
		Video:       &MediaVideo{Provider: "youtube"},
		TechStack:   []string{"Go"},
		Metrics:     ListingMetrics{MRRCents: &mrr, MonthlyCostsCents: &cost, RevenueSource: "stripe"},
		SaaSMetrics: []SaaSMetric{{Key: "gross_churn", Unit: "bps", Value: 200, Source: "verified"}}, MRRHistory: []MRRPoint{{Period: "2026-01-01", MRRCents: mrr}},
		MRRCaveats:    []MRRCaveat{{Source: "stripe", Codes: MRRCaveatCodes("stripe"), Note: "skipped GBP"}},
		Traction:      []TractionSignal{{Label: "Waitlist", Value: 10}},
		Verifications: []Verification{{Kind: VerificationDomain, Status: "passed", Detail: "acme.dev"}},
		Tech: ListingTech{
			CommitCount: &commits, CodeScanPassed: true, Languages: []Language{{Name: "Go", ShareBps: 10000}},
			Services: []ProductService{{Service: "AWS", MonthlyCostCents: &cost, CostNote: "approx"}},
		},
	}
}

func TestMaskDetailHidesOnlyChosenSections(t *testing.T) {
	d := sampleDetail()
	NDASettings{Mode: NDABuiltin, Hidden: []string{NDASectionIdentity, NDASectionFinancials}}.MaskDetail(&d)

	if d.Name != ConfidentialName || d.LogoURL != "" || len(d.Socials) != 0 || len(d.Links) != 0 {
		t.Fatalf("identity not hidden: %+v", d)
	}
	if d.Verifications[0].Detail != "" || d.Verifications[0].Status != "passed" {
		t.Fatalf("domain verification = %+v, want badge kept and domain dropped", d.Verifications[0])
	}
	if d.Metrics.MRRCents != nil || d.Metrics.MonthlyCostsCents != nil || len(d.MRRHistory) != 0 {
		t.Fatalf("financials not hidden: %+v", d.Metrics)
	}
	if len(d.SaaSMetrics) != 0 || d.SaaSMetrics == nil {
		t.Fatalf("derived SaaS metrics are financials and must be stripped to an empty list: %+v", d.SaaSMetrics)
	}
	if len(d.MRRCaveats) != 0 || d.MRRCaveats == nil {
		t.Fatalf("MRR caveats belong to financials and must be an empty list when hidden: %+v", d.MRRCaveats)
	}
	if d.Metrics.RevenueSource != "stripe" {
		t.Fatal("revenue source is a verification, not a figure; it should stay")
	}
	if d.Tech.Services[0].MonthlyCostCents != nil || d.Tech.Services[0].CostNote != "" || d.Tech.Services[0].Service != "AWS" {
		t.Fatalf("service costs leak financials: %+v", d.Tech.Services[0])
	}
	// Sections that were not chosen stay.
	if d.Description == "" || len(d.Images) != 1 || len(d.TechStack) != 1 || len(d.Traction) != 1 || d.Tech.CommitCount == nil {
		t.Fatalf("unchosen sections were hidden: %+v", d)
	}
}

func TestMaskDetailEverySection(t *testing.T) {
	d := sampleDetail()
	NDASettings{Mode: NDACustom, Hidden: NDASections}.MaskDetail(&d)
	if d.Description != "" || d.SaleReason != "" || len(d.Images) != 0 || d.Video != nil || len(d.TechStack) != 0 ||
		len(d.Traction) != 0 || len(d.Tech.Languages) != 0 || len(d.Tech.Services) != 0 || d.Tech.CommitCount != nil {
		t.Fatalf("not everything hidden: %+v", d)
	}
	if !d.Tech.CodeScanPassed {
		t.Fatal("code scan badge should stay")
	}
}

func TestMaskDetailOffWhenModeNone(t *testing.T) {
	d := sampleDetail()
	s := NDASettings{Mode: NDANone, Hidden: NDASections}
	if s.Required() {
		t.Fatal("Required() with mode none")
	}
	s.MaskDetail(&d)
	if d.Name != "Acme" || d.Description == "" {
		t.Fatal("mode none must not hide anything")
	}
}

func TestMaskSummary(t *testing.T) {
	mrr := int64(5)
	x := ListingSummary{Name: "Acme", LogoURL: "/l", MRRCents: &mrr, TechStack: []string{"Go"}, Traction: []TractionSignal{{}}}
	NDASettings{Mode: NDABuiltin, Hidden: []string{NDASectionIdentity, NDASectionTech}}.MaskSummary(&x)
	if !x.NDARequired || x.Name != ConfidentialName || x.LogoURL != "" || len(x.TechStack) != 0 {
		t.Fatalf("summary = %+v", x)
	}
	if x.MRRCents == nil || len(x.Traction) != 1 {
		t.Fatal("unchosen sections were hidden")
	}
}

func TestMRRCaveatCodes(t *testing.T) {
	want := map[string]string{"stripe": MRRCaveatCurrentSubscriptions, "paddle": MRRCaveatDiscountsNotApplied, "lemon_squeezy": MRRCaveatCurrentVariantPrices, "dodo_payments": MRRCaveatCurrentSubscriptions}
	for src, code := range want {
		if got := MRRCaveatCodes(src); len(got) != 1 || got[0] != code {
			t.Fatalf("%s codes = %v, want [%s]", src, got, code)
		}
	}
	if got := MRRCaveatCodes("self_reported"); got == nil || len(got) != 0 {
		t.Fatalf("self-reported must have no caveats, got %v", got)
	}
}

func TestMaskDetailHidesTheSeller(t *testing.T) {
	rating, sellerID := 4.7, uuid.New()
	seller := PublicSeller{
		ID: sellerID, DisplayName: "Priya Shah", Headline: "Founder of Acme", MemberSince: time.Date(2025, 3, 17, 9, 41, 7, 0, time.UTC),
		ProductsSold: 2, IdentityVerified: true, BackgroundClear: true, AvatarURL: "/api/v1/avatars/" + sellerID.String(), RatingAverage: &rating, RatingCount: 3,
	}
	d := sampleDetail()
	d.ID, d.Seller = uuid.New(), seller
	NDASettings{Mode: NDABuiltin, Hidden: []string{NDASectionSeller}}.MaskDetail(&d)
	want := PublicSeller{
		ID: d.ID, DisplayName: ConfidentialSeller, NameHidden: true, MemberSince: time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC),
		ProductsSold: 2, IdentityVerified: true, BackgroundClear: true,
	}
	if d.Seller != want {
		t.Fatalf("seller = %+v, want %+v", d.Seller, want)
	}
	if d.Name != "Acme" {
		t.Fatal("hiding the seller hid the product's name")
	}

	// Existing listings hide the product only, so their seller still shows.
	d.Seller = seller
	NDASettings{Mode: NDABuiltin, Hidden: []string{NDASectionIdentity}}.MaskDetail(&d)
	if d.Seller != seller {
		t.Fatalf("seller = %+v, want it unchanged", d.Seller)
	}
}
