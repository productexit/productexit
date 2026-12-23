package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

const (
	DefaultListingPageSize = 24
	MaxListingPageSize     = 100
	maxListingOffset       = 10_000
	maxSearchQueryLen      = 100
	maxTechStackFilters    = 20
	maxTechNameLen         = 40
	techStackFacetLimit    = 12
)

var listingSorts = []string{repos.SortNewest, repos.SortPriceAsc, repos.SortPriceDesc, repos.SortMRRDesc, repos.SortEndingSoon, repos.SortProfitDesc, repos.SortGrowthDesc}

// ListingPage is one page of marketplace search results.
type ListingPage struct {
	Listings []models.ListingSummary `json:"listings"`
	Total    int                     `json:"total"`
	Limit    int                     `json:"limit"`
	Offset   int                     `json:"offset"`
}

// ListingFacets are the filter options the marketplace offers.
type ListingFacets struct {
	TechStacks []models.TechStackCount `json:"techStacks"`
}

// ListingService serves the public marketplace.
type ListingService struct {
	pool        *pgxpool.Pool
	shareSecret []byte
}

// WithShareSecret sets the key that signs sellers' early-access share links.
// Without it no share link is valid.
func (s *ListingService) WithShareSecret(secret string) *ListingService {
	s.shareSecret = []byte(secret)
	return s
}

// NewListingService creates a ListingService.
func NewListingService(pool *pgxpool.Pool) *ListingService {
	return &ListingService{pool: pool}
}

// Search returns published listings matching f. Browsing needs no account;
// viewerID is set when the visitor is signed in, because only members see
// listings still in early access.
func (s *ListingService) Search(ctx context.Context, f repos.ListingFilter, viewerID *uuid.UUID) (ListingPage, error) {
	f, err := NormalizeListingFilter(f)
	if err != nil {
		return ListingPage{}, err
	}
	if f.EarlyAccess, err = isMember(ctx, s.pool, viewerID); err != nil {
		return ListingPage{}, err
	}
	f, rates, err := resolveDisplayFilter(ctx, s.pool, f)
	if err != nil {
		return ListingPage{}, err
	}
	listings, total, err := repos.SearchPublishedListings(ctx, s.pool, f)
	if err != nil {
		return ListingPage{}, err
	}
	displaySummaries(rates, f.Currency, listings)
	return ListingPage{Listings: listings, Total: total, Limit: f.Limit, Offset: f.Offset}, nil
}

// Facets returns the marketplace filter options.
func (s *ListingService) Facets(ctx context.Context, viewerID *uuid.UUID) (ListingFacets, error) {
	member, err := isMember(ctx, s.pool, viewerID)
	if err != nil {
		return ListingFacets{}, err
	}
	stacks, err := repos.TopTechStacks(ctx, s.pool, member, techStackFacetLimit)
	if err != nil {
		return ListingFacets{}, err
	}
	return ListingFacets{TechStacks: stacks}, nil
}

// Resolve turns what follows /listings/ in a URL into a listing id: the full id
// (the old form) or a slug ending in the short id.
func (s *ListingService) Resolve(ctx context.Context, ref string) (uuid.UUID, error) {
	exact, short, ok := models.ParseListingRef(ref)
	if !ok {
		return uuid.Nil, errListingNotFound
	}
	if exact != uuid.Nil {
		return exact, nil
	}
	id, err := repos.ListingIDByShortID(ctx, s.pool, short)
	if errors.Is(err, repos.ErrNotFound) {
		return uuid.Nil, errListingNotFound
	}
	return id, err
}

// Detail returns a public listing page. viewerID is set when the visitor is
// signed in, to show their own offer or deal on the listing. A listing still in
// early access is a 404 unless the viewer may see it (see SharedDetail).
func (s *ListingService) Detail(ctx context.Context, listingID uuid.UUID, viewerID *uuid.UUID) (models.ListingDetail, error) {
	return s.SharedDetail(ctx, listingID, viewerID, "")
}

// SharedDetail is Detail for a visitor who may have followed a seller's share
// link. Before its public date a listing is visible to members, the seller,
// staff, anyone already dealing with it, and holders of the share token.
func (s *ListingService) SharedDetail(ctx context.Context, listingID uuid.UUID, viewerID *uuid.UUID, shareToken string) (models.ListingDetail, error) {
	d, sellerID, err := repos.GetPublicListing(ctx, s.pool, listingID)
	if errors.Is(err, repos.ErrNotFound) {
		return d, apierr.NotFound("Listing not found.")
	}
	if err != nil {
		return d, err
	}
	// What a deal opened now would record (openDeal).
	if d.InspectionDays, err = defaultInspectionDays(ctx, s.pool, d.AssetType); err != nil {
		return d, err
	}
	if d.Auction != nil {
		rules, err := loadAuctionRules(ctx, s.pool)
		if err != nil {
			return d, err
		}
		if err := auctionDetail(ctx, s.pool, rules, &d, viewerID); err != nil {
			return d, err
		}
	}
	if viewerID != nil {
		offer, dealID, err := repos.ViewerRelation(ctx, s.pool, listingID, *viewerID)
		if err != nil {
			return d, err
		}
		watching, err := repos.IsWatching(ctx, s.pool, *viewerID, listingID)
		if err != nil {
			return d, err
		}
		d.Viewer = &models.ListingViewer{IsSeller: *viewerID == sellerID, PendingOffer: offer, DealID: dealID, Watching: watching}
		if d.Viewer.IsSeller {
			productID := d.ProductID
			d.Viewer.ProductID = &productID
		}
	}
	if d.ProViewer, err = isMember(ctx, s.pool, viewerID); err != nil {
		return d, err
	}
	if d.EarlyAccessUntil != nil && !d.ProViewer && !s.validShareToken(listingID, shareToken) {
		ok, err := s.maySeeEarly(ctx, d, viewerID)
		if err != nil {
			return models.ListingDetail{}, err
		}
		if !ok {
			return models.ListingDetail{}, apierr.NotFound("Listing not found.")
		}
	}
	// Pro buyers get every month; the NDA mask below still applies to it.
	if d.ProViewer && d.AssetType != models.AssetSocialChannel {
		if d.MRRHistory, err = repos.MRRHistory(ctx, s.pool, d.ProductID, 0); err != nil {
			return d, err
		}
	}
	if err := ndaForViewer(ctx, s.pool, &d, viewerID); err != nil {
		return d, err
	}
	d.UnderLOI, err = repos.ListingUnderLOI(ctx, s.pool, listingID)
	if err != nil {
		return d, err
	}
	return d, nil
}

// NormalizeListingFilter validates a marketplace filter and fills defaults.
func NormalizeListingFilter(f repos.ListingFilter) (repos.ListingFilter, error) {
	f.Query = strings.TrimSpace(f.Query)
	if f.Currency != "" {
		f.Currency = strings.ToUpper(strings.TrimSpace(f.Currency))
		if len(f.Currency) != 3 {
			return f, apierr.Validation("Currency must be a three-letter code.")
		}
	}
	if utf8.RuneCountInString(f.Query) > maxSearchQueryLen {
		return f, apierr.Validation(fmt.Sprintf("Search must be at most %d characters.", maxSearchQueryLen))
	}

	var err error
	if f.Categories, err = validEnums("category", f.Categories, models.Categories); err != nil {
		return f, err
	}
	if f.BillingModels, err = validEnums("billingModel", f.BillingModels, models.BillingModels); err != nil {
		return f, err
	}
	if f.AssetTypes, err = validEnums("assetType", f.AssetTypes, models.AssetTypes); err != nil {
		return f, err
	}
	if f.Stage != "" && !models.Valid(f.Stage, models.Stages) {
		return f, apierr.Validation("stage must be one of: " + strings.Join(models.Stages, ", ") + ".")
	}

	if f.ListingType != "" && !models.Valid(f.ListingType, models.ListingTypes) {
		return f, apierr.Validation("listingType must be one of: " + strings.Join(models.ListingTypes, ", ") + ".")
	}
	if f.MinPriceCents < 0 || f.MaxPriceCents < 0 {
		return f, apierr.Validation("Prices cannot be negative.")
	}
	if f.MinPriceCents > 0 && f.MaxPriceCents > 0 && f.MinPriceCents > f.MaxPriceCents {
		return f, apierr.Validation("Minimum price cannot be greater than maximum price.")
	}

	stack := make([]string, 0, len(f.TechStack))
	for _, t := range f.TechStack {
		t = strings.TrimSpace(t)
		if t == "" || slices.Contains(stack, t) {
			continue
		}
		if utf8.RuneCountInString(t) > maxTechNameLen {
			return f, apierr.Validation(fmt.Sprintf("Tech stack names must be at most %d characters.", maxTechNameLen))
		}
		stack = append(stack, t)
	}
	if len(stack) > maxTechStackFilters {
		return f, apierr.Validation(fmt.Sprintf("Filter by at most %d technologies.", maxTechStackFilters))
	}
	f.TechStack = stack

	for _, c := range []struct {
		label string
		v     *int
		min   int
		max   int
	}{
		{"Maximum churn", f.MaxChurnBps, 0, 10000}, {"Minimum NRR", f.MinNRRBps, 0, 100000},
		{"Minimum growth", f.MinGrowthBps, -10000, 1_000_000}, {"Minimum profit margin", f.MinMarginBps, -100000, 10000},
	} {
		if c.v != nil && (*c.v < c.min || *c.v > c.max) {
			return f, apierr.Validation(c.label + " is out of range.")
		}
	}

	if f.Sort == "" {
		f.Sort = repos.SortNewest
	}
	if !models.Valid(f.Sort, listingSorts) {
		return f, apierr.Validation("sort must be one of: " + strings.Join(listingSorts, ", ") + ".")
	}

	if f.Limit == 0 {
		f.Limit = DefaultListingPageSize
	}
	if f.Limit < 1 || f.Limit > MaxListingPageSize {
		return f, apierr.Validation(fmt.Sprintf("limit must be between 1 and %d.", MaxListingPageSize))
	}
	if f.Offset < 0 || f.Offset > maxListingOffset {
		return f, apierr.Validation(fmt.Sprintf("offset must be between 0 and %d.", maxListingOffset))
	}
	return f, nil
}

// validEnums de-duplicates values and checks each is allowed.
func validEnums(name string, values, allowed []string) ([]string, error) {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if !models.Valid(v, allowed) {
			return nil, apierr.Validation(fmt.Sprintf("%s must be one of: %s.", name, strings.Join(allowed, ", ")))
		}
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out, nil
}
