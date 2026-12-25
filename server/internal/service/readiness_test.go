package service

import (
	"testing"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func ptr[T any](v T) *T { return &v }

func TestReadinessAllDone(t *testing.T) {
	in := repos.ReadinessInput{
		Stage: models.StagePostRevenue, RepoRef: ptr("acme/app"), CommitCount: ptr(418),
		CodeScanPassed: true, RevenueVerified: true, RevenueSource: ptr("stripe"),
		DomainVerified: true, DomainRef: ptr("acme.dev"), HasRunbook: true, ServiceCount: 7,
		HasDescription: true, HasSaleReason: true, PriceConfirmed: true, HasHandoverTerms: true, HandoverSigned: true,
	}
	items := Readiness(in)
	if len(items) != 6 || readyCount(items) != 5 || requiredCount(items) != 5 {
		t.Fatalf("items = %+v", items)
	}
	if itemByKey(items, models.ReadyRevenue).Detail != "Stripe · read-only access" {
		t.Fatalf("revenue detail = %q", itemByKey(items, models.ReadyRevenue).Detail)
	}
	for _, key := range []string{models.ReadyRepo, models.ReadyCodeScan, models.ReadyRunbook} {
		if itemByKey(items, key) != nil {
			t.Fatalf("checklist still includes %s", key)
		}
	}
}

func TestReadinessByStage(t *testing.T) {
	// Pre-revenue no longer has a traction step.
	pre := Readiness(repos.ReadinessInput{Stage: models.StagePreRevenue, HasTraction: true})
	if requiredCount(pre) != 5 || itemByKey(pre, models.ReadyRevenue) != nil {
		t.Fatalf("pre-revenue items = %+v", pre)
	}
	// Connecting a revenue source is recommended, never required.
	if opt := itemByKey(pre, models.ReadyRevenueSource); opt == nil || !opt.Optional || opt.Done {
		t.Fatalf("revenue source item = %+v", opt)
	}
	if readyCount(pre) != 0 {
		t.Fatal("optional items must not count")
	}
	if done := Readiness(repos.ReadinessInput{Stage: models.StagePreRevenue, RevenueVerified: true}); readyCount(done) != 0 {
		t.Fatal("a verified source must not complete a required step")
	}
	// A verified revenue flag does nothing for a building product.
	building := Readiness(repos.ReadinessInput{Stage: models.StageBuilding, RevenueVerified: true})
	if rev := itemByKey(building, models.ReadyRevenue); rev == nil || rev.Done {
		t.Fatal("building products cannot complete the revenue step")
	}
	none := Readiness(repos.ReadinessInput{Stage: models.StagePreRevenue, NoThirdPartyAccounts: true})
	if acc := itemByKey(none, models.ReadyAccounts); acc == nil || !acc.Done || acc.Detail != "No third-party accounts" {
		t.Fatalf("none accounts = %+v", acc)
	}
	// Listing copy needs both description and reason.
	half := Readiness(repos.ReadinessInput{HasDescription: true})
	if copy := itemByKey(half, models.ReadyListingCopy); copy == nil || copy.Done {
		t.Fatal("listing copy needs a sale reason too")
	}
}

// A business with revenue can publish without connecting a payment provider:
// its figures are then shown as self-reported.
func TestReadinessRevenueIsOptional(t *testing.T) {
	in := repos.ReadinessInput{
		Stage: models.StagePostRevenue, DomainVerified: true, ServiceCount: 1, HasDescription: true, HasSaleReason: true,
		PriceConfirmed: true, HasHandoverTerms: true, HandoverSigned: true,
	}
	items := Readiness(in)
	if rev := itemByKey(items, models.ReadyRevenue); rev == nil || !rev.Optional || rev.Done {
		t.Fatalf("revenue item = %+v", rev)
	}
	if left := requiredCount(items) - readyCount(items); left != 0 {
		t.Fatalf("%d steps left, want 0", left)
	}
}

func itemByKey(items []models.ReadinessItem, key string) *models.ReadinessItem {
	for i := range items {
		if items[i].Key == key {
			return &items[i]
		}
	}
	return nil
}

func TestStudioColumn(t *testing.T) {
	cases := []struct {
		stage   string
		listing *string
		want    string
	}{
		{models.StageBuilding, nil, models.ColumnBuilding},
		{models.StagePreRevenue, ptr(models.ListingDraft), models.ColumnPreRevenue},
		{models.StagePostRevenue, ptr(models.ListingWithdrawn), models.ColumnPostRevenue},
		{models.StagePostRevenue, ptr(models.ListingUnderOffer), models.ColumnListed},
	}
	for _, c := range cases {
		if got := studioColumn(c.stage, c.listing); got != c.want {
			t.Errorf("studioColumn(%s, %v) = %s, want %s", c.stage, c.listing, got, c.want)
		}
	}
}

func TestSuggestedPrice(t *testing.T) {
	if got := suggestedPrice(ptr(int64(31_000))); got != 950_000 { // $310 MRR × 30 = $9,300 → $9,500
		t.Fatalf("got %d", got)
	}
	if got := suggestedPrice(nil); got != 500_000 {
		t.Fatalf("no revenue: got %d", got)
	}
}

func TestFeeCents(t *testing.T) {
	if got := feeCents(6_000_000, 500); got != 300_000 {
		t.Fatalf("5%% of $60,000 = %d", got)
	}
	if got := feeCents(10_001, 500); got != 500 { // 500.05 → 500
		t.Fatalf("rounding: %d", got)
	}
	if got := feeCents(MaxPriceCents, 10_000); got != MaxPriceCents {
		t.Fatalf("max: %d", got)
	}
}

func TestServiceCode(t *testing.T) {
	for in, want := range map[string]string{"Neon Postgres": "NP", "Vercel": "VE", "Sentry": "SE", "": "SV", "Ünïcode": "ÜN"} {
		if got := serviceCode(in); got != want {
			t.Errorf("serviceCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReadinessDomainOptionalWhenNoDomain(t *testing.T) {
	required := Readiness(repos.ReadinessInput{Stage: models.StageBuilding})
	if d := itemByKey(required, models.ReadyDomain); d == nil || d.Optional || d.Done {
		t.Fatalf("domain must be required by default: %+v", d)
	}
	kind := models.NoDomainBrowserExtension
	optional := Readiness(repos.ReadinessInput{Stage: models.StageBuilding, NoDomainKind: &kind})
	if d := itemByKey(optional, models.ReadyDomain); d == nil || !d.Optional || d.Done {
		t.Fatalf("domain must be optional with a no-domain kind: %+v", d)
	}
	if requiredCount(optional) != requiredCount(required)-1 {
		t.Fatalf("required %d -> %d", requiredCount(required), requiredCount(optional))
	}
	// A verified domain always keeps the step required (the flag can't hide it).
	both := Readiness(repos.ReadinessInput{Stage: models.StageBuilding, NoDomainKind: &kind, DomainVerified: true})
	if d := itemByKey(both, models.ReadyDomain); d == nil || d.Optional || !d.Done {
		t.Fatalf("verified domain: %+v", d)
	}
}
