package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

var (
	errListingNotFound = apierr.NotFound("Listing not found.")
	errOfferNotFound   = apierr.NotFound("Offer not found.")
)

// OfferService handles offers and turns an accepted offer into a deal.
type OfferService struct {
	pool *pgxpool.Pool
	// blockPlaceholders refuses signatures on documents with template blanks.
	blockPlaceholders bool
}

// NewOfferService creates an OfferService.
func NewOfferService(pool *pgxpool.Pool) *OfferService { return &OfferService{pool: pool} }

// MakeOfferInput is a buyer's offer.
type MakeOfferInput struct {
	AmountCents int64  `json:"amountCents"`
	Message     string `json:"message"`
	// Currency, when given, must be the listing's. Empty means the listing currency.
	Currency string `json:"currency"`
	// SaleType is asset or share. Empty means asset.
	SaleType string `json:"saleType"`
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
	if err := requireCleanText(message); err != nil {
		return models.OfferRef{}, err
	}

	if err := requireVerifiedEmail(ctx, s.pool, buyerID); err != nil {
		return models.OfferRef{}, err
	}
	var ref models.OfferRef
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, err := repos.LockListing(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && models.ListingHidden(listing.Status)) {
			return errListingNotFound
		}
		if err != nil {
			return err
		}
		// Refused here rather than only when the seller accepts, so a seller is
		// never asked to accept an offer that can't become a deal.
		if err := screenParty(ctx, tx, s.pool, buyerID, partyScreen{
			stage: stageOffer, entityType: "listing", entityID: listingID, actor: &buyerID,
		}); err != nil {
			return err
		}
		if listing.SellerID == buyerID {
			return apierr.Forbidden("You can't make an offer on your own listing.")
		}
		if err := requireNotBlocked(ctx, tx, buyerID, listing.SellerID); err != nil {
			return err
		}
		if listing.ListingType == models.ListingTypeAuction {
			return apierr.Conflict("This listing is an auction. Place a bid instead.")
		}
		if err := checkOfferCurrency(listing.Currency, in.Currency); err != nil {
			return err
		}
		if listing.Status != models.ListingPublished {
			return apierr.Conflict("This listing isn't accepting offers right now.")
		}
		saleType, err := parseSaleType(in.SaleType, listing.SaleTypes)
		if err != nil {
			return err
		}
		if err := enforceBuyerRequirements(ctx, tx, buyerID, moneyIn(listing.AskingPriceCents, listing.Currency), listing.RequireVerifiedIdentity, listing.RequireProofOfFunds); err != nil {
			return err
		}
		if err := requireIdentityForAmount(ctx, tx, buyerID, in.AmountCents, listing.Currency); err != nil {
			return err
		}
		expires, err := offerExpiry(ctx, tx, nil)
		if err != nil {
			return err
		}
		id, err := repos.CreateOffer(ctx, tx, repos.NewOffer{
			ListingID: listingID, BuyerID: buyerID, ProposedBy: "buyer", AmountCents: in.AmountCents,
			Currency: listing.Currency, Message: message, ExpiresAt: expires, SaleType: saleType,
		})
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Conflict("You already have an open offer on this listing. Withdraw it to make a new one.")
		}
		if err != nil {
			return err
		}
		ref = models.OfferRef{ID: id, AmountCents: in.AmountCents, CreatedAt: time.Now(), ProposedBy: "buyer", Awaiting: "seller", Message: message, ExpiresAt: &expires, Round: 1}
		// A linked second account is allowed through and flagged. See notePossibleShill.
		if err := notePossibleShill(ctx, tx, "offer.possible_shill", "offer", listingID, listing.SellerID, buyerID,
			map[string]any{"offerId": id}); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, buyerID, "offer.created", "offer", id,
			map[string]any{"listingId": listingID, "amountCents": in.AmountCents}); err != nil {
			return err
		}
		return notifyOffer(ctx, tx, offerEvent{
			key: emailtpl.OfferReceived, offerID: id, listingID: listingID, buyerID: buyerID, sellerID: listing.SellerID,
			amount: moneyIn(in.AmountCents, listing.Currency), message: message,
		})
	})
	return ref, err
}

// MyOffers lists the buyer's offers.
func (s *OfferService) MyOffers(ctx context.Context, buyerID uuid.UUID) ([]models.Offer, error) {
	return repos.OffersByBuyer(ctx, s.pool, buyerID)
}

// ReceivedOffers lists offers on the seller's listings, open ones first.
func (s *OfferService) ReceivedOffers(ctx context.Context, sellerID uuid.UUID) ([]models.ReceivedOffer, error) {
	offers, err := repos.OffersForSeller(ctx, s.pool, sellerID)
	if err != nil || len(offers) == 0 {
		return offers, err
	}
	ids := make([]uuid.UUID, len(offers))
	for i := range offers {
		ids[i] = offers[i].BuyerID
	}
	cards, err := repos.BuyerSummaries(ctx, s.pool, ids)
	if err != nil {
		return nil, err
	}
	for i := range offers {
		offers[i].Buyer = cards[offers[i].BuyerID]
	}
	return offers, nil
}

// Withdraw cancels the buyer's own pending offer.
func (s *OfferService) Withdraw(ctx context.Context, buyerID, offerID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, offer, err := lockListingAndOffer(ctx, tx, offerID)
		if err != nil {
			return err
		}
		if offer.BuyerID != buyerID {
			return errOfferNotFound
		}
		if offer.Status != models.OfferPending {
			return apierr.Conflict("Only open offers can be withdrawn.")
		}
		if err := repos.SetOfferStatus(ctx, tx, offerID, models.OfferWithdrawn); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, buyerID, "offer.withdrawn", "offer", offerID, nil); err != nil {
			return err
		}
		return notifyOffer(ctx, tx, offerEvent{
			key: emailtpl.OfferWithdrawn, offerID: offerID, listingID: offer.ListingID, buyerID: buyerID,
			sellerID: listing.SellerID, amount: moneyIn(offer.AmountCents, offer.Currency),
		})
	})
}

// Decline rejects the pending offer in a thread, which ends the negotiation.
// The seller declines a buyer's offer; the buyer declines a seller's counter.
func (s *OfferService) Decline(ctx context.Context, actorID, offerID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, offer, role, err := lockParty(ctx, tx, actorID, offerID)
		if err != nil {
			return err
		}
		if err := repos.SetOfferStatus(ctx, tx, offerID, models.OfferDeclined); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "offer.declined", "offer", offerID, map[string]any{"by": role}); err != nil {
			return err
		}
		if role == "buyer" {
			return notifyCounter(ctx, tx, counterEvent{
				key: emailtpl.CounterDeclined, offerID: offerID, listingID: listing.ID, buyerID: offer.BuyerID,
				sellerID: listing.SellerID, to: "seller", amount: moneyIn(offer.AmountCents, offer.Currency),
			})
		}
		return notifyOffer(ctx, tx, offerEvent{
			key: emailtpl.OfferDeclined, offerID: offerID, listingID: listing.ID, buyerID: offer.BuyerID,
			sellerID: actorID, amount: moneyIn(offer.AmountCents, offer.Currency),
		})
	})
}

// AcceptOfferInput is the seller's signature on the handover contract. A
// buyer accepting a seller's counter-offer sends none: the seller signs in the
// deal room, as they do for an auction.
type AcceptOfferInput struct {
	Signing
}

// Accept accepts the pending offer in a thread and opens a deal on its terms.
// The seller accepting a buyer's offer signs the non-compete and post-sale
// support contract; a buyer accepting a counter-offer doesn't, and the seller
// signs in the deal room. The listing goes under offer and every other open
// offer is declined.
func (s *OfferService) Accept(ctx context.Context, actorID, offerID uuid.UUID, in AcceptOfferInput) (uuid.UUID, error) {
	if err := requireVerifiedEmail(ctx, s.pool, actorID); err != nil {
		return uuid.Nil, err
	}
	terms, err := loadDealTerms(ctx, s.pool)
	if err != nil {
		return uuid.Nil, err
	}
	var dealID uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, offer, role, err := lockParty(ctx, tx, actorID, offerID)
		if err != nil {
			return err
		}
		if err := requireStepUp(ctx, tx, actorID, moneyIn(offer.AmountCents, offer.Currency)); err != nil {
			return err
		}
		var sellerSigning *Signing
		loi := terms.usesLOI(listing, offer.AmountCents)
		if role == "seller" {
			// A share sale always opens a letter of intent, so nothing is signed yet.
			if !loi && saleTypeOf(offer.SaleType) != models.SaleShare {
				if err := in.checkConsent(); err != nil {
					return err
				}
				if in.SignedName, err = signatureName(in.SignedName); err != nil {
					return err
				}
				sellerSigning = &in.Signing
			}
			if listing.Status != models.ListingPublished {
				return apierr.Conflict("This listing already has a deal in progress.")
			}
		} else {
			if !negotiable(listing) {
				return apierr.Conflict("This listing already has a deal in progress.")
			}
			if err := requireIdentityForAmount(ctx, tx, actorID, offer.AmountCents, offer.Currency); err != nil {
				return err
			}
		}
		dealID, err = openDeal(ctx, tx, terms, listing, dealOrigin{
			buyerID: offer.BuyerID, amountCents: offer.AmountCents, offerID: &offer.ID, actorID: &actorID,
			sellerSigning: sellerSigning, blockPlaceholders: s.blockPlaceholders, inspectionDays: offer.InspectionDays, supportDays: offer.SupportDays,
			saleType: offer.SaleType, auditPool: s.pool,
		})
		if err != nil {
			return err
		}
		if err := repos.SetOfferStatus(ctx, tx, offer.ID, models.OfferAccepted); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "offer.accepted", "deal", dealID,
			map[string]any{"offerId": offer.ID, "amountCents": offer.AmountCents, "feeBps": terms.forListing(listing).feeBps, "by": role}); err != nil {
			return err
		}
		if role == "buyer" {
			key := emailtpl.CounterAccepted
			if loi {
				key = emailtpl.LOIOpened
			}
			return notifyCounter(ctx, tx, counterEvent{
				key: key, offerID: offer.ID, listingID: listing.ID, buyerID: offer.BuyerID,
				sellerID: listing.SellerID, to: "seller", amount: moneyIn(offer.AmountCents, offer.Currency), dealID: dealID,
			})
		}
		key := emailtpl.OfferAccepted
		if loi {
			key = emailtpl.LOIOpened
		}
		return notifyOffer(ctx, tx, offerEvent{
			key: key, offerID: offer.ID, listingID: listing.ID, buyerID: offer.BuyerID,
			sellerID: actorID, amount: moneyIn(offer.AmountCents, offer.Currency), dealID: dealID,
		})
	})
	return dealID, err
}

// dealTerms are the platform settings snapshotted onto every new deal.
type dealTerms struct {
	feeBps, inspectionDays int
	loiThresholdCents      int64    // US cents
	rates                  fx.Rates // to compare other currencies with it
}

func loadDealTerms(ctx context.Context, db repos.DBTX) (dealTerms, error) {
	var t dealTerms
	if err := repos.GetSetting(ctx, db, "success_fee_bps", &t.feeBps); err != nil {
		return t, fmt.Errorf("success_fee_bps: %w", err)
	}
	if err := repos.GetSetting(ctx, db, "min_inspection_days", &t.inspectionDays); err != nil {
		return t, fmt.Errorf("min_inspection_days: %w", err)
	}
	if err := repos.GetSetting(ctx, db, "loi_threshold_cents", &t.loiThresholdCents); err != nil {
		return t, fmt.Errorf("loi_threshold_cents: %w", err)
	}
	var err error
	if t.rates, err = repos.LoadFXRates(ctx, db); err != nil {
		return t, fmt.Errorf("exchange rates: %w", err)
	}
	return t, nil
}

// forListing applies the listing plan's success fee, so it is fixed on each deal,
// and the inspection period for what is sold.
func (t dealTerms) forListing(l repos.ListingForOffer) dealTerms {
	if l.PlanFeeBps != nil {
		t.feeBps = *l.PlanFeeBps
	}
	t.inspectionDays = inspectionDaysFor(l.AssetType, t.inspectionDays)
	return t
}

// channelInspectionDays is the shortest inspection period for a social channel:
// YouTube makes a new owner wait 7 days before they can become primary owner.
const channelInspectionDays = 14

// inspectionDaysFor is the inspection period a deal gets unless the parties
// negotiate a longer one, from the platform's minimum (min_inspection_days).
func inspectionDaysFor(assetType string, platformMin int) int {
	if isChannel(assetType) {
		return max(platformMin, channelInspectionDays)
	}
	return platformMin
}

// defaultInspectionDays is inspectionDaysFor with the platform's current minimum.
func defaultInspectionDays(ctx context.Context, db repos.DBTX, assetType string) (int, error) {
	var days int
	if err := repos.GetSetting(ctx, db, "min_inspection_days", &days); err != nil {
		return 0, fmt.Errorf("min_inspection_days: %w", err)
	}
	return inspectionDaysFor(assetType, days), nil
}

// dealOrigin is the accepted offer or winning bid a deal comes from.
type dealOrigin struct {
	buyerID     uuid.UUID
	amountCents int64
	offerID     *uuid.UUID // exactly one of offerID and bidID
	bidID       *uuid.UUID
	actorID     *uuid.UUID // who triggered it; nil for the auction closer
	// sellerSigning is set when the seller signs at acceptance (name already
	// normalised); nil for the auction closer and a buyer accepting a counter.
	sellerSigning     *Signing
	blockPlaceholders bool
	// Terms a counter-offer negotiated; nil keeps the platform's and the listing's.
	inspectionDays, supportDays *int
	// saleType is asset or share. Empty (a bid names none) means
	// saleTypeWithoutOffer: an asset sale unless the listing accepts only shares.
	saleType string
	// auditPool records a sanctions refusal outside this deal transaction,
	// which rolls back when the deal is refused.
	auditPool *pgxpool.Pool
}

// openDeal creates a deal on a locked listing: agreements and a handover
// checklist are generated, open offers are declined and the listing goes
// under offer. Shared by accepted offers and closed auctions. A letter of
// intent pauses the other offers instead of declining them.
func openDeal(ctx context.Context, tx pgx.Tx, terms dealTerms, listing repos.ListingForOffer, o dealOrigin) (uuid.UUID, error) {
	if err := screenDealParties(ctx, tx, o.auditPool, stageDealOpen, listing.ID, o.buyerID, listing.SellerID, o.actorID); err != nil {
		return uuid.Nil, err
	}
	terms = terms.forListing(listing)
	if o.saleType == "" {
		o.saleType = saleTypeWithoutOffer(listing.SaleTypes)
	}
	items, err := handoverTemplate(ctx, tx, listing.ProductID, listing.AssetType)
	if err != nil {
		return uuid.Nil, err
	}
	support := 0
	if listing.SupportDays != nil {
		support = *listing.SupportDays
	}
	if o.supportDays != nil {
		support = *o.supportDays
	}
	if o.inspectionDays != nil {
		terms.inspectionDays = *o.inspectionDays
	}
	nonCompete := 0
	if listing.NonCompeteMonths != nil {
		nonCompete = *listing.NonCompeteMonths
	}
	// A share sale always starts on a letter of intent (epic 28.1).
	usesLOI := terms.usesLOI(listing, o.amountCents) || o.saleType == models.SaleShare
	if o.saleType == models.SaleShare {
		items = append(items, shareHandoverItems()...)
	}
	inclusions, err := repos.ListingInclusions(ctx, tx, listing.ID)
	if err != nil {
		return uuid.Nil, err
	}
	dealID, err := repos.CreateDeal(ctx, tx, repos.NewDeal{
		ListingID: listing.ID, OfferID: o.offerID, BidID: o.bidID, BuyerID: o.buyerID, SellerID: listing.SellerID,
		AmountCents: o.amountCents, AskingPriceCents: listing.AskingPriceCents, Currency: listing.Currency,
		FeeBps: terms.feeBps, InspectionDays: terms.inspectionDays, SupportDays: support,
		NonCompeteMonths: nonCompete,
		UsesLOI:          usesLOI, LOIAssets: strings.Join(inclusions, "\n"),
		DDDays: defaultDDDays, ExclusivityDays: defaultDDDays,
		TargetClose: time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 45), LOISupportDays: support,
		SaleType: saleTypeOf(o.saleType),
	}, items)
	if errors.Is(err, repos.ErrConflict) {
		return uuid.Nil, apierr.Conflict("This listing already has a deal in progress.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := writeAgreements(ctx, tx, dealID, false); err != nil {
		return uuid.Nil, err
	}
	keep := uuid.Nil
	if o.offerID != nil {
		keep = *o.offerID
	}
	if !usesLOI {
		declined, err := repos.DeclineOtherOffers(ctx, tx, listing.ID, keep)
		if err != nil {
			return uuid.Nil, err
		}
		for _, declinedOffer := range declined {
			if err := notifyOffer(ctx, tx, offerEvent{
				key: emailtpl.OfferDeclined, offerID: declinedOffer.ID, listingID: listing.ID, buyerID: declinedOffer.BuyerID,
				sellerID: listing.SellerID, amount: moneyIn(declinedOffer.AmountCents, declinedOffer.Currency),
			}); err != nil {
				return uuid.Nil, err
			}
		}
	}
	if err := repos.SetListingStatus(ctx, tx, listing.ID, models.ListingUnderOffer); err != nil {
		return uuid.Nil, err
	}
	// A running boost pauses while the listing is under offer (32.B7).
	if err := boostsFollowListing(ctx, tx, listing.ID, models.ListingUnderOffer); err != nil {
		return uuid.Nil, err
	}
	if err := notifyWatchers(ctx, tx, listing.ID, WatchUnderOffer, "", "under_offer:"+dealID.String()); err != nil {
		return uuid.Nil, err
	}
	if o.sellerSigning != nil && !usesLOI {
		if err := signAtAcceptance(ctx, tx, dealID, listing.SellerID, *o.sellerSigning, o.blockPlaceholders); err != nil {
			return uuid.Nil, err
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

// signAtAcceptance is the seller signing the non-compete and support contract
// as a deal opens.
func signAtAcceptance(ctx context.Context, tx pgx.Tx, dealID, sellerID uuid.UUID, signing Signing, blockPlaceholders bool) error {
	kind := models.AgreementNonCompeteSupport
	ok, err := repos.SignAgreement(ctx, tx, dealID, kind, false, signing.SignedName)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("handover contract was not signed")
	}
	agreements, err := repos.Agreements(ctx, tx, dealID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(agreements, func(a models.Agreement) bool { return a.Kind == kind })
	if i < 0 {
		return fmt.Errorf("handover contract is missing")
	}
	return recordSignature(ctx, tx, blockPlaceholders, sellerID, signing.SignedName, signing, signedDocument{
		subject: models.SignatureDealAgreement, dealID: &dealID, agreementKind: kind, role: "seller", text: agreements[i].Body,
		// The seller's own handover terms, and a support term fixed on the offer
		// (or bid) they accept: a counter-offer is a new row.
		termsFixed: true,
	})
}

// handoverTemplate builds the transfer checklist from what is sold and what the
// seller connected and inventoried. A share sale adds shareHandoverItems.
func handoverTemplate(ctx context.Context, tx pgx.Tx, productID uuid.UUID, assetType string) ([]repos.NewHandoverItem, error) {
	if isChannel(assetType) {
		onBrandAccount, err := repos.ChannelOnBrandAccount(ctx, tx, productID)
		if err != nil {
			return nil, err
		}
		return channelHandoverItems(onBrandAccount), nil
	}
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

	var items []repos.NewHandoverItem
	repo, connected := refs["github"]
	// A company may own no code; everything else is expected to have a repository.
	if connected || assetType != models.AssetCompany {
		if !connected {
			repo = "Repository"
		}
		items = append(items, repos.NewHandoverItem{Kind: "github_repo", Code: "GH", Title: "GitHub repository",
			Detail: repo + " transferred to your org, full history"})
	}
	switch assetType {
	case models.AssetMobileApp:
		// One item for both stores, so an app on only one of them has nothing to skip.
		items = append(items, repos.NewHandoverItem{Kind: "other", Code: "APP", Title: "App Store and Google Play app transfer",
			Detail: "On each store the app is on: moved to your developer account with its bundle ID or package name, reviews, signing keys and push keys"})
	case models.AssetBrowserExtension:
		items = append(items, repos.NewHandoverItem{Kind: "other", Code: "EXT", Title: "Extension store listing transfer",
			Detail: "Chrome Web Store, and any other store it is on: moved to your publisher account with its extension ID, users, reviews and signing key"})
	}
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
	for _, p := range processorHandover {
		if _, ok := refs[p.source]; ok {
			items = append(items, repos.NewHandoverItem{Kind: "payment_processor", Code: p.code,
				Title: sourceName(p.source) + " account", Detail: p.detail})
		}
	}
	return items, nil
}

// channelHandoverItems are the steps that move a YouTube channel, in the order
// they have to happen. The purchase agreement's Channel terms describe the same steps.
func channelHandoverItems(onBrandAccount bool) []repos.NewHandoverItem {
	var items []repos.NewHandoverItem
	if !onBrandAccount {
		items = append(items, repos.NewHandoverItem{Kind: "social", Code: "BA", Title: "Channel moved to a Brand Account",
			Detail: "A channel can change owner only through a Brand Account. The seller moves it in YouTube's advanced settings, before inviting the buyer"})
	}
	return append(items,
		repos.NewHandoverItem{Kind: "social", Code: "ADD", Title: "Buyer added to the Brand Account",
			Detail: "Invited as an owner. Accept the invitation straight away: YouTube's 7-day wait starts then"},
		repos.NewHandoverItem{Kind: "social", Code: "OWN", Title: "Primary ownership transferred to the buyer",
			Detail: "YouTube makes a new owner wait 7 days before they can become primary owner. Confirm only once you are the primary owner"},
		repos.NewHandoverItem{Kind: "social", Code: "OUT", Title: "Seller and other managers removed",
			Detail: "Nobody but you and people you chose has access to the Brand Account or YouTube Studio"},
		repos.NewHandoverItem{Kind: "social", Code: "ADS", Title: "Buyer's own AdSense linked",
			Detail: "AdSense accounts don't transfer: link your own in YouTube Studio, so later earnings reach you. If the channel isn't monetized there is nothing to link; just confirm"},
		repos.NewHandoverItem{Kind: "docs", Code: "FILE", Title: "Channel content files",
			Detail: "Video source and project files, thumbnails, channel art, logos and other brand assets"},
		repos.NewHandoverItem{Kind: "other", Code: "ACC", Title: "Linked accounts and email",
			Detail: "Other social profiles, website and email address that go with the channel, as far as the listing includes them"},
	)
}

// processorHandover is the checklist entry for each payment processor a seller
// can connect (every revenue connector needs one: TestHandoverListsEveryProcessor).
// Lemon Squeezy and Dodo Payments are merchants of record that hold the
// subscriptions themselves, so the parties check with them how the account moves.
var processorHandover = []struct{ source, code, detail string }{
	{"stripe", "S", "Ownership transfer keeps existing subscriptions"},
	{"paddle", "P", "Ownership transfer keeps existing subscriptions"},
	{"lemon_squeezy", "LS", "Ask Lemon Squeezy support to move the store to the buyer; check that subscriptions carry over"},
	{"dodo_payments", "DP", "Ask Dodo Payments support to move the business to the buyer; check that subscriptions carry over"},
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

// offerEvent is something that happened to an offer.
type offerEvent struct {
	key                string
	offerID, listingID uuid.UUID
	buyerID, sellerID  uuid.UUID
	amount             amount
	message            string
	dealID             uuid.UUID // set when the offer became a deal
}

// notifyOffer tells the other side of an offer what happened: the seller about
// a new or withdrawn offer, the buyer about a decision.
func notifyOffer(ctx context.Context, tx repos.DBTX, e offerEvent) error {
	buyer, err := repos.GetUserByID(ctx, tx, e.buyerID)
	if err != nil {
		return err
	}
	seller, err := repos.GetUserByID(ctx, tx, e.sellerID)
	if err != nil {
		return err
	}
	amount := e.amount.String()
	n := notice{key: e.key, dedupe: e.offerID.String()}
	data := map[string]string{"Amount": amount}
	switch e.key {
	case emailtpl.OfferReceived, emailtpl.OfferWithdrawn:
		n.userID, n.path = e.sellerID, "/studio/offers"
		data["Buyer"] = buyer.DisplayName
		if e.key == emailtpl.OfferReceived {
			n.title = buyer.DisplayName + " offered " + amount
			n.body = plainPreview(e.message, 140)
			data["Message"] = e.message
			if e.message == "" {
				data["Message"] = "No message."
			}
		} else {
			n.title = buyer.DisplayName + " withdrew an offer of " + amount
		}
	case emailtpl.OfferAccepted, emailtpl.LOIOpened:
		n.userID, n.path = e.buyerID, dealPath(e.dealID)
		n.title = seller.DisplayName + " accepted your offer of " + amount
		n.body = "Review and sign the agreements to continue."
		data["Seller"] = seller.DisplayName
		if e.key == emailtpl.LOIOpened {
			n.body = "Review and sign the letter of intent to start due diligence."
			data["Next"] = "Review and sign the letter of intent."
		}
	case emailtpl.OfferDeclined:
		n.userID, n.path = e.buyerID, listingPath(e.listingID)
		n.title = "Your offer of " + amount + " was declined"
	default:
		return fmt.Errorf("notifyOffer: unexpected template %q", e.key)
	}
	// The listing's name as its recipient may see it: a seller always sees their own.
	name, err := shownName(ctx, tx, e.listingID, n.userID)
	if err != nil {
		return err
	}
	data["Listing"] = name
	n.data = data
	if n.body == "" {
		n.body = name
	}
	return enqueue(ctx, tx, n)
}

// saleTypeOf returns asset when no sale type was given.
func saleTypeOf(t string) string {
	if t == "" {
		return models.SaleAsset
	}
	return t
}

// saleTypeWithoutOffer is the sale type of a deal whose buyer didn't choose one
// (a winning or high bid): an asset sale, unless the seller accepts only shares,
// as a company listing does by default.
func saleTypeWithoutOffer(accepted []string) string {
	if len(accepted) > 0 && !slices.Contains(accepted, models.SaleAsset) {
		return models.SaleShare
	}
	return models.SaleAsset
}

// parseSaleType checks the buyer's sale type against the ones the seller accepts.
func parseSaleType(requested string, accepted []string) (string, error) {
	t := saleTypeOf(requested)
	if t != models.SaleAsset && t != models.SaleShare {
		return "", apierr.Validation("Choose an asset sale or a share sale.")
	}
	for _, a := range accepted {
		if a == t {
			return t, nil
		}
	}
	return "", apierr.Conflict("This seller doesn't accept a " + t + " sale.")
}

// shareHandoverItems are the checklist entries a share sale adds (epic 28.1).
func shareHandoverItems() []repos.NewHandoverItem {
	return []repos.NewHandoverItem{
		{Kind: "share_transfer", Code: "SH1", Title: "Share transfer instrument", Detail: "Signed transfer of the shares to the buyer."},
		{Kind: "register_update", Code: "SH2", Title: "Share register updated", Detail: "The company's register of members shows the buyer."},
		{Kind: "director_resignations", Code: "SH3", Title: "Director resignations", Detail: "Resignations of directors who are leaving, signed and filed."},
	}
}
