package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/siteinfo"
	"github.com/productexit/productexit/server/internal/storage"
)

// MaxPriceCents caps prices and offers ($100M) so fee math cannot overflow.
const MaxPriceCents int64 = 10_000_000_000

const (
	maxServices   = 30
	maxInclusions = 20
)

var errProductNotFound = apierr.NotFound("Product not found.")

// StudioService is the seller's workspace: products, readiness and listings.
type StudioService struct {
	pool      *pgxpool.Pool
	lookupTXT TXTLookup // nil uses the system resolver
	fetchPage PageFetch // reads a home page for the meta-tag domain check
	images    *storage.Images
	blobs     storage.Store
	valuation *ValuationService // suggested price ranges; nil builds one per call
	// blockPlaceholders refuses signatures on documents with template blanks.
	blockPlaceholders bool
	// social says where a listing would be auto-posted; nil offers no opt-out.
	social *SocialService
}

// WithSocial lets the Studio say whether Product Exit will post a listing on
// its social pages, so the opt-out shows only when posting can happen.
func (s *StudioService) WithSocial(social *SocialService) *StudioService {
	s.social = social
	return s
}

// NewStudioService creates a StudioService.
func NewStudioService(pool *pgxpool.Pool) *StudioService {
	return &StudioService{pool: pool, images: storage.NewImages("", nil), fetchPage: siteinfo.New(siteinfo.Options{}).Fetch}
}

// WithLogoDir stores logos and gallery images on local disk in dir. An empty
// dir keeps the current store. The running app uses WithImages so the storage
// driver applies.
func (s *StudioService) WithLogoDir(dir string) *StudioService {
	if dir != "" {
		s.images = storage.NewImages(dir, nil)
	}
	return s
}

// WithImages stores logos and gallery images. Nil keeps the current store.
func (s *StudioService) WithImages(images *storage.Images) *StudioService {
	if images != nil {
		s.images = images
	}
	return s
}

// WithValuation shares a ValuationService (and its coefficient cache) with Studio.
func (s *StudioService) WithValuation(v *ValuationService) *StudioService {
	s.valuation = v
	return s
}

// WithBlobs sets where data-room files live, so deleting a product removes them too.
func (s *StudioService) WithBlobs(blobs storage.Store) *StudioService {
	s.blobs = blobs
	return s
}

func cardFrom(r repos.StudioRow) models.StudioProductCard {
	c := r.Card
	items := Readiness(r.Ready)
	c.ReadyCount, c.ReadyTotal = readyCount(items), requiredCount(items)
	c.Column = studioColumn(c.Stage, c.ListingStatus)
	c.DeleteBlockedReason = deleteBlockedReason(r.OfferTotal, r.BidTotal, r.OnRecord)
	if c.Column == models.ColumnListed {
		// Publishing required a complete checklist.
		c.ReadyCount = c.ReadyTotal
	}
	return c
}

// Products lists the owner's products for the pipeline.
func (s *StudioService) Products(ctx context.Context, ownerID uuid.UUID) ([]models.StudioProductCard, error) {
	rows, err := repos.StudioProducts(ctx, s.pool, ownerID, nil)
	if err != nil {
		return nil, err
	}
	traffic, err := ownerTraffic(ctx, s.pool, ownerID)
	if err != nil {
		return nil, err
	}
	out := make([]models.StudioProductCard, 0, len(rows))
	for _, r := range rows {
		c := cardFrom(r)
		if t, ok := traffic[c.ID]; ok {
			c.Traffic = &t
		}
		out = append(out, c)
	}
	return out, nil
}

// Archive lists products a completed sale transferred away from the seller.
// The rows are read-only: the buyer owns the product.
func (s *StudioService) Archive(ctx context.Context, userID uuid.UUID) ([]models.StudioProductCard, error) {
	rows, err := repos.ArchiveProducts(ctx, s.pool, userID, nil)
	if err != nil {
		return nil, err
	}
	out := make([]models.StudioProductCard, 0, len(rows))
	for _, r := range rows {
		out = append(out, cardFrom(r))
	}
	return out, nil
}

// Listings lists every listing the owner has made, live ones first.
func (s *StudioService) Listings(ctx context.Context, ownerID uuid.UUID) ([]models.StudioListingRow, error) {
	return repos.SellerListings(ctx, s.pool, ownerID)
}

// Product returns the Studio detail panel for one of the owner's products.
func (s *StudioService) Product(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	return s.loadProduct(ctx, ownerID, productID, false)
}

// ArchiveProduct is the former seller's read-only copy of a product a sale
// transferred to the buyer. Anyone else, including the buyer, gets 404.
func (s *StudioService) ArchiveProduct(ctx context.Context, userID, productID uuid.UUID) (models.StudioProduct, error) {
	p, err := s.loadProduct(ctx, userID, productID, true)
	if err != nil {
		return p, err
	}
	p.ContentEditable = false
	return p, nil
}

func (s *StudioService) loadProduct(ctx context.Context, userID, productID uuid.UUID, archive bool) (models.StudioProduct, error) {
	var rows []repos.StudioRow
	var err error
	if archive {
		rows, err = repos.ArchiveProducts(ctx, s.pool, userID, &productID)
	} else {
		rows, err = repos.StudioProducts(ctx, s.pool, userID, &productID)
	}
	if err != nil {
		return models.StudioProduct{}, err
	}
	if len(rows) == 0 {
		return models.StudioProduct{}, errProductNotFound
	}
	row := rows[0]
	card := cardFrom(row)

	f, err := repos.GetStudioProductFields(ctx, s.pool, productID)
	if err != nil {
		return models.StudioProduct{}, err
	}
	p := models.StudioProduct{
		ID: card.ID, LogoURL: models.LogoURL(productID, f.LogoFile, f.UpdatedAt), Name: card.Name, Tagline: card.Tagline, Description: f.Description, Runbook: f.Runbook,
		Category: f.Category, BillingModel: f.BillingModel, AssetType: f.AssetType, Stage: card.Stage, Column: card.Column,
		TechStack: f.TechStack, WebsiteURL: f.WebsiteURL, MRRCents: card.MRRCents,
		RevenueVerified: row.Ready.RevenueVerified, Readiness: Readiness(row.Ready),
		NoThirdPartyAccounts: row.Ready.NoThirdPartyAccounts, NoDomainKind: row.Ready.NoDomainKind,
		SuggestedPriceCents: suggestedPrice(card.MRRCents), Offers: []models.Offer{}, ActiveDealID: card.ActiveDealID,
		DeleteBlockedReason: card.DeleteBlockedReason, SaleFigures: card.SaleFigures,
	}
	if p.Sources, err = repos.ProductSources(ctx, s.pool, productID); err != nil {
		return p, err
	}
	// The seller's processor links stay on their archive and the new owner's
	// own links on the owner's Studio. Neither sees the other's (F-19).
	p.Sources = sourcesForViewer(p.Sources, archive)
	if !archive {
		if p.RevenueHandover, err = repos.RevenueHandoverFor(ctx, s.pool, productID); err != nil {
			return p, err
		}
	}
	if p.Stats, err = repos.ProductStats(ctx, s.pool, productID, archive); err != nil {
		return p, err
	}
	val := s.valuation
	if val == nil {
		val = NewValuationService(s.pool, nil, "")
	}
	if f.AssetType == models.AssetSocialChannel {
		// The suggestions come from a model of software businesses.
		p.SuggestedPriceCents = 0
		if err := attachChannel(ctx, s.pool, userID, productID, archive, &p); err != nil {
			return p, err
		}
	} else if !archive {
		if p.SuggestedRange, err = val.SuggestedRange(ctx, productID); err != nil {
			return p, err
		}
	}
	sold, err := repos.ProductSold(ctx, s.pool, productID)
	if err != nil {
		return p, err
	}
	// A newer draft is the "current" listing, so the status alone can hide a sale.
	p.ContentEditable = listingContentEditable(card.ListingStatus, sold)
	if err := s.attachDomainChallenge(ctx, productID, &p); err != nil {
		return p, err
	}
	if p.Services, err = repos.ProductServices(ctx, s.pool, productID); err != nil {
		return p, err
	}
	if err := s.attachMedia(ctx, productID, &p); err != nil {
		return p, err
	}
	if p.NDA, err = studioNDA(ctx, s.pool, productID); err != nil {
		return p, err
	}
	listing, err := repos.CurrentListing(ctx, s.pool, productID, false)
	switch {
	case err == nil:
		p.Listing = &listing
		proofPrice, err := repos.ProofPriceCents(ctx, s.pool, listing.AskingPriceCents, listing.Currency)
		if err != nil {
			return p, err
		}
		listing.ProofTier = models.TierForPrice(proofPrice)
		if s.social != nil && !archive {
			if listing.SocialPosting, err = s.social.Posting(ctx, listing); err != nil {
				return p, err
			}
		}
		former, err := repos.ProductFormerOwner(ctx, s.pool, productID)
		if err != nil {
			return p, err
		}
		if former != uuid.Nil && !archive {
			// The listing is the seller's: its hidden minimum and offers stay with them.
			listing.ReservePriceCents = nil
			break
		}
		if p.Offers, err = repos.PendingOffersForListing(ctx, s.pool, listing.ID); err != nil {
			return p, err
		}
	case !errors.Is(err, repos.ErrNotFound):
		return p, err
	}
	return p, nil
}

// CreateProductInput is a new product from the Studio.
type CreateProductInput struct {
	Name         string `json:"name"`
	Tagline      string `json:"tagline"`
	Description  string `json:"description"`
	Category     string `json:"category"`
	BillingModel string `json:"billingModel"`
	Stage        string `json:"stage"`
	// AssetType is what is being sold. Empty (an older client) means a web app.
	AssetType  string   `json:"assetType"`
	TechStack  []string `json:"techStack"`
	WebsiteURL string   `json:"websiteUrl"`
}

// maxOwnedProducts bounds the Studio list, which has no pages.
const maxOwnedProducts = 200

// CreateProduct adds a product to the owner's Studio.
func (s *StudioService) CreateProduct(ctx context.Context, ownerID uuid.UUID, in CreateProductInput) (models.StudioProduct, error) {
	name, tagline, description := strings.TrimSpace(in.Name), strings.TrimSpace(in.Tagline), strings.TrimSpace(in.Description)
	if err := checkLen("Name", name, 1, 80); err != nil {
		return models.StudioProduct{}, err
	}
	if err := checkLen("Tagline", tagline, 0, 160); err != nil {
		return models.StudioProduct{}, err
	}
	if err := checkLen("Description", description, 0, 10000); err != nil {
		return models.StudioProduct{}, err
	}
	if !models.Valid(in.Category, models.Categories) {
		return models.StudioProduct{}, apierr.Validation("Choose a category.")
	}
	if !models.Valid(in.BillingModel, models.BillingModels) {
		return models.StudioProduct{}, apierr.Validation("Choose a billing model.")
	}
	if !models.Valid(in.Stage, models.ProductStages) {
		return models.StudioProduct{}, apierr.Validation("Choose a stage.")
	}
	assetType := in.AssetType
	if assetType == "" {
		assetType = models.AssetWebApp
	}
	if !models.Valid(assetType, models.AssetTypes) {
		return models.StudioProduct{}, apierr.Validation("Choose what you are selling.")
	}
	stage := in.Stage
	if assetType == models.AssetSocialChannel {
		if err := requireChannelListings(ctx, s.pool); err != nil {
			return models.StudioProduct{}, err
		}
		// Saving the channel's details sets the stage from its revenue.
		stage = models.StagePreRevenue
	}
	stack, err := cleanTechStack(in.TechStack)
	if err != nil {
		return models.StudioProduct{}, err
	}
	website, err := cleanWebsite(in.WebsiteURL)
	if err != nil {
		return models.StudioProduct{}, err
	}

	if n, err := repos.CountOwnedProducts(ctx, s.pool, ownerID); err != nil {
		return models.StudioProduct{}, err
	} else if n >= maxOwnedProducts {
		return models.StudioProduct{}, apierr.Conflict("You have the most listings an account can hold. Delete a draft you no longer need first.")
	}
	if err := requireCleanText(append([]string{name, tagline, description}, stack...)...); err != nil {
		return models.StudioProduct{}, err
	}

	// With no website there is nothing to verify, so the domain step starts optional.
	var noDomain *string
	if website == nil {
		noDomain = models.NoDomainKindFor(assetType)
	}

	var id uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		id, err = repos.CreateProduct(ctx, tx, repos.NewProduct{
			OwnerID: ownerID, Name: name, Tagline: tagline, Description: description, Category: in.Category, BillingModel: in.BillingModel,
			Stage: stage, AssetType: assetType, NoDomainKind: noDomain, TechStack: stack, WebsiteURL: website,
		})
		if err != nil {
			return err
		}
		return repos.EnsureDataRoomFolders(ctx, tx, id)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, id)
}

// UpdateProductInput patches product fields; nil fields are unchanged.
// On a live listing everything but Stage and AssetType may change.
type UpdateProductInput struct {
	Name         *string   `json:"name"`
	Tagline      *string   `json:"tagline"`
	Description  *string   `json:"description"`
	Runbook      *string   `json:"runbook"`
	Stage        *string   `json:"stage"`
	Category     *string   `json:"category"`
	BillingModel *string   `json:"billingModel"`
	AssetType    *string   `json:"assetType"`
	TechStack    *[]string `json:"techStack"`
	WebsiteURL   *string   `json:"websiteUrl"` // empty clears it
}

// UpdateProduct edits a product. A live listing's text can change, but not
// its stage, and its required copy can't be blanked.
func (s *StudioService) UpdateProduct(ctx context.Context, ownerID, productID uuid.UUID, in UpdateProductInput) (models.StudioProduct, error) {
	patch := repos.ProductPatch{Name: trimPtr(in.Name), Tagline: trimPtr(in.Tagline),
		Description: trimPtr(in.Description), Runbook: trimPtr(in.Runbook), Stage: in.Stage,
		Category: in.Category, BillingModel: in.BillingModel, AssetType: in.AssetType}
	for _, c := range []struct {
		label    string
		v        *string
		min, max int
	}{{"Name", patch.Name, 1, 80}, {"Tagline", patch.Tagline, 0, 160}, {"Description", patch.Description, 0, 10000},
		{"Runbook", patch.Runbook, 0, 20000}} {
		if c.v != nil {
			if err := checkLen(c.label, *c.v, c.min, c.max); err != nil {
				return models.StudioProduct{}, err
			}
		}
	}
	if in.Stage != nil && !models.Valid(*in.Stage, models.ProductStages) {
		return models.StudioProduct{}, apierr.Validation("Choose a stage.")
	}
	if in.Category != nil && !models.Valid(*in.Category, models.Categories) {
		return models.StudioProduct{}, apierr.Validation("Choose a category.")
	}
	if in.BillingModel != nil && !models.Valid(*in.BillingModel, models.BillingModels) {
		return models.StudioProduct{}, apierr.Validation("Choose a billing model.")
	}
	if in.AssetType != nil && !models.Valid(*in.AssetType, models.AssetTypes) {
		return models.StudioProduct{}, apierr.Validation("Choose what you are selling.")
	}
	if in.TechStack != nil {
		stack, err := cleanTechStack(*in.TechStack)
		if err != nil {
			return models.StudioProduct{}, err
		}
		patch.TechStack = stack
	}
	if in.WebsiteURL != nil {
		site, err := cleanWebsite(*in.WebsiteURL)
		if err != nil {
			return models.StudioProduct{}, err
		}
		w := ""
		if site != nil {
			w = *site
		}
		patch.WebsiteURL = &w
	}

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		live, err := lockOwnedContent(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		if live {
			if in.Stage != nil {
				return apierr.Conflict("The stage can't change while the product is listed or in review.")
			}
			if in.AssetType != nil {
				return apierr.Conflict("What you are selling can't change while it is listed or in review.")
			}
			if patch.Description != nil && *patch.Description == "" {
				return apierr.Validation("A listed product needs a description.")
			}
		}
		stored, err := repos.GetStudioProductFields(ctx, tx, productID)
		if err != nil {
			return err
		}
		wasChannel := stored.AssetType == models.AssetSocialChannel
		if in.AssetType != nil && *in.AssetType != stored.AssetType && (wasChannel || *in.AssetType == models.AssetSocialChannel) {
			return apierr.Conflict("A social channel can't be changed to or from another type. Start a new listing instead.")
		}
		if wasChannel && in.Stage != nil {
			return apierr.Conflict("A channel's stage follows its revenue. Edit the channel details instead.")
		}
		if err := requireCleanText(append(addedText(stored.TechStack, patch.TechStack), changedText(stored.Name, patch.Name),
			changedText(stored.Tagline, patch.Tagline), changedText(stored.Description, patch.Description))...); err != nil {
			return err
		}
		return repos.UpdateProduct(ctx, tx, productID, patch)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// ReplaceServices sets the third-party account inventory.
func (s *StudioService) ReplaceServices(ctx context.Context, ownerID, productID uuid.UUID, services []models.ProductService, none bool) (models.StudioProduct, error) {
	if len(services) > maxServices {
		return models.StudioProduct{}, apierr.Validation(fmt.Sprintf("List at most %d services.", maxServices))
	}
	if none && len(services) > 0 {
		return models.StudioProduct{}, apierr.Validation("Clear the account list before marking that there are no third-party accounts.")
	}
	clean := make([]models.ProductService, 0, len(services))
	for i, svc := range services {
		svc.Layer, svc.Service = strings.TrimSpace(svc.Layer), strings.TrimSpace(svc.Service)
		svc.TransfersAs, svc.CostNote = strings.TrimSpace(svc.TransfersAs), strings.TrimSpace(svc.CostNote)
		row := fmt.Sprintf("Service %d: ", i+1)
		if err := checkLen(row+"layer", svc.Layer, 1, 40); err != nil {
			return models.StudioProduct{}, err
		}
		if err := checkLen(row+"service", svc.Service, 1, 80); err != nil {
			return models.StudioProduct{}, err
		}
		if err := checkLen(row+"transfers as", svc.TransfersAs, 0, 120); err != nil {
			return models.StudioProduct{}, err
		}
		if err := checkLen(row+"cost note", svc.CostNote, 0, 40); err != nil {
			return models.StudioProduct{}, err
		}
		if svc.MonthlyCostCents != nil && (*svc.MonthlyCostCents < 0 || *svc.MonthlyCostCents > MaxPriceCents) {
			return models.StudioProduct{}, apierr.Validation(row + "monthly cost is out of range.")
		}
		clean = append(clean, svc)
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if err := repos.ReplaceServices(ctx, tx, productID, clean, none); err != nil {
			return err
		}
		// Margin and profit fall back to the inventory total, so the summary changes with it.
		return repos.RefreshMetricSummary(ctx, tx, productID)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// UpdateListingInput edits the draft listing; nil fields are unchanged.
type UpdateListingInput struct {
	// ListingType is fixed_price or auction. For auctions, AskingPriceCents
	// is the starting bid and ReservePriceCents the minimum price.
	ListingType       *string `json:"listingType"`
	ReservePriceCents *int64  `json:"reservePriceCents"`
	AuctionDays       *int    `json:"auctionDays"`
	// Currency is the listing currency, one the platform supports. Locked once the listing is in review or live.
	Currency         *string   `json:"currency"`
	AskingPriceCents *int64    `json:"askingPriceCents"`
	SaleReason       *string   `json:"saleReason"`
	Inclusions       *[]string `json:"inclusions"`
	SupportDays      *int      `json:"supportDays"`
	NonCompeteMonths *int      `json:"nonCompeteMonths"`
	// Signing is needed with SupportDays or NonCompeteMonths: saving them signs the handover contract.
	Signing
	// Buyer requirements lock with the price: they cannot change on a listing in review or live.
	RequireVerifiedIdentity *bool `json:"requireVerifiedIdentity"`
	RequireProofOfFunds     *bool `json:"requireProofOfFunds"`
	// UseLOI opts every accepted offer into a letter of intent, including ones under the platform threshold.
	UseLOI *bool `json:"useLoi"`
	// SocialAutopostOptOut keeps the listing off Product Exit's social pages.
	// Editable on a draft and while live; opting out takes live posts down.
	SocialAutopostOptOut *bool `json:"socialAutopostOptOut"`
}

// UpdateListing edits (creating if needed) the product's draft listing.
// Changing the format, price, reserve or duration clears the price confirmation.
// On a listing in review or live only the copy and the LOI and social choices
// change, on that same listing: the price and terms are what a reviewer approves
// and buyers rely on. A seller who wants to change them takes the listing out of
// review first (WithdrawFromReview).
func (s *StudioService) UpdateListing(ctx context.Context, ownerID, productID uuid.UUID, in UpdateListingInput) (models.StudioProduct, error) {
	rules, err := loadAuctionRules(ctx, s.pool)
	if err != nil {
		return models.StudioProduct{}, err
	}
	if in.ListingType != nil && !models.Valid(*in.ListingType, models.ListingTypes) {
		return models.StudioProduct{}, apierr.Validation("Choose fixed price or auction.")
	}
	if in.ReservePriceCents != nil {
		if err := checkPrice(*in.ReservePriceCents); err != nil {
			return models.StudioProduct{}, apierr.Validation("Minimum price must be between $1 and $100,000,000.")
		}
	}
	if in.AuctionDays != nil && !validDuration(rules, *in.AuctionDays) {
		return models.StudioProduct{}, apierr.Validation(fmt.Sprintf("Auction duration must be one of %v days.", rules.DurationsDays))
	}
	if in.AskingPriceCents != nil {
		if err := checkPrice(*in.AskingPriceCents); err != nil {
			return models.StudioProduct{}, err
		}
	}
	var currency *string
	if in.Currency != nil {
		code, err := checkCurrency(ctx, s.pool, *in.Currency)
		if err != nil {
			return models.StudioProduct{}, err
		}
		currency = &code
	}
	reason := trimPtr(in.SaleReason)
	if reason != nil {
		if err := checkLen("Why you are selling", *reason, 0, 4000); err != nil {
			return models.StudioProduct{}, err
		}
	}
	var inclusions []string
	if in.Inclusions != nil {
		if len(*in.Inclusions) > maxInclusions {
			return models.StudioProduct{}, apierr.Validation(fmt.Sprintf("List at most %d included items.", maxInclusions))
		}
		for _, label := range *in.Inclusions {
			if label = strings.TrimSpace(label); label != "" {
				if err := checkLen("Included item", label, 1, 120); err != nil {
					return models.StudioProduct{}, err
				}
				inclusions = append(inclusions, label)
			}
		}
	}
	if in.SupportDays != nil && (*in.SupportDays < 0 || *in.SupportDays > 365) {
		return models.StudioProduct{}, apierr.Validation("Support window must be 0 to 365 days.")
	}
	if in.NonCompeteMonths != nil && (*in.NonCompeteMonths < 0 || *in.NonCompeteMonths > 60) {
		return models.StudioProduct{}, apierr.Validation("Non-compete must be 0 to 60 months.")
	}
	// Saving the handover terms signs that contract. The typed name is the signature.
	var signedName *string
	if in.SupportDays != nil || in.NonCompeteMonths != nil {
		if err := requireVerifiedEmail(ctx, s.pool, ownerID); err != nil {
			return models.StudioProduct{}, err
		}
		if err := in.checkConsent(); err != nil {
			return models.StudioProduct{}, err
		}
		name, err := signatureName(in.SignedName)
		if err != nil {
			return models.StudioProduct{}, err
		}
		signedName = &name
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		live, err := lockOwnedContent(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		if live {
			current, err := repos.CurrentListing(ctx, tx, productID, true)
			if err != nil {
				return err
			}
			inReview := current.Status == models.ListingPendingReview
			priceOrTerms := in.ListingType != nil || in.ReservePriceCents != nil || in.AuctionDays != nil || in.Currency != nil ||
				in.AskingPriceCents != nil || in.SupportDays != nil || in.NonCompeteMonths != nil
			requirements := in.RequireVerifiedIdentity != nil || in.RequireProofOfFunds != nil
			if inReview && (priceOrTerms || requirements) {
				return errListingInReview
			}
			// Buyers may have seen or bid on the price and terms, so only the copy changes.
			if priceOrTerms {
				return apierr.Conflict("Price, format and handover terms can't change while the listing is live.")
			}
			if requirements {
				return apierr.Conflict("This product is listed for sale, so it can't be edited right now.")
			}
			if reason != nil && *reason == "" {
				return apierr.Validation("A listed product needs a reason for selling.")
			}
			if err := checkListingText(current, reason, inclusions); err != nil {
				return err
			}
			if err := repos.UpdateListing(ctx, tx, current.ID, repos.ListingPatch{SaleReason: reason, UseLOI: in.UseLOI,
				SocialAutopostOptOut: in.SocialAutopostOptOut}); err != nil {
				return err
			}
			if in.SocialAutopostOptOut != nil && *in.SocialAutopostOptOut {
				if err := repos.RequestSocialDeletion(ctx, tx, current.ID, "seller opted out"); err != nil {
					return err
				}
			}
			if in.Inclusions != nil {
				return repos.ReplaceInclusions(ctx, tx, current.ID, inclusions)
			}
			return nil
		}
		listing, err := draftListing(ctx, tx, productID)
		if err != nil {
			return err
		}
		if err := checkListingText(listing, reason, inclusions); err != nil {
			return err
		}
		patch := repos.ListingPatch{
			SaleReason: reason, SupportDays: in.SupportDays, NonCompeteMonths: in.NonCompeteMonths,
			HandoverSignedName:      signedName,
			RequireVerifiedIdentity: in.RequireVerifiedIdentity, RequireProofOfFunds: in.RequireProofOfFunds,
			UseLOI: in.UseLOI, SocialAutopostOptOut: in.SocialAutopostOptOut,
		}
		changed := func(next *int64, cur int64) bool { return next != nil && *next != cur }
		if changed(in.AskingPriceCents, listing.AskingPriceCents) {
			patch.AskingPriceCents = in.AskingPriceCents
		}
		if in.ListingType != nil && *in.ListingType != listing.ListingType {
			patch.ListingType = in.ListingType
		}
		if in.ReservePriceCents != nil && (listing.ReservePriceCents == nil || *in.ReservePriceCents != *listing.ReservePriceCents) {
			patch.ReservePriceCents = in.ReservePriceCents
		}
		if in.AuctionDays != nil && (listing.AuctionDays == nil || *in.AuctionDays != *listing.AuctionDays) {
			patch.AuctionDays = in.AuctionDays
		}
		if currency != nil && *currency != listing.Currency {
			patch.Currency = currency
			// A channel's reviewed revenue is in the listing's currency.
			if err := repos.SupersedeChannelReviews(ctx, tx, productID); err != nil {
				return err
			}
		}
		patch.ClearPriceConfirmation = patch.AskingPriceCents != nil || patch.ListingType != nil ||
			patch.ReservePriceCents != nil || patch.AuctionDays != nil
		patch.ClearPriceConfirmation = patch.ClearPriceConfirmation || patch.Currency != nil

		// Check the merged values: a fixed price carries no auction settings,
		// and an auction's minimum price can't sit below its starting bid.
		kind, price, reserve := listing.ListingType, listing.AskingPriceCents, listing.ReservePriceCents
		if patch.ListingType != nil {
			kind = *patch.ListingType
		}
		if patch.AskingPriceCents != nil {
			price = *patch.AskingPriceCents
		}
		if patch.ReservePriceCents != nil {
			reserve = patch.ReservePriceCents
		}
		if kind == models.ListingTypeFixed {
			patch.ReservePriceCents, patch.AuctionDays = nil, nil
			patch.ClearAuction = listing.ReservePriceCents != nil || listing.AuctionDays != nil
		} else if reserve != nil && *reserve < price {
			return apierr.Validation("The minimum price can't be lower than the starting bid.")
		}
		if err := repos.UpdateListing(ctx, tx, listing.ID, patch); err != nil {
			return err
		}
		if signedName != nil {
			if err := s.recordHandoverSignature(ctx, tx, ownerID, listing, in, *signedName); err != nil {
				return err
			}
		}
		if in.Inclusions != nil {
			return repos.ReplaceInclusions(ctx, tx, listing.ID, inclusions)
		}
		return nil
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// checkListingText refuses objectionable text in what an edit changes of the
// listing's own copy.
func checkListingText(stored models.StudioListing, reason *string, inclusions []string) error {
	return requireCleanText(append(addedText(stored.Inclusions, inclusions), changedText(stored.SaleReason, reason))...)
}

// recordHandoverSignature records the seller signing the handover contract
// with the terms as this save leaves them. It replaces any earlier signature on
// the listing. listing is the draft as it was before the save.
func (s *StudioService) recordHandoverSignature(ctx context.Context, tx pgx.Tx, ownerID uuid.UUID,
	listing models.StudioListing, in UpdateListingInput, name string) error {
	value := func(next, current *int) int {
		if next != nil {
			return *next
		}
		if current != nil {
			return *current
		}
		return 0
	}
	product, err := repos.ProductName(ctx, tx, listing.ID)
	if err != nil {
		return err
	}
	if err := repos.VoidHandoverSignatures(ctx, tx, listing.ID, "handover terms signed again"); err != nil {
		return err
	}
	return recordSignature(ctx, tx, s.blockPlaceholders, ownerID, name, in.Signing, signedDocument{
		subject: models.SignatureHandoverContract, listingID: &listing.ID, role: "seller",
		text: HandoverContract(product, value(in.SupportDays, listing.SupportDays),
			value(in.NonCompeteMonths, listing.NonCompeteMonths)),
	})
}

// ConfirmPrice confirms the draft listing's price and format. An auction
// needs its starting bid, minimum price and duration set first.
func (s *StudioService) ConfirmPrice(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOwnedEditable(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		listing, err := draftListing(ctx, tx, productID)
		if err != nil {
			return err
		}
		if listing.ListingType == models.ListingTypeAuction && (listing.ReservePriceCents == nil || listing.AuctionDays == nil) {
			return apierr.Validation("Set the auction's minimum price and duration before confirming.")
		}
		return repos.UpdateListing(ctx, tx, listing.ID, repos.ListingPatch{ConfirmPrice: true})
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// AcceptHighBid sells an auction that ended below its minimum price to the
// highest bidder, at their bid.
func (s *StudioService) AcceptHighBid(ctx context.Context, ownerID, productID uuid.UUID, signing Signing) (uuid.UUID, error) {
	if err := requireVerifiedEmail(ctx, s.pool, ownerID); err != nil {
		return uuid.Nil, err
	}
	terms, err := loadDealTerms(ctx, s.pool)
	if err != nil {
		return uuid.Nil, err
	}
	var dealID uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, err := lockEndedAuction(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		if listing.BidCount == 0 {
			return apierr.Conflict("This auction ended with no bids. Relist it instead.")
		}
		top, err := repos.TopBid(ctx, tx, listing.ID)
		if err != nil {
			return err
		}
		if err := requireStepUp(ctx, tx, ownerID, moneyIn(top.AmountCents, listing.Currency)); err != nil {
			return err
		}
		// A letter of intent opens unsigned, so consent is asked for when it is signed.
		var sellerSigning *Signing
		if !terms.usesLOI(listing, top.AmountCents) {
			if err := signing.checkConsent(); err != nil {
				return err
			}
			if signing.SignedName, err = signatureName(signing.SignedName); err != nil {
				return err
			}
			sellerSigning = &signing
		}
		dealID, err = openDeal(ctx, tx, terms, listing, dealOrigin{
			buyerID: top.BidderID, amountCents: top.AmountCents, bidID: &top.ID, actorID: &ownerID,
			sellerSigning: sellerSigning, blockPlaceholders: s.blockPlaceholders, auditPool: s.pool,
		})
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "auction.high_bid_accepted", "deal", dealID,
			map[string]any{"bidId": top.ID, "amountCents": top.AmountCents, "feeBps": terms.forListing(listing).feeBps})
	})
	return dealID, err
}

// Relist withdraws an ended auction and starts a new draft with the same
// copy and settings, so the seller can adjust and publish again.
func (s *StudioService) Relist(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		old, err := lockEndedAuction(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		prev, err := repos.CurrentListing(ctx, tx, productID, true)
		if err != nil {
			return err
		}
		if err := repos.SetListingStatus(ctx, tx, old.ID, models.ListingWithdrawn); err != nil {
			return err
		}
		// A counter-offer to the high bidder was for the auction that is over.
		if _, err := declineOpenOffers(ctx, tx, old); err != nil {
			return err
		}
		// The promotion is not carried over: an admin promotes the new listing.
		if _, err := repos.EndListingPromotion(ctx, tx, old.ID, nil, "relisted"); err != nil {
			return err
		}
		id, err := repos.CreateRelistedDraft(ctx, tx, old.ID)
		if err != nil {
			return err
		}
		return repos.ReplaceInclusions(ctx, tx, id, prev.Inclusions)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// lockEndedAuction locks the owner's product and its ended auction listing.
func lockEndedAuction(ctx context.Context, tx pgx.Tx, ownerID, productID uuid.UUID) (repos.ListingForOffer, error) {
	owner, _, err := repos.LockProductOwner(ctx, tx, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
		return repos.ListingForOffer{}, errProductNotFound
	}
	if err != nil {
		return repos.ListingForOffer{}, err
	}
	if err := refuseIfSold(ctx, tx, productID); err != nil {
		return repos.ListingForOffer{}, err
	}
	current, err := repos.CurrentListing(ctx, tx, productID, false)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && current.Status != models.ListingEnded) {
		return repos.ListingForOffer{}, apierr.Conflict("Only an auction that has ended can be accepted or relisted.")
	}
	if err != nil {
		return repos.ListingForOffer{}, err
	}
	return repos.LockListing(ctx, tx, current.ID)
}

// Publish lists the product for sale once every readiness item is done, with
// the best plan already paid for.
func (s *StudioService) Publish(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	return s.PublishWithPlan(ctx, ownerID, productID, "")
}

// PublishWithPlan is Publish with the seller's choice from the plan step. A
// paid plan needs its entitlement first: Checkout grants it, and that grant
// publishes the listing. An empty plan uses whatever has been paid for.
func (s *StudioService) PublishWithPlan(ctx context.Context, ownerID, productID uuid.UUID, plan string) (models.StudioProduct, error) {
	switch plan {
	case "", models.PlanBasic, models.PlanPlus, models.PlanPremium:
	default:
		return models.StudioProduct{}, apierr.Validation("Choose the basic, plus or premium plan.")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return publishTx(ctx, tx, ownerID, productID, plan)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// publishableListing locks the product and returns its draft listing if the
// seller may publish it now.
func publishableListing(ctx context.Context, tx pgx.Tx, ownerID, productID uuid.UUID) (models.StudioListing, error) {
	var none models.StudioListing
	if err := requireVerifiedEmail(ctx, tx, ownerID); err != nil {
		return none, err
	}
	// Sold products are refused here. publishTx has no other listing insert.
	if err := lockOwnedEditable(ctx, tx, ownerID, productID); err != nil {
		return none, err
	}
	// A plan paid for before a suspension publishes from the webhook, with no signed-in seller to refuse.
	if suspended, deleted, err := repos.AccountStanding(ctx, tx, ownerID); err != nil {
		return none, err
	} else if suspended || deleted {
		return none, apierr.Conflict("This account is suspended or closed, so its listings can't be published.")
	}
	listing, err := repos.CurrentListing(ctx, tx, productID, true)
	if err == nil && listing.Status == models.ListingPendingReview {
		return none, apierr.Conflict("This listing is already waiting for review.")
	}
	if errors.Is(err, repos.ErrNotFound) || (err == nil && listing.Status != models.ListingDraft) {
		return none, apierr.Conflict("Set an asking price before listing.")
	}
	if err != nil {
		return none, err
	}
	rows, err := repos.StudioProducts(ctx, tx, ownerID, &productID)
	if err != nil {
		return none, err
	}
	if len(rows) == 0 {
		return none, errProductNotFound
	}
	if rows[0].Ready.AssetType == models.AssetSocialChannel {
		if err := requireChannelListings(ctx, tx); err != nil {
			return none, err
		}
	}
	if rows[0].Ready.Stage == models.StageBuilding {
		return none, apierr.Conflict("Move the product to pre-revenue or post-revenue before listing.")
	}
	items := Readiness(rows[0].Ready)
	if left := requiredCount(items) - readyCount(items); left > 0 {
		return none, apierr.Conflict(fmt.Sprintf("Finish the readiness checklist first (%d left).", left))
	}
	nda, err := repos.GetNDASettings(ctx, tx, productID)
	if err != nil {
		return none, err
	}
	if err := requireNDABlanksConfirmed(ctx, tx, productID, nda.Mode); err != nil {
		return none, err
	}
	var requireKYC bool
	if err := repos.GetSetting(ctx, tx, "publish_requires_kyc", &requireKYC); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return none, err
	}
	if requireKYC {
		kyc, err := repos.GetUserKYC(ctx, tx, ownerID)
		if err != nil {
			return none, err
		}
		if kyc != models.KYCVerified {
			return none, apierr.Forbidden("Verify your identity before listing.")
		}
	}
	return listing, nil
}

// publishTx publishes (or submits for review) the product's draft listing.
func publishTx(ctx context.Context, tx pgx.Tx, ownerID, productID uuid.UUID, plan string) error {
	listing, err := publishableListing(ctx, tx, ownerID, productID)
	if err != nil {
		return err
	}
	applied, err := choosePlan(ctx, tx, ownerID, productID, listing.ID, plan)
	if err != nil {
		return err
	}
	inReview, err := reviewRequired(ctx, tx, ownerID, listing.ID)
	if err != nil {
		return err
	}
	action := "listing.published"
	if inReview {
		err, action = repos.SubmitListingForReview(ctx, tx, listing.ID), "listing.submitted_for_review"
	} else {
		err = repos.PublishListing(ctx, tx, listing.ID)
	}
	if err != nil {
		return err
	}
	if err := flagRiskyListing(ctx, tx, listing.ID); err != nil {
		return err
	}
	if !inReview {
		if err := listingWentLive(ctx, tx, listing.ID); err != nil {
			return err
		}
	}
	return repos.AddAudit(ctx, tx, ownerID, action, "listing", listing.ID,
		map[string]any{"askingPriceCents": listing.AskingPriceCents, "plan": applied})
}

// lockOwnedEditable locks the product and rejects it unless the caller owns it
// and the listing is still a draft, in review, or withdrawn. A sold product
// cannot be edited or listed again. Publish goes through this lock. An edit to
// a listing in review counts as a new submission (TouchListingReview).
func lockOwnedEditable(ctx context.Context, tx pgx.Tx, ownerID, productID uuid.UUID) error {
	owner, _, err := repos.LockProductOwner(ctx, tx, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
		return errProductNotFound // never reveal other sellers' products
	}
	if err != nil {
		return err
	}
	if err := refuseIfSold(ctx, tx, productID); err != nil {
		return err
	}
	listing, err := repos.CurrentListing(ctx, tx, productID, true)
	if err == nil && listing.Status == models.ListingSold {
		return soldProductConflict()
	}
	if err == nil && listing.Status == models.ListingRemoved {
		return apierr.Conflict("Product Exit removed this listing, so it can't be edited. See the reason on the listing page.")
	}
	if err == nil && listing.Status != models.ListingDraft && listing.Status != models.ListingPendingReview &&
		listing.Status != models.ListingWithdrawn {
		return apierr.Conflict("This product is listed for sale, so it can't be edited right now.")
	}
	if err == nil && listing.Status == models.ListingPendingReview {
		return repos.TouchListingReview(ctx, tx, listing.ID)
	}
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return err
	}
	return nil
}

// lockOwnedContent locks the product for an edit to its text, stats or logo.
// Unlike lockOwnedEditable it allows a published listing, since sellers can fix
// their copy after posting. live is true for one that is published or in review:
// its required copy can't be blanked, and its stage, price and terms are locked.
// An edit in review counts as a new submission (TouchListingReview). It still
// refuses a sale, a deal in progress, an ended auction, and a removal.
func lockOwnedContent(ctx context.Context, tx pgx.Tx, ownerID, productID uuid.UUID) (live bool, err error) {
	owner, _, err := repos.LockProductOwner(ctx, tx, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
		return false, errProductNotFound
	}
	if err != nil {
		return false, err
	}
	if err := refuseIfSold(ctx, tx, productID); err != nil {
		return false, err
	}
	listing, err := repos.CurrentListing(ctx, tx, productID, true)
	if errors.Is(err, repos.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch listing.Status {
	case models.ListingPublished:
		return true, nil
	case models.ListingPendingReview:
		return true, repos.TouchListingReview(ctx, tx, listing.ID)
	case models.ListingUnderOffer:
		return false, apierr.Conflict("A deal is in progress, so this listing can't be edited right now.")
	case models.ListingEnded:
		return false, apierr.Conflict("This auction has ended. Relist it before editing.")
	case models.ListingRemoved:
		return false, apierr.Conflict("Product Exit removed this listing, so it can't be edited. See the reason on the listing page.")
	case models.ListingSold:
		return false, soldProductConflict()
	default:
		return false, nil
	}
}

// soldProductConflict refuses edits and relists of a product that has sold.
func soldProductConflict() *apierr.Error {
	return apierr.Conflict("This product was sold, so it can't be edited or relisted.")
}

// refuseIfSold rejects Studio changes after a sale. The product may now
// belong to the buyer; either way it cannot be edited or sold again.
// Sold is not a live status, so CurrentListing prefers a newer draft; this
// looks at every listing.
func refuseIfSold(ctx context.Context, db repos.DBTX, productID uuid.UUID) error {
	sold, err := repos.ProductSold(ctx, db, productID)
	if err != nil {
		return err
	}
	if sold {
		return soldProductConflict()
	}
	return nil
}

// listingContentEditable reports whether the seller can change listing copy.
// sold wins even when a newer draft is the current listing.
func listingContentEditable(status *string, sold bool) bool {
	if sold {
		return false
	}
	if status == nil {
		return true
	}
	switch *status {
	case models.ListingUnderOffer, models.ListingEnded, models.ListingRemoved, models.ListingSold:
		return false
	default:
		return true
	}
}

// errListingInReview refuses a change to what a reviewer is deciding on.
var errListingInReview = apierr.Conflict("This listing is in review, so its price, format, handover terms and buyer requirements can't change. Withdraw it from review to edit them.")

// WithdrawFromReview takes the owner's listing out of the review queue and back
// to draft, so its price and terms can change. Publishing submits it again; a
// plan already paid for stays on it.
func (s *StudioService) WithdrawFromReview(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOwnedEditable(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		listing, err := repos.CurrentListing(ctx, tx, productID, true)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && listing.Status != models.ListingPendingReview) {
			return apierr.Conflict("This listing isn't waiting for review.")
		}
		if err != nil {
			return err
		}
		if err := repos.WithdrawListingFromReview(ctx, tx, listing.ID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "listing.review_withdrawn", "listing", listing.ID, nil)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// draftListing returns the product's draft, creating one at the suggested price.
// A sold product never gets another listing. Callers must already have locked
// the product for its owner.
func draftListing(ctx context.Context, tx pgx.Tx, productID uuid.UUID) (models.StudioListing, error) {
	listing, err := repos.CurrentListing(ctx, tx, productID, true)
	if err == nil && listing.Status == models.ListingSold {
		return listing, soldProductConflict()
	}
	if err := refuseIfSold(ctx, tx, productID); err != nil {
		return listing, err
	}
	if err == nil && listing.Status == models.ListingDraft {
		return listing, nil
	}
	if err == nil && listing.Status == models.ListingPendingReview {
		return listing, errListingInReview // it holds the product's only live slot
	}
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return listing, err
	}
	mrr, err := repos.LatestMRR(ctx, tx, productID)
	if err != nil {
		return listing, err
	}
	if _, err := repos.CreateDraftListing(ctx, tx, productID, suggestedPrice(mrr)); err != nil {
		return listing, err
	}
	return repos.CurrentListing(ctx, tx, productID, true)
}

func checkLen(label, v string, minLen, maxLen int) error {
	n := utf8.RuneCountInString(v)
	if n < minLen {
		return apierr.Validation(label + " is required.")
	}
	if n > maxLen {
		return apierr.Validation(fmt.Sprintf("%s must be at most %d characters.", label, maxLen))
	}
	return nil
}

func checkPrice(cents int64) error {
	if cents < 100 || cents > MaxPriceCents {
		return apierr.Validation("Price must be between $1 and $100,000,000.")
	}
	return nil
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}

// cleanWebsite validates an optional http(s) URL. Empty means none.
func cleanWebsite(raw string) (*string, error) {
	w := strings.TrimSpace(raw)
	if w == "" {
		return nil, nil
	}
	u, err := url.Parse(w)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(w) > 200 {
		return nil, apierr.Validation("Website must be an http(s) URL.")
	}
	return &w, nil
}

func cleanTechStack(stack []string) ([]string, error) {
	out := []string{}
	for _, t := range stack {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if err := checkLen("Tech stack entry", t, 1, maxTechNameLen); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if len(out) > maxTechStackFilters {
		return nil, apierr.Validation(fmt.Sprintf("List at most %d technologies.", maxTechStackFilters))
	}
	return out, nil
}

// deleteBlockedReason explains why a product can't be deleted, or "" if it can.
// Any offer or bid, even a withdrawn one, is a record the buyer relies on.
// So is a conversation, an NDA signature or a report, and a listing staff
// removed stays for them to review.
func deleteBlockedReason(offers, bids int, onRecord bool) string {
	switch {
	case offers > 0 && bids > 0:
		return "This listing has offers and bids, so it can't be deleted."
	case offers > 0:
		return "This listing has offers, so it can't be deleted."
	case bids > 0:
		return "This listing has bids, so it can't be deleted."
	case onRecord:
		return "This listing has messages, signed NDAs or a report on it, or was removed by Product Exit, so it can't be deleted."
	}
	return ""
}

// DeleteProduct permanently deletes one of the owner's products and its
// listings. Refused with 409 once other people have dealt with it (deleteBlockedReason).
func (s *StudioService) DeleteProduct(ctx context.Context, ownerID, productID uuid.UUID) error {
	var imgs []models.ProductImage
	var keys []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		owner, _, err := repos.LockProductOwner(ctx, tx, productID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
			return errProductNotFound
		}
		if err != nil {
			return err
		}
		// Lock the listing rows so an offer can't slip in between the check and the delete.
		if _, err := tx.Exec(ctx, `SELECT id FROM listings WHERE product_id = $1 FOR UPDATE`, productID); err != nil {
			return err
		}
		offers, bids, onRecord, err := repos.ProductActivity(ctx, tx, productID)
		if err != nil {
			return err
		}
		if reason := deleteBlockedReason(offers, bids, onRecord); reason != "" {
			return apierr.Conflict(reason)
		}
		// A boost is a payment record; it keeps the product.
		if boosted, err := repos.ProductHasBoosts(ctx, tx, productID); err != nil {
			return err
		} else if boosted {
			return apierr.Conflict("This listing has been boosted, so it can't be deleted. Contact support to close it.")
		}
		imgs, err = repos.ProductImages(ctx, tx, productID)
		if err != nil {
			return err
		}
		keys, err = repos.DataRoomStorageKeys(ctx, tx, productID)
		if err != nil {
			return err
		}
		return repos.DeleteProduct(ctx, tx, productID)
	})
	if err != nil {
		return err
	}
	if s.blobs != nil {
		for _, key := range keys {
			_ = s.blobs.Delete(ctx, key)
		}
	}
	deleteImage(ctx, s.images, storage.PrefixLogos, logoBase(productID))
	for _, i := range imgs {
		deleteImage(ctx, s.images, storage.PrefixProductImages, imageBase(i.ID))
	}
	return nil
}
