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

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/models"
	"github.com/sellbility/sellbility/server/internal/repos"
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

var listingSorts = []string{repos.SortNewest, repos.SortPriceAsc, repos.SortPriceDesc, repos.SortMRRDesc, repos.SortEndingSoon}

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
	pool *pgxpool.Pool
}

// NewListingService creates a ListingService.
func NewListingService(pool *pgxpool.Pool) *ListingService {
	return &ListingService{pool: pool}
}

// Search returns published listings matching f. Browsing needs no account.
func (s *ListingService) Search(ctx context.Context, f repos.ListingFilter) (ListingPage, error) {
	f, err := NormalizeListingFilter(f)
	if err != nil {
		return ListingPage{}, err
	}
	listings, total, err := repos.SearchPublishedListings(ctx, s.pool, f)
	if err != nil {
		return ListingPage{}, err
	}
	return ListingPage{Listings: listings, Total: total, Limit: f.Limit, Offset: f.Offset}, nil
}

// Facets returns the marketplace filter options.
func (s *ListingService) Facets(ctx context.Context) (ListingFacets, error) {
	stacks, err := repos.TopTechStacks(ctx, s.pool, techStackFacetLimit)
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
// signed in, to show their own offer or deal on the listing.
func (s *ListingService) Detail(ctx context.Context, listingID uuid.UUID, viewerID *uuid.UUID) (models.ListingDetail, error) {
	d, sellerID, err := repos.GetPublicListing(ctx, s.pool, listingID)
	if errors.Is(err, repos.ErrNotFound) {
		return d, apierr.NotFound("Listing not found.")
	}
	if err != nil {
		return d, err
	}
	if err := repos.GetSetting(ctx, s.pool, "min_inspection_days", &d.InspectionDays); err != nil {
		return d, fmt.Errorf("min_inspection_days: %w", err)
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
	if err := ndaForViewer(ctx, s.pool, &d, viewerID); err != nil {
		return d, err
	}
	return d, nil
}

// NormalizeListingFilter validates a marketplace filter and fills defaults.
func NormalizeListingFilter(f repos.ListingFilter) (repos.ListingFilter, error) {
	f.Query = strings.TrimSpace(f.Query)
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
