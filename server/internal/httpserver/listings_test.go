package httpserver

import (
	"net/http"
	"net/url"
	"testing"
)

func TestParseListingFilter(t *testing.T) {
	q, _ := url.ParseQuery("q=ship&category=finance&category=government&billingModel=seat_based&assetType=api&assetType=social_channel&stage=pre_revenue" +
		"&minPriceCents=100&maxPriceCents=900&revenueVerified=true&techStack=Go&techStack=Next.js&sort=price_asc&limit=10&offset=20")
	f, err := parseListingFilter(q)
	if err != nil {
		t.Fatal(err)
	}
	if f.Query != "ship" || len(f.Categories) != 2 || f.BillingModels[0] != "seat_based" || len(f.AssetTypes) != 2 || f.Stage != "pre_revenue" ||
		f.MinPriceCents != 100 || f.MaxPriceCents != 900 || !f.RevenueVerified || f.CodeScanPassed ||
		len(f.TechStack) != 2 || f.Sort != "price_asc" || f.Limit != 10 || f.Offset != 20 {
		t.Fatalf("parsed = %+v", f)
	}
}

func TestPrivateRoutesRequireAuth(t *testing.T) {
	h, _ := newTestHandler(fakeDB{})
	id := "00000000-0000-4000-8000-000000000001"
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/listings/" + id + "/offers"},
		{http.MethodGet, "/api/v1/me/offers"},
		{http.MethodPost, "/api/v1/offers/" + id + "/accept"},
		{http.MethodGet, "/api/v1/studio/products"},
		{http.MethodGet, "/api/v1/studio/archive"},
		{http.MethodGet, "/api/v1/studio/archive/" + id},
		{http.MethodPut, "/api/v1/studio/products/" + id + "/listing"},
		{http.MethodGet, "/api/v1/deals/" + id},
		{http.MethodPost, "/api/v1/deals/" + id + "/items/" + id + "/confirm"},
		{http.MethodPost, "/api/v1/auth/verify-email"},
	} {
		if rec := do(h, route.method, route.path, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", route.method, route.path, rec.Code)
		}
	}
}

// Malformed parameters are rejected before any database access, and the
// route is public (no 401 without a token).
func TestListListingsRejectsBadParams(t *testing.T) {
	h, _ := newTestHandler(fakeDB{})
	for _, query := range []string{"limit=abc", "minPriceCents=-5", "revenueVerified=maybe", "assetType=podcast"} {
		rec := do(h, http.MethodGet, "/api/v1/listings?"+query, nil)
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "VALIDATION_FAILED" {
			t.Fatalf("%s: got %d %s", query, rec.Code, rec.Body.String())
		}
	}
}
