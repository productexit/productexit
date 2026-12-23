package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

const (
	apiKeyPrefix        = "sk_"
	apiKeyShownChars    = 10
	defaultAPIRateLimit = 600
	maxAPIRateLimit     = 100000
)

var errBadAPIKey = apierr.Unauthorized("A valid API key is required: Authorization: Bearer sk_…")

// PublicAPIService issues partner keys and answers the read-only API. It reads
// listings the way an anonymous visitor does, never with more.
type PublicAPIService struct {
	pool     *pgxpool.Pool
	admin    *AdminService
	listings *ListingService
	origin   string
}

// NewPublicAPIService creates a PublicAPIService.
func NewPublicAPIService(pool *pgxpool.Pool, admin *AdminService, listings *ListingService, publicOrigin string) *PublicAPIService {
	return &PublicAPIService{pool: pool, admin: admin, listings: listings, origin: strings.TrimRight(publicOrigin, "/")}
}

// CreateAPIKeyInput is a new partner key.
type CreateAPIKeyInput struct {
	Name  string `json:"name"`
	Owner string `json:"owner"`
	// RateLimit is requests per hour; 0 uses the default of 600.
	RateLimit int `json:"rateLimit"`
}

// IssuedAPIKey is a new key with its secret, which is shown this once.
type IssuedAPIKey struct {
	Key    models.APIKey `json:"key"`
	Secret string        `json:"secret"`
}

// CreateKey issues a key. Only an admin may.
func (s *PublicAPIService) CreateKey(ctx context.Context, actorID uuid.UUID, in CreateAPIKeyInput) (IssuedAPIKey, error) {
	var out IssuedAPIKey
	if err := s.admin.Authorize(ctx, actorID); err != nil {
		return out, err
	}
	in.Name, in.Owner = strings.TrimSpace(in.Name), strings.TrimSpace(in.Owner)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 100 {
		return out, apierr.Validation("Name must be 1 to 100 characters.")
	}
	if n := utf8.RuneCountInString(in.Owner); n < 1 || n > 200 {
		return out, apierr.Validation("Owner must be 1 to 200 characters.")
	}
	if in.RateLimit == 0 {
		in.RateLimit = defaultAPIRateLimit
	}
	if in.RateLimit < 1 || in.RateLimit > maxAPIRateLimit {
		return out, apierr.Validation("The rate limit must be between 1 and 100,000 requests an hour.")
	}
	raw, _, err := auth.NewRefreshToken()
	if err != nil {
		return out, err
	}
	out.Secret = apiKeyPrefix + raw
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		out.Key, err = repos.InsertAPIKey(ctx, tx, models.APIKey{
			Name: in.Name, Owner: in.Owner, Prefix: out.Secret[:apiKeyShownChars],
			Scopes: []string{models.ScopeListingsRead}, RateLimit: in.RateLimit,
		}, auth.HashRefreshToken(out.Secret), actorID)
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "api_key.created", "api_key", out.Key.ID, map[string]any{"name": in.Name, "owner": in.Owner})
	})
	return out, err
}

// Keys lists every key. Only an admin may.
func (s *PublicAPIService) Keys(ctx context.Context, actorID uuid.UUID) ([]models.APIKey, error) {
	if err := s.admin.Authorize(ctx, actorID); err != nil {
		return nil, err
	}
	return repos.APIKeys(ctx, s.pool)
}

// RevokeKey ends a key at once. Only an admin may.
func (s *PublicAPIService) RevokeKey(ctx context.Context, actorID, keyID uuid.UUID) error {
	if err := s.admin.Authorize(ctx, actorID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := repos.RevokeAPIKey(ctx, tx, keyID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("API key not found.")
		}
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "api_key.revoked", "api_key", keyID, nil)
	})
}

// Authenticate returns the live key a secret belongs to, if it has the scope.
func (s *PublicAPIService) Authenticate(ctx context.Context, secret, scope string) (models.APIKey, error) {
	if !strings.HasPrefix(secret, apiKeyPrefix) {
		return models.APIKey{}, errBadAPIKey
	}
	k, err := repos.LiveAPIKey(ctx, s.pool, auth.HashRefreshToken(secret))
	if errors.Is(err, repos.ErrNotFound) {
		return k, errBadAPIKey
	}
	if err != nil {
		return k, err
	}
	if !models.Valid(scope, k.Scopes) {
		return k, apierr.Forbidden("This API key can't read that.")
	}
	return k, repos.TouchAPIKey(ctx, s.pool, k.ID)
}

// PublicAPIPage is one page of listings for partners.
type PublicAPIPage struct {
	Listings []models.PublicAPIListing `json:"listings"`
	Total    int                       `json:"total"`
	Limit    int                       `json:"limit"`
	Offset   int                       `json:"offset"`
}

// Listings searches exactly as an anonymous visitor does: published, past early
// access, and masked.
func (s *PublicAPIService) Listings(ctx context.Context, f repos.ListingFilter) (PublicAPIPage, error) {
	f.EarlyAccess, f.Currency = false, ""
	page, err := s.listings.Search(ctx, f, nil)
	if err != nil {
		return PublicAPIPage{}, err
	}
	out := PublicAPIPage{Listings: make([]models.PublicAPIListing, 0, len(page.Listings)), Total: page.Total, Limit: page.Limit, Offset: page.Offset}
	for _, l := range page.Listings {
		out.Listings = append(out.Listings, s.apiListing(l))
	}
	return out, nil
}

// Listing returns one listing an anonymous visitor could open, as a summary.
func (s *PublicAPIService) Listing(ctx context.Context, ref string) (models.PublicAPIListing, error) {
	var none models.PublicAPIListing
	id, err := s.listings.Resolve(ctx, ref)
	if err != nil {
		return none, err
	}
	// The anonymous page decides visibility: drafts, removed and early listings 404.
	if _, err := s.listings.Detail(ctx, id, nil); err != nil {
		return none, err
	}
	cards, err := repos.ListingSummariesByID(ctx, s.pool, []uuid.UUID{id})
	if err != nil {
		return none, err
	}
	if len(cards) == 0 {
		return none, errListingNotFound
	}
	return s.apiListing(cards[0]), nil
}

func (s *PublicAPIService) apiListing(l models.ListingSummary) models.PublicAPIListing {
	return models.PublicAPIListing{
		ID: l.ID, URL: s.origin + l.Path, Name: l.Name, Tagline: l.Tagline, Category: l.Category, AssetType: l.AssetType, BillingModel: l.BillingModel,
		Stage: l.Stage, TechStack: l.TechStack, ListingType: l.ListingType, Status: l.Status, AskingPriceCents: l.AskingPriceCents,
		Auction: l.Auction, Currency: l.Currency, PublishedAt: l.PublishedAt, AgeMonths: l.AgeMonths, MRRCents: l.MRRCents,
		PayingCustomers: l.PayingCustomers, Traction: l.Traction, RevenueVerified: l.RevenueVerified,
		CodeScanPassed: l.CodeScanPassed, DomainUnverified: l.DomainUnverified, NDARequired: l.NDARequired,
	}
}
