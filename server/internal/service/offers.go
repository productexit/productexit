package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/models"
	"github.com/sellbility/sellbility/server/internal/repos"
)

var (
	errListingNotFound = apierr.NotFound("Listing not found.")
	errOfferNotFound   = apierr.NotFound("Offer not found.")
)

// OfferService handles offers and turns an accepted offer into a deal.
type OfferService struct {
	pool *pgxpool.Pool
}

// NewOfferService creates an OfferService.
func NewOfferService(pool *pgxpool.Pool) *OfferService { return &OfferService{pool: pool} }

// MakeOfferInput is a buyer's offer.
type MakeOfferInput struct {
	AmountCents int64  `json:"amountCents"`
	Message     string `json:"message"`
}

// MakeOffer places an offer on a published listing.
func (s *OfferService) MakeOffer(ctx context.Context, buyerID, listingID uuid.UUID, in MakeOfferInput) (models.OfferRef, error) {
	if err := checkPrice(in.AmountCents); err != nil {
		return models.OfferRef{}, apierr.Validation("Offer must be between $1 and $100,000,000.")
	}
	message := strings.TrimSpace(in.Message)
	if err := checkLen("Message", message, 0, 2000); err != nil {
		return models.OfferRef{}, err
	}

	var ref models.OfferRef
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, err := repos.LockListing(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && listing.Status == models.ListingDraft) {
			return errListingNotFound
		}
		if err != nil {
			return err
		}
		if listing.SellerID == buyerID {
			return apierr.Forbidden("You can't make an offer on your own listing.")
		}
		if listing.ListingType == models.ListingTypeAuction {
			return apierr.Conflict("This listing is an auction. Place a bid instead.")
		}
		if listing.Status != models.ListingPublished {
			return apierr.Conflict("This listing isn't accepting offers right now.")
		}
		id, err := repos.CreateOffer(ctx, tx, listingID, buyerID, in.AmountCents, listing.Currency, message)
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Conflict("You already have an open offer on this listing. Withdraw it to make a new one.")
		}
		if err != nil {
			return err
		}
		ref = models.OfferRef{ID: id, AmountCents: in.AmountCents}
		return repos.AddAudit(ctx, tx, buyerID, "offer.created", "offer", id,
			map[string]any{"listingId": listingID, "amountCents": in.AmountCents})
	})
	return ref, err
}

// MyOffers lists the buyer's offers.
func (s *OfferService) MyOffers(ctx context.Context, buyerID uuid.UUID) ([]models.Offer, error) {
	return repos.OffersByBuyer(ctx, s.pool, buyerID)
}

// ReceivedOffers lists offers on the seller's listings, open ones first.
func (s *OfferService) ReceivedOffers(ctx context.Context, sellerID uuid.UUID) ([]models.ReceivedOffer, error) {
	return repos.OffersForSeller(ctx, s.pool, sellerID)
}

// Withdraw cancels the buyer's own pending offer.
func (s *OfferService) Withdraw(ctx context.Context, buyerID, offerID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		offer, err := repos.LockOffer(ctx, tx, offerID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && offer.BuyerID != buyerID) {
			return errOfferNotFound
		}
		if err != nil {
			return err
		}
		if offer.Status != models.OfferPending {
			return apierr.Conflict("Only open offers can be withdrawn.")
		}
		if err := repos.SetOfferStatus(ctx, tx, offerID, models.OfferWithdrawn); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, buyerID, "offer.withdrawn", "offer", offerID, nil)
	})
}

// lockForSeller locks the listing, then the offer, and checks the caller is the seller.
func lockForSeller(ctx context.Context, tx pgx.Tx, sellerID, offerID uuid.UUID) (repos.ListingForOffer, repos.OfferRow, error) {
	// Lock order is always offer, then listing (accept and decline share
	// this helper), so concurrent decisions cannot deadlock.
	peek, err := repos.LockOffer(ctx, tx, offerID)
	if errors.Is(err, repos.ErrNotFound) {
		return repos.ListingForOffer{}, repos.OfferRow{}, errOfferNotFound
	}
	if err != nil {
		return repos.ListingForOffer{}, repos.OfferRow{}, err
	}
	listing, err := repos.LockListing(ctx, tx, peek.ListingID)
	if err != nil {
		return listing, peek, err
	}
	if listing.SellerID != sellerID {
		return listing, peek, errOfferNotFound
	}
	if peek.Status != models.OfferPending {
		return listing, peek, apierr.Conflict("This offer has already been decided.")
	}
	return listing, peek, nil
}

// Decline rejects a pending offer on the seller's listing.
func (s *OfferService) Decline(ctx context.Context, sellerID, offerID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, _, err := lockForSeller(ctx, tx, sellerID, offerID); err != nil {
			return err
		}
		if err := repos.SetOfferStatus(ctx, tx, offerID, models.OfferDeclined); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, sellerID, "offer.declined", "offer", offerID, nil)
	})
}

// AcceptOfferInput is the seller's signature on the handover contract.
type AcceptOfferInput struct {
	SignedName string `json:"signedName"`
}

// Accept accepts an offer: the seller signs the non-compete and post-sale
// support contract, the listing goes under offer, every other open offer is
// declined, and a deal opens. The buyer signs the same contract in the deal room.
func (s *OfferService) Accept(ctx context.Context, sellerID, offerID uuid.UUID, in AcceptOfferInput) (uuid.UUID, error) {
	signedName, err := signatureName(in.SignedName)
	if err != nil {
		return uuid.Nil, err
	}
	terms, err := loadDealTerms(ctx, s.pool)
	if err != nil {
		return uuid.Nil, err
	}
	var dealID uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, offer, err := lockForSeller(ctx, tx, sellerID, offerID)
		if err != nil {
			return err
		}
		if listing.Status != models.ListingPublished {
			return apierr.Conflict("This listing already has a deal in progress.")
		}
		dealID, err = openDeal(ctx, tx, terms, listing, dealOrigin{
			buyerID: offer.BuyerID, amountCents: offer.AmountCents, offerID: &offer.ID, actorID: &sellerID,
			sellerSignedName: signedName,
		})
		if err != nil {
			return err
		}
		if err := repos.SetOfferStatus(ctx, tx, offer.ID, models.OfferAccepted); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, sellerID, "offer.accepted", "deal", dealID,
			map[string]any{"offerId": offer.ID, "amountCents": offer.AmountCents, "feeBps": terms.feeBps})
	})
	return dealID, err
}

// dealTerms are the platform settings snapshotted onto every new deal.
type dealTerms struct{ feeBps, inspectionDays int }

func loadDealTerms(ctx context.Context, db repos.DBTX) (dealTerms, error) {
	var t dealTerms
	if err := repos.GetSetting(ctx, db, "success_fee_bps", &t.feeBps); err != nil {
		return t, fmt.Errorf("success_fee_bps: %w", err)
	}
	if err := repos.GetSetting(ctx, db, "min_inspection_days", &t.inspectionDays); err != nil {
		return t, fmt.Errorf("min_inspection_days: %w", err)
	}
	return t, nil
}

// dealOrigin is the accepted offer or winning bid a deal comes from.
type dealOrigin struct {
	buyerID          uuid.UUID
	amountCents      int64
	offerID          *uuid.UUID // exactly one of offerID and bidID
	bidID            *uuid.UUID
	actorID          *uuid.UUID // who triggered it; nil for the auction closer
	sellerSignedName string     // set when the seller signs at acceptance; empty for the auction closer
}

// openDeal creates a deal on a locked listing: agreements and a handover
// checklist are generated, open offers are declined and the listing goes
// under offer. Shared by accepted offers and closed auctions.
func openDeal(ctx context.Context, tx pgx.Tx, terms dealTerms, listing repos.ListingForOffer, o dealOrigin) (uuid.UUID, error) {
	items, err := handoverTemplate(ctx, tx, listing.ProductID)
	if err != nil {
		return uuid.Nil, err
	}
	support := 0
	if listing.SupportDays != nil {
		support = *listing.SupportDays
	}
	nonCompete := 0
	if listing.NonCompeteMonths != nil {
		nonCompete = *listing.NonCompeteMonths
	}
	dealID, err := repos.CreateDeal(ctx, tx, repos.NewDeal{
		ListingID: listing.ID, OfferID: o.offerID, BidID: o.bidID, BuyerID: o.buyerID, SellerID: listing.SellerID,
		AmountCents: o.amountCents, AskingPriceCents: listing.AskingPriceCents, Currency: listing.Currency,
		FeeBps: terms.feeBps, InspectionDays: terms.inspectionDays, SupportDays: support,
		NonCompeteMonths: nonCompete, ContractBody: HandoverContract(listing.ProductName, support, nonCompete),
	}, items)
	if errors.Is(err, repos.ErrConflict) {
		return uuid.Nil, apierr.Conflict("This listing already has a deal in progress.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	keep := uuid.Nil
	if o.offerID != nil {
		keep = *o.offerID
	}
	if err := repos.DeclineOtherOffers(ctx, tx, listing.ID, keep); err != nil {
		return uuid.Nil, err
	}
	if err := repos.SetListingStatus(ctx, tx, listing.ID, models.ListingUnderOffer); err != nil {
		return uuid.Nil, err
	}
	if o.sellerSignedName != "" {
		ok, err := repos.SignAgreement(ctx, tx, dealID, models.AgreementNonCompeteSupport, false, o.sellerSignedName)
		if err != nil {
			return uuid.Nil, err
		}
		if !ok {
			return uuid.Nil, fmt.Errorf("handover contract was not signed")
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, o.actorID, models.EventAgreementSigned, map[string]any{
			"agreement": models.AgreementNonCompeteSupport, "role": "seller",
		}); err != nil {
			return uuid.Nil, err
		}
	}
	kind, actor := models.EventDealOpened, o.actorID
	if o.bidID != nil {
		kind, actor = models.EventAuctionWon, &o.buyerID
	}
	return dealID, repos.AddDealEvent(ctx, tx, dealID, actor, kind, map[string]any{"amountCents": o.amountCents})
}

// handoverTemplate builds the transfer checklist from what the seller
// connected and inventoried.
func handoverTemplate(ctx context.Context, tx pgx.Tx, productID uuid.UUID) ([]repos.NewHandoverItem, error) {
	sources, err := repos.ProductSources(ctx, tx, productID)
	if err != nil {
		return nil, err
	}
	services, err := repos.ProductServices(ctx, tx, productID)
	if err != nil {
		return nil, err
	}
	refs := map[string]string{}
	for _, s := range sources {
		refs[s.Kind] = s.ExternalRef
	}

	repoDetail := "Repository transferred to your org, full history"
	if ref, ok := refs["github"]; ok {
		repoDetail = ref + " transferred to your org, full history"
	}
	items := []repos.NewHandoverItem{{Kind: "github_repo", Code: "GH", Title: "GitHub repository", Detail: repoDetail}}
	for _, svc := range services {
		items = append(items, repos.NewHandoverItem{
			Kind: serviceKind(svc.Layer), Code: serviceCode(svc.Service), Title: truncate(svc.Service, 120),
			Detail: truncate(svc.TransfersAs, 200),
		})
	}
	items = append(items,
		repos.NewHandoverItem{Kind: "docs", Code: "DOC", Title: "Brand assets & docs", Detail: "Design files, logo pack, runbook"},
		repos.NewHandoverItem{Kind: "credentials", Code: "KEY", Title: "Credentials & secrets", Detail: "Shared vault; rotate keys after confirming"},
		repos.NewHandoverItem{Kind: "email_list", Code: "CSV", Title: "Customer list & email audience", Detail: "Customer and subscriber export"},
	)
	if ref, ok := refs["domain"]; ok {
		items = append(items, repos.NewHandoverItem{Kind: "domain", Code: "DNS", Title: truncate("Domain: "+ref, 120), Detail: "Registrar transfer"})
	}
	for _, kind := range []string{"stripe", "paddle"} {
		if _, ok := refs[kind]; ok {
			name := sourceName(kind)
			items = append(items, repos.NewHandoverItem{Kind: "payment_processor", Code: strings.ToUpper(kind[:1]),
				Title: name + " account", Detail: "Ownership transfer keeps existing subscriptions"})
		}
	}
	return items, nil
}

func serviceKind(layer string) string {
	switch strings.ToLower(layer) {
	case "app", "hosting", "frontend", "backend":
		return "hosting"
	case "database", "db", "storage":
		return "database"
	case "payments", "billing":
		return "payment_processor"
	case "email":
		return "email_list"
	default:
		return "other"
	}
}

// serviceCode is a 2-letter badge from a service name: "Neon Postgres" → "NP".
func serviceCode(name string) string {
	var code []rune
	for _, word := range strings.Fields(name) {
		for _, r := range word {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				code = append(code, unicode.ToUpper(r))
				break
			}
		}
		if len(code) == 2 {
			break
		}
	}
	if len(code) == 1 {
		for _, r := range []rune(strings.TrimSpace(name))[1:] {
			if unicode.IsLetter(r) {
				code = append(code, unicode.ToUpper(r))
				break
			}
		}
	}
	if len(code) == 0 {
		return "SV"
	}
	return string(code)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
