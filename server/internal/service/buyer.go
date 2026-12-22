package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/weblinks"
)

const (
	maxBuyerAbout      = 2000
	maxCompanyName     = 120
	maxAcquisitions    = 1000
	proofMaintainBatch = 50
)

// BuyerService owns buyer profiles and proof of funds.
type BuyerService struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

// NewBuyerService creates a BuyerService.
func NewBuyerService(pool *pgxpool.Pool, logger *slog.Logger) *BuyerService {
	if logger == nil {
		logger = slog.Default()
	}
	return &BuyerService{pool: pool, logger: logger}
}

// BuyerProfileInput is the form on /account/buyer-profile.
type BuyerProfileInput struct {
	BuyerType         string   `json:"buyerType"`
	CompanyName       string   `json:"companyName"`
	About             string   `json:"about"`
	BudgetMinCents    *int64   `json:"budgetMinCents"`
	BudgetMaxCents    *int64   `json:"budgetMaxCents"`
	Currency          string   `json:"currency"`
	Categories        []string `json:"categories"`
	BusinessModels    []string `json:"businessModels"`
	MinMRRCents       *int64   `json:"minMrrCents"`
	MaxMRRCents       *int64   `json:"maxMrrCents"`
	AcquisitionsCount *int     `json:"acquisitionsCount"`
	LinkedInURL       string   `json:"linkedinUrl"`
	WebsiteURL        string   `json:"websiteUrl"`
	// OpenToInvitations omitted keeps the current choice.
	OpenToInvitations *bool `json:"openToInvitations"`
}

// Get returns the owner's buyer profile. A buyer who has not saved one gets an empty profile.
func (s *BuyerService) Get(ctx context.Context, userID uuid.UUID) (models.BuyerProfile, error) {
	p, err := repos.GetBuyerProfile(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		p = models.BuyerProfile{Currency: "USD", OpenToInvitations: true}
		p.Finish()
	} else if err != nil {
		return models.BuyerProfile{}, err
	}
	if err := s.attachOwnerExtras(ctx, userID, &p); err != nil {
		return models.BuyerProfile{}, err
	}
	return p, nil
}

func (s *BuyerService) attachOwnerExtras(ctx context.Context, userID uuid.UUID, p *models.BuyerProfile) error {
	n, err := repos.BuyerOfferCount(ctx, s.pool, userID)
	if err != nil {
		return err
	}
	proof, err := repos.ProofState(ctx, s.pool, userID)
	if err != nil {
		return err
	}
	p.OfferCount = n
	p.Proof = proof
	return nil
}

// Save validates and stores the owner's buyer profile.
func (s *BuyerService) Save(ctx context.Context, userID uuid.UUID, in BuyerProfileInput) (models.BuyerProfile, error) {
	row, err := cleanBuyerProfile(in)
	if err != nil {
		return models.BuyerProfile{}, err
	}
	stored, err := repos.GetBuyerProfile(ctx, s.pool, userID)
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return models.BuyerProfile{}, err
	}
	if err := requireCleanText(changedText(stored.CompanyName, &row.CompanyName), changedText(stored.About, &row.About)); err != nil {
		return models.BuyerProfile{}, err
	}
	if err := repos.UpsertBuyerProfile(ctx, s.pool, userID, row); err != nil {
		return models.BuyerProfile{}, err
	}
	return s.Get(ctx, userID)
}

func cleanBuyerProfile(in BuyerProfileInput) (repos.BuyerProfileRow, error) {
	var row repos.BuyerProfileRow
	if !models.Valid(in.BuyerType, models.BuyerTypes) {
		return row, apierr.Validation("Choose whether you buy as an individual, a company, a fund, or a search fund.")
	}
	row.BuyerType = in.BuyerType
	row.OpenToInvitations = in.OpenToInvitations
	row.CompanyName = strings.TrimSpace(in.CompanyName)
	if utf8.RuneCountInString(row.CompanyName) > maxCompanyName {
		return row, apierr.Validation("Company name can be up to 120 characters.")
	}
	row.About = strings.TrimSpace(in.About)
	if utf8.RuneCountInString(row.About) > maxBuyerAbout {
		return row, apierr.Validation("About can be up to 2,000 characters.")
	}
	if err := checkMoneyPair("Budget", in.BudgetMinCents, in.BudgetMaxCents); err != nil {
		return row, err
	}
	if err := checkMoneyPair("MRR", in.MinMRRCents, in.MaxMRRCents); err != nil {
		return row, err
	}
	row.BudgetMinCents, row.BudgetMaxCents = in.BudgetMinCents, in.BudgetMaxCents
	row.MinMRRCents, row.MaxMRRCents = in.MinMRRCents, in.MaxMRRCents
	row.Currency = "USD"
	if c := strings.ToUpper(strings.TrimSpace(in.Currency)); c != "" && c != "USD" {
		return row, apierr.Validation("Budgets are in US dollars.")
	}
	cats, err := uniqueAllowed("category", in.Categories, models.Categories)
	if err != nil {
		return row, err
	}
	modelsList, err := uniqueAllowed("business model", in.BusinessModels, models.BillingModels)
	if err != nil {
		return row, err
	}
	row.Categories, row.BusinessModels = cats, modelsList
	if in.AcquisitionsCount != nil {
		if *in.AcquisitionsCount < 0 || *in.AcquisitionsCount > maxAcquisitions {
			return row, apierr.Validation("Acquisitions must be between 0 and 1,000.")
		}
		row.AcquisitionsCount = in.AcquisitionsCount
	}
	linkedin, err := optionalURL(in.LinkedInURL, []string{"linkedin.com"})
	if err != nil {
		return row, apierr.Validation("Use a LinkedIn link, like https://www.linkedin.com/in/yourname.")
	}
	website, err := optionalURL(in.WebsiteURL, nil)
	if err != nil {
		return row, apierr.Validation("Website needs a valid web address, like https://example.com.")
	}
	row.LinkedInURL, row.WebsiteURL = linkedin, website
	return row, nil
}

func checkMoneyPair(label string, minC, maxC *int64) error {
	for _, c := range []*int64{minC, maxC} {
		if c != nil && (*c < 0 || *c > MaxPriceCents) {
			return apierr.Validation(label + " must be between $0 and $100,000,000.")
		}
	}
	if minC != nil && maxC != nil && *minC > *maxC {
		return apierr.Validation(label + " minimum can't be higher than the maximum.")
	}
	return nil
}

func uniqueAllowed(label string, in, allowed []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		if !models.Valid(v, allowed) {
			return nil, apierr.Validation("Unknown " + label + ".")
		}
		seen[v] = true
		out = append(out, v)
	}
	return out, nil
}

// optionalURL normalizes a web address. hosts, when set, restricts the domain.
func optionalURL(raw string, hosts []string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, ok := weblinks.Normalize(raw)
	if !ok {
		return "", errors.New("invalid url")
	}
	if len(hosts) > 0 {
		host := strings.ToLower(u.Hostname())
		match := false
		for _, h := range hosts {
			if host == h || strings.HasSuffix(host, "."+h) {
				match = true
				break
			}
		}
		if !match {
			return "", errors.New("wrong host")
		}
	}
	return u.String(), nil
}

// Public attaches a buyer section to a public profile when one exists.
func AttachPublicBuyer(ctx context.Context, db repos.DBTX, profile *models.PublicProfile) error {
	buyer, err := repos.PublicBuyer(ctx, db, profile.ID)
	if err != nil {
		return err
	}
	profile.Buyer = buyer
	return nil
}

// UploadProof stores a bank or brokerage statement for admin review.
func (s *BuyerService) UploadProof(ctx context.Context, userID uuid.UUID, filename string, data []byte) (models.BuyerProfile, error) {
	if len(data) == 0 || len(data) > models.MaxProofDocumentBytes {
		return models.BuyerProfile{}, apierr.Validation("Upload a PDF or image under 10 MB.")
	}
	ct, _, _ := strings.Cut(http.DetectContentType(data), ";")
	switch ct {
	case "application/pdf", "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return models.BuyerProfile{}, apierr.Validation("Upload a PDF, JPEG, PNG, GIF, or WebP.")
	}
	name := cleanFilename(filename)
	if name == "" {
		name = "statement"
	}
	if _, err := repos.SaveProofDocument(ctx, s.pool, userID, name, ct, data); err != nil {
		return models.BuyerProfile{}, err
	}
	if err := repos.AddAudit(ctx, s.pool, userID, "proof.uploaded", "user", userID, map[string]any{"contentType": ct}); err != nil {
		return models.BuyerProfile{}, err
	}
	return s.Get(ctx, userID)
}

// ListProofs is the admin review queue. status filters to one status; empty lists all.
func (s *BuyerService) ListProofs(ctx context.Context, status string) ([]models.AdminProof, error) {
	if status != "" && !models.Valid(status, []string{models.ProofPending, models.ProofVerified, models.ProofRejected, models.ProofExpired}) {
		return nil, apierr.Validation("Unknown status.")
	}
	return repos.AdminProofs(ctx, s.pool, status)
}

// ProofDocument returns a statement to an admin.
func (s *BuyerService) ProofDocument(ctx context.Context, id uuid.UUID) (repos.ProofDocument, error) {
	doc, err := repos.AdminProofDocument(ctx, s.pool, id)
	if errors.Is(err, repos.ErrNotFound) {
		return doc, apierr.NotFound("That statement is no longer available.")
	}
	return doc, err
}

// ReviewProof approves a statement at a tier or rejects it with a reason.
func (s *BuyerService) ReviewProof(ctx context.Context, adminID, id uuid.UUID, decision, tier, reason string) (models.AdminProof, error) {
	reason = strings.TrimSpace(reason)
	switch decision {
	case models.ProofVerified:
		if !models.Valid(tier, models.ProofTiers) {
			return models.AdminProof{}, apierr.Validation("Choose the tier the statement supports.")
		}
	case models.ProofRejected:
		if reason == "" || utf8.RuneCountInString(reason) > 500 {
			return models.AdminProof{}, apierr.Validation("Give a reason, up to 500 characters.")
		}
	default:
		return models.AdminProof{}, apierr.Validation("Verify the statement or reject it.")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		p, err := repos.LockProof(ctx, tx, id)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Proof of funds not found.")
		}
		if err != nil {
			return err
		}
		if p.Status != models.ProofPending {
			return apierr.Conflict("This statement has already been reviewed.")
		}
		if decision == models.ProofVerified {
			if err := repos.VerifyProof(ctx, tx, id, adminID, tier, time.Now().Add(models.ProofVerifiedFor)); err != nil {
				return err
			}
		} else if err := repos.RejectProof(ctx, tx, id, adminID, reason); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, adminID, "proof.reviewed", "proof_of_funds", id, map[string]any{
			"decision": decision, "tier": tier,
		})
	})
	if err != nil {
		return models.AdminProof{}, err
	}
	list, err := repos.AdminProofs(ctx, s.pool, "")
	if err != nil {
		return models.AdminProof{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	return models.AdminProof{}, apierr.NotFound("Proof of funds not found.")
}

// Maintain sends the 7-day warning, expires old tiers, and deletes reviewed statements.
func (s *BuyerService) Maintain(ctx context.Context) error {
	if err := s.notifyExpiring(ctx); err != nil {
		return err
	}
	if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := repos.ExpireProofs(ctx, tx, proofMaintainBatch)
		return err
	}); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := repos.PurgeReviewedDocuments(ctx, tx, proofMaintainBatch)
		return err
	})
}

func (s *BuyerService) notifyExpiring(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		due, err := repos.ClaimExpiryNotices(ctx, tx, proofMaintainBatch)
		if err != nil {
			return err
		}
		for _, n := range due {
			label := models.TierLabel(n.Tier)
			date := n.ExpiresAt.UTC().Format("January 2, 2006")
			if err := enqueue(ctx, tx, notice{
				userID: n.UserID,
				key:    emailtpl.ProofOfFundsExpiring,
				dedupe: n.ID.String(),
				path:   "/account/buyer-profile",
				title:  "Your proof of funds expires soon",
				body:   "Your " + label + " verification expires on " + date + ".",
				data:   map[string]string{"Tier": label, "Date": date},
			}); err != nil {
				return err
			}
			if err := repos.MarkExpiryNoticed(ctx, tx, n.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// RunMaintainer repeats Maintain until ctx is cancelled.
func (s *BuyerService) RunMaintainer(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("proof_of_funds_maintainer", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "proof of funds maintenance", func() {
				if err := s.Maintain(ctx); err != nil && !errors.Is(err, context.Canceled) {
					metrics.Fail(ctx, err)
					s.logger.Error("proof of funds maintenance failed", "err", err)
				}
			})
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// enforceBuyerRequirements refuses an offer, bid, or NDA when the listing asks
// for a verified identity or proof of funds the buyer does not have. Proof tiers
// are in US dollars; with no exchange rate only the highest one covers the price.
func enforceBuyerRequirements(ctx context.Context, db repos.DBTX, buyerID uuid.UUID, price amount, identity, proof bool) error {
	if !identity && !proof {
		return nil
	}
	var missing []string
	if identity {
		kyc, err := repos.GetUserKYC(ctx, db, buyerID)
		if err != nil {
			return err
		}
		if kyc != models.KYCVerified {
			missing = append(missing, models.MissingIdentity)
		}
	}
	if proof {
		tier, err := repos.VerifiedTier(ctx, db, buyerID)
		if err != nil {
			return err
		}
		usd, err := repos.ProofPriceCents(ctx, db, price.cents, price.currency)
		if err != nil {
			return err
		}
		if !models.TierCovers(tier, usd) {
			missing = append(missing, models.MissingProofOfFunds)
		}
	}
	if len(missing) > 0 {
		return apierr.BuyerRequirements(missing)
	}
	return nil
}

// DefaultIdentityRequiredAmountCents is the USD amount (10,000.00) at or above
// which a buyer must have a verified identity to bid, offer or accept.
const DefaultIdentityRequiredAmountCents int64 = 1_000_000

// identityRequiredAmount reads platform_settings.identity_required_amount_cents
// (USD cents, 0 turns the gate off). A missing or negative value uses the default.
func identityRequiredAmount(ctx context.Context, db repos.DBTX) (int64, error) {
	var v int64
	err := repos.GetSetting(ctx, db, "identity_required_amount_cents", &v)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && v < 0) {
		return DefaultIdentityRequiredAmountCents, nil
	}
	return v, err
}

// requireIdentityForAmount refuses a buyer commitment (bid, offer, accepting a
// counter, raising the price in a letter of intent, signing a deal) of amountCents in currency at or above the threshold unless the
// buyer's identity is verified (403 IDENTITY_REQUIRED). The amount is compared
// in USD; with no exchange rate it fails closed and asks for identity. Call it
// before anything is written.
func requireIdentityForAmount(ctx context.Context, db repos.DBTX, buyerID uuid.UUID, amountCents int64, currency string) error {
	threshold, err := identityRequiredAmount(ctx, db)
	if err != nil || threshold == 0 {
		return err
	}
	if above, err := reachesUSD(ctx, db, moneyIn(amountCents, currency), threshold); err != nil || !above {
		return err
	}
	kyc, err := repos.GetUserKYC(ctx, db, buyerID)
	if err != nil {
		return err
	}
	if kyc != models.KYCVerified {
		return apierr.New(http.StatusForbidden, "IDENTITY_REQUIRED",
			"Verify your identity to bid, make an offer or sign a deal of "+formatUSD(threshold)+" or more.")
	}
	return nil
}
