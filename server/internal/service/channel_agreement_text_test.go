package service

import (
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// agreementVariants are deal terms that reach every branch of the templates.
func agreementVariants(assetType string) []AgreementTerms {
	base := AgreementTerms{
		BuyerName: "Marcus", SellerName: "Priya", ProductName: "ShipLog", Reference: "SLB-1", Price: "$60,000.00",
		InspectionDays: 14, SupportDays: 30, NonCompeteMonths: 12, Assets: "Everything listed", HandoverItems: []string{"First item", "Second item"},
	}
	full := base
	full.FromLOI, full.Conditions, full.GoverningLaw, full.TargetClose = true, "Board approval", "Delaware", "May 1, 2027"
	full.SellerNote, full.Earnout, full.Jurisdiction, full.FeeWaived = "$10,000.00 is deferred.", "Earnout: a revenue share.", "England", true
	out := []AgreementTerms{base, full, {}}
	for i := range out {
		out[i].AssetType = assetType
	}
	return out
}

// Only a social channel has its own wording. The hashes are of the texts as
// they were before asset types existed: changing a template on purpose changes
// its hash here (then run POST /admin/deals/agreements/reissue).
func TestAgreementTextsUnchangedForSoftware(t *testing.T) {
	want := map[string]string{
		"asset_purchase":                  "b8c03e7a6aa517334cb7e06effd76157b75c6a35a9e53d98a50e422630b483d0",
		"ip_assignment":                   "42011e6d5806225f5e766640cbf7a9751b64bbf8bb0ea599e025274af12e0b18",
		"transition_services":             "9b8c5b7e47fc9babb77edaae7f4f6d5337ef7864fb2f5a577542ec6514a6ac1a",
		models.AgreementNonCompeteSupport: "3fbc74a2b61177d2f021ae66f023dd5144ffb5c2b852f9da03719a02c5848406",
		models.AgreementSharePurchase:     "0846cf4600b5c436dbdb368067762eea56272e1765b1d704428272e68490d761",
		"loi":                             "52217289e0aa5e668a3cca010df3eeb333107e47f29ffdfd6b96fb2b81b56205",
	}
	for _, assetType := range append([]string{""}, models.AssetTypes...) {
		if assetType == models.AssetSocialChannel {
			continue
		}
		got := map[string]string{}
		for _, kind := range models.AllAgreementKinds {
			all := ""
			for _, terms := range agreementVariants(assetType) {
				all += AgreementText(kind, terms) + "\x00"
			}
			got[kind] = sha256Hex([]byte(all))
		}
		got["loi"] = sha256Hex([]byte(LOIText(LOITerms{AssetType: assetType}) + "\x00" + LOIText(LOITerms{
			AssetType: assetType, BuyerName: "Marcus", SellerName: "Priya", ProductName: "ShipLog", Reference: "SLB-1", Amount: "$1",
			Payment: "Cash at close", Assets: "Everything", DDDays: 21, ExclusivityDays: 14, TargetClose: "May 1, 2027", SupportDays: 3,
			Conditions: "None", GoverningLaw: "Delaware", FeeWaived: true, BuyerSignedName: "M", BuyerSignedOn: "May 2, 2027",
		})))
		for kind, hash := range got {
			if want[kind] != hash {
				t.Errorf("%q %s: hash %s, want %s", assetType, kind, hash, want[kind])
			}
		}
	}
}

// A channel's agreements carry the channel terms, leave out what only fits
// software, and keep L-3's rule: once the parties fill their fields, nothing is left.
func TestChannelAgreementTexts(t *testing.T) {
	every := map[string]repos.AgreementFieldValue{}
	for _, d := range agreementFieldDefs {
		every[d.key] = repos.AgreementFieldValue{Value: "Filled " + d.key}
	}
	software := []string{"source code", "Source code", "repositor", "GitHub", "app store", "customer", "Open-source", "Stripe", "recurring", "arnout measurements"}
	for i, terms := range agreementVariants(models.AssetSocialChannel) {
		for _, kind := range models.AgreementKindsFor(models.SaleAsset) {
			text := AgreementText(kind, terms)
			for _, b := range findBlanks(text) {
				if b.Class == models.BlankCounsel {
					t.Errorf("%d %s: counsel blank %q", i, kind, b.Text)
				}
			}
			if len([]rune(text)) > 20_000 {
				t.Errorf("%s is too long to store: %d", kind, len([]rune(text)))
			}
			if kind == models.AgreementNonCompeteSupport {
				continue
			}
			for _, word := range software {
				if strings.Contains(text, word) {
					t.Errorf("%d %s says %q", i, kind, word)
				}
			}
			if i == 2 { // no terms at all
				continue
			}
			filled := applyAgreementFields(text, every)
			if hasPlaceholders(filled) {
				t.Errorf("%d %s still has blanks: %+v", i, kind, findBlanks(filled))
			}
			for _, want := range []string{"ShipLog (a YouTube channel", "Governing law\n", "Disputes\n", "Escrow.com", "Signing\n"} {
				if !strings.Contains(filled, want) {
					t.Errorf("%d %s is missing %q", i, kind, want)
				}
			}
		}
	}
	base := agreementVariants(models.AssetSocialChannel)[0]
	for kind, wants := range map[string][]string{
		"asset_purchase": {"Channel terms\n", "wait 7 days before", "primary owner of the Brand Account", "AdSense account is not part of the sale",
			"before the Buyer becomes the primary owner belongs to the Seller", "passes it on within 14 days", "rights to all music", "artificial intelligence",
			"strike in force", "monetization status", "bought, exchanged or generated artificially", "Neither party can guarantee what YouTube decides",
			"no pending or threatened enforcement", "14 days, starting when", "Seller's warranties\n", "Limits on liability\n", "Completion\n", "not verified revenue"},
		"ip_assignment":       {"videos, sound recordings", "Contributors\n", "Warranties of ownership\n"},
		"transition_services": {"14 days after escrow is funded", "7 days YouTube makes a new owner wait", "operating the channel", "Personal data\n"},
	} {
		text := AgreementText(kind, base)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s is missing %q", kind, want)
			}
		}
	}
	letter := LOIText(LOITerms{AssetType: models.AssetSocialChannel, ProductName: "ShipLog", Assets: "The channel"})
	for _, want := range []string{"purchase of ShipLog (a YouTube channel", "The channel\nThe channel is transferred", "AdSense account is not included"} {
		if !strings.Contains(letter, want) {
			t.Errorf("the letter of intent is missing %q", want)
		}
	}
}
