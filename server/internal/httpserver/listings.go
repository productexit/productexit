package httpserver

import (
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/repos"
)

// listListings serves GET /api/v1/listings. Public: no account needed.
func (h *handlers) listListings(w http.ResponseWriter, r *http.Request) {
	f, err := parseListingFilter(r.URL.Query())
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	page, err := h.deps.Listings.Search(r.Context(), f, optionalUser(r))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// listingFacets serves GET /api/v1/listings/facets.
func (h *handlers) listingFacets(w http.ResponseWriter, r *http.Request) {
	facets, err := h.deps.Listings.Facets(r.Context(), optionalUser(r))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, facets)
}

// parseListingFilter decodes query parameters. Repeated parameters
// (?category=a&category=b) select several values. Values are validated by
// the service.
func parseListingFilter(q url.Values) (repos.ListingFilter, error) {
	f := repos.ListingFilter{
		Query:         q.Get("q"),
		Categories:    q["category"],
		BillingModels: q["billingModel"],
		AssetTypes:    q["assetType"],
		Stage:         q.Get("stage"),
		ListingType:   q.Get("listingType"),
		TechStack:     q["techStack"],
		Sort:          q.Get("sort"),
		Currency:      q.Get("currency"),
	}

	var err error
	if f.MinPriceCents, err = int64Param(q, "minPriceCents"); err != nil {
		return f, err
	}
	if f.MaxPriceCents, err = int64Param(q, "maxPriceCents"); err != nil {
		return f, err
	}
	if f.RevenueVerified, err = boolParam(q, "revenueVerified"); err != nil {
		return f, err
	}
	if f.CodeScanPassed, err = boolParam(q, "codeScanPassed"); err != nil {
		return f, err
	}
	// Percent parameters (maxChurn=3, minGrowth=-5) become basis points.
	if f.MaxChurnBps, err = percentParam(q, "maxChurn"); err != nil {
		return f, err
	}
	if f.MinNRRBps, err = percentParam(q, "minNrr"); err != nil {
		return f, err
	}
	if f.MinGrowthBps, err = percentParam(q, "minGrowth"); err != nil {
		return f, err
	}
	if f.MinMarginBps, err = percentParam(q, "minMargin"); err != nil {
		return f, err
	}
	limit, err := int64Param(q, "limit")
	if err != nil {
		return f, err
	}
	offset, err := int64Param(q, "offset")
	if err != nil {
		return f, err
	}
	f.Limit, f.Offset = int(limit), int(offset)
	return f, nil
}

func int64Param(q url.Values, name string) (int64, error) {
	s := q.Get(name)
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, apierr.Validation(name + " must be a non-negative whole number.")
	}
	return n, nil
}

// percentParam reads a percentage such as "2.5" as basis points. Absent is nil.
func percentParam(q url.Values, name string) (*int, error) {
	s := q.Get(name)
	if s == "" {
		return nil, nil
	}
	p, err := strconv.ParseFloat(s, 64)
	if err != nil || p != p || p < -1e6 || p > 1e6 {
		return nil, apierr.Validation(name + " must be a percentage.")
	}
	bps := int(math.Round(p * 100))
	return &bps, nil
}

func boolParam(q url.Values, name string) (bool, error) {
	s := q.Get(name)
	if s == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		return false, apierr.Validation(name + " must be true or false.")
	}
	return b, nil
}
