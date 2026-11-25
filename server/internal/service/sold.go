package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/valuation"
)

// SoldService covers the public record of completed sales (/sold), the
// seller's choice of how a sale is shown, and success stories (epic 29).
type SoldService struct {
	pool  *pgxpool.Pool
	deals *DealService
}

// NewSoldService creates a SoldService.
func NewSoldService(pool *pgxpool.Pool, deals *DealService) *SoldService {
	return &SoldService{pool: pool, deals: deals}
}

const soldListLimit = 100

var errSaleNotFound = apierr.NotFound("Sale not found.")

// Sales lists public sales, newest first. An empty category means all.
func (s *SoldService) Sales(ctx context.Context, category string) ([]models.SoldSale, error) {
	if category != "" && !slices.Contains(models.Categories, category) {
		return nil, apierr.BadRequest("Unknown category.")
	}
	return repos.SoldSales(ctx, s.pool, category, soldListLimit)
}

// Sale returns one public sale. A hidden sale is not found.
func (s *SoldService) Sale(ctx context.Context, dealID uuid.UUID) (models.SoldSale, error) {
	sale, err := repos.SoldSaleByDeal(ctx, s.pool, dealID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && sale.Visibility == models.SaleHidden) {
		return sale, errSaleNotFound
	}
	return sale, err
}

// Aggregates returns every category's public figures, in category order.
// Medians are null until a category has models.SoldMinSample sales.
func (s *SoldService) Aggregates(ctx context.Context) ([]models.SoldCategoryStats, error) {
	rows, err := repos.SoldCategoryAggregates(ctx, s.pool, "")
	if err != nil {
		return nil, err
	}
	byCategory := map[string]models.SoldCategoryStats{}
	for _, r := range rows {
		byCategory[r.Category] = r
	}
	out := make([]models.SoldCategoryStats, 0, len(models.Categories))
	for _, c := range models.Categories {
		st, ok := byCategory[c]
		if !ok {
			st = models.SoldCategoryStats{Category: c, Label: models.CategoryLabel(c)}
		}
		if st.SampleSize < models.SoldMinSample {
			st.MedianMultipleX100, st.MedianDaysToSell = nil, nil
		}
		out = append(out, st)
	}
	return out, nil
}

// soldMarketMultiple is a category's median multiple of annual revenue from
// sold listings. ok is false until the category has models.SoldMinSample sales.
func soldMarketMultiple(ctx context.Context, db repos.DBTX, category string) (float64, bool, error) {
	rows, err := repos.SoldCategoryAggregates(ctx, db, category)
	if err != nil {
		return 0, false, err
	}
	for _, r := range rows {
		if r.Category == category && r.SampleSize >= models.SoldMinSample && r.MedianMultipleX100 != nil {
			return float64(*r.MedianMultipleX100) / 100, true, nil
		}
	}
	return 0, false, nil
}

// CaseStudies lists published success stories, newest first.
func (s *SoldService) CaseStudies(ctx context.Context) ([]models.CaseStudy, error) {
	list, err := repos.PublicCaseStudies(ctx, s.pool, soldListLimit)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if err := s.fillSale(ctx, s.pool, &list[i]); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// CaseStudy returns one published success story. Unpublished, withdrawn or
// hidden stories are not found.
func (s *SoldService) CaseStudy(ctx context.Context, id uuid.UUID) (models.CaseStudy, error) {
	cs, err := repos.PublicCaseStudy(ctx, s.pool, id)
	if errors.Is(err, repos.ErrNotFound) {
		return cs, apierr.NotFound("Story not found.")
	}
	if err != nil {
		return cs, err
	}
	return cs, s.fillSale(ctx, s.pool, &cs)
}

func (s *SoldService) fillSale(ctx context.Context, db repos.DBTX, cs *models.CaseStudy) error {
	sale, err := repos.SoldSaleByDeal(ctx, db, cs.DealID)
	if err != nil {
		return err
	}
	cs.Sale = sale
	return nil
}

// ---- the seller's choices on a completed deal --------------------------------

// SetSaleVisibility lets the seller choose how a completed sale appears on
// /sold. A business whose identity an NDA keeps confidential can't be shown in full.
func (s *SoldService) SetSaleVisibility(ctx context.Context, userID, dealID uuid.UUID, visibility string) (models.Deal, error) {
	if !slices.Contains(models.SaleVisibilities, visibility) {
		return models.Deal{}, apierr.Validation("Choose full, anonymous or hidden.")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, dealID)
		if errors.Is(err, repos.ErrNotFound) {
			return errDealNotFound
		}
		if err != nil {
			return err
		}
		role, ok := partyRole(d, userID)
		if !ok {
			return errDealNotFound
		}
		if role != "seller" {
			return apierr.Forbidden("Only the seller decides how the sale is shown.")
		}
		if d.Status != models.DealCompleted {
			return apierr.Conflict("The sale can be shown once the deal completes.")
		}
		if visibility == models.SaleFull {
			confidential, err := repos.SaleIdentityConfidential(ctx, tx, dealID)
			if err != nil {
				return err
			}
			if confidential {
				return apierr.New(http.StatusConflict, "SALE_IDENTITY_CONFIDENTIAL",
					"An NDA keeps this business's identity confidential, so the sale can only be anonymous or hidden.")
			}
		}
		if err := repos.SetSaleVisibility(ctx, tx, dealID, visibility); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, userID, "deal.sale_visibility", "deal", dealID, map[string]any{"visibility": visibility})
	})
	if err != nil {
		return models.Deal{}, err
	}
	return s.deals.Get(ctx, userID, dealID)
}

// SetCaseStudyConsent records the caller's consent to a success story about a
// completed deal. Withdrawing it takes the story off the public site.
func (s *SoldService) SetCaseStudyConsent(ctx context.Context, userID, dealID uuid.UUID, consent bool) (models.Deal, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, dealID)
		if errors.Is(err, repos.ErrNotFound) {
			return errDealNotFound
		}
		if err != nil {
			return err
		}
		role, ok := partyRole(d, userID)
		if !ok {
			return errDealNotFound
		}
		if d.Status != models.DealCompleted {
			return apierr.Conflict("A success story can be agreed once the deal completes.")
		}
		if err := repos.SetCaseStudyConsent(ctx, tx, dealID, role, consent); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, userID, "deal.case_study_consent", "deal", dealID, map[string]any{"consent": consent, "role": role})
	})
	if err != nil {
		return models.Deal{}, err
	}
	return s.deals.Get(ctx, userID, dealID)
}

// ---- staff: success stories --------------------------------------------------

// CaseStudyInput is what staff enter for a success story.
type CaseStudyInput struct {
	DealID   uuid.UUID
	Headline string
	Summary  string
	Quotes   []models.CaseStudyQuote
}

// AdminCaseStudies lists every success story, drafts and withdrawn ones included.
func (s *SoldService) AdminCaseStudies(ctx context.Context) ([]models.CaseStudy, error) {
	list, err := repos.AllCaseStudies(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if err := s.fillSale(ctx, s.pool, &list[i]); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// CreateCaseStudy drafts a success story. Both parties must have consented.
// The timeline and multiple are copied from the deal now, so they stay fixed.
func (s *SoldService) CreateCaseStudy(ctx context.Context, actorID uuid.UUID, in CaseStudyInput) (models.CaseStudy, error) {
	if err := validateCaseStudy(in); err != nil {
		return models.CaseStudy{}, err
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, in.DealID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Deal not found.")
		}
		if err != nil {
			return err
		}
		if d.Status != models.DealCompleted {
			return apierr.Conflict("Only a completed deal can have a success story.")
		}
		if d.SellerConsentAt == nil || d.BuyerConsentAt == nil {
			return apierr.Conflict("Both parties must consent before a success story is written.")
		}
		timeline, err := repos.DealTimeline(ctx, tx, in.DealID)
		if err != nil {
			return err
		}
		sale, err := repos.SoldSaleByDeal(ctx, tx, in.DealID)
		if err != nil {
			return err
		}
		id, err = repos.InsertCaseStudy(ctx, tx, in.DealID, actorID, in.Headline, in.Summary, in.Quotes, timeline, sale.MultipleX100)
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Conflict("This deal already has a success story.")
		}
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "case_study.create", "deal", in.DealID, map[string]any{"caseStudy": id})
	})
	if err != nil {
		return models.CaseStudy{}, err
	}
	return s.adminCaseStudy(ctx, id)
}

// SetCaseStudyPublished publishes or unpublishes a story. Publishing needs
// both parties to still consent and the sale to be visible.
func (s *SoldService) SetCaseStudyPublished(ctx context.Context, actorID, id uuid.UUID, publish bool) (models.CaseStudy, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		cs, err := repos.CaseStudyByID(ctx, tx, id)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Story not found.")
		}
		if err != nil {
			return err
		}
		if publish {
			if !cs.SellerConsent || !cs.BuyerConsent {
				return apierr.Conflict("Both parties must consent before a success story is published.")
			}
			if err := s.fillSale(ctx, tx, &cs); err != nil {
				return err
			}
			if cs.Sale.Visibility == models.SaleHidden {
				return apierr.Conflict("The seller hid this sale, so its story can't be published.")
			}
		}
		if err := repos.SetCaseStudyPublished(ctx, tx, id, publish); err != nil {
			return err
		}
		action := "case_study.unpublish"
		if publish {
			action = "case_study.publish"
		}
		return repos.AddAudit(ctx, tx, actorID, action, "case_study", id, nil)
	})
	if err != nil {
		return models.CaseStudy{}, err
	}
	return s.adminCaseStudy(ctx, id)
}

func (s *SoldService) adminCaseStudy(ctx context.Context, id uuid.UUID) (models.CaseStudy, error) {
	cs, err := repos.CaseStudyByID(ctx, s.pool, id)
	if err != nil {
		return cs, err
	}
	return cs, s.fillSale(ctx, s.pool, &cs)
}

func validateCaseStudy(in CaseStudyInput) error {
	in.Headline = strings.TrimSpace(in.Headline)
	if in.Headline == "" || len([]rune(in.Headline)) > 120 {
		return apierr.Validation("The headline needs 1 to 120 characters.")
	}
	if len([]rune(in.Summary)) > 4000 {
		return apierr.Validation("The summary is over 4,000 characters.")
	}
	if len(in.Quotes) > 3 {
		return apierr.Validation("A story can have at most three quotes.")
	}
	for _, q := range in.Quotes {
		if strings.TrimSpace(q.Text) == "" || len([]rune(q.Text)) > 500 {
			return apierr.Validation("Each quote needs text of up to 500 characters.")
		}
		if strings.TrimSpace(q.Author) == "" || len([]rune(q.Author)) > 80 || len([]rune(q.Role)) > 80 {
			return apierr.Validation("Each quote needs an author of up to 80 characters.")
		}
	}
	return nil
}

// coefficientsFor is the valuation model's coefficients for one category. Once
// the category has enough sold listings, its median sold multiple replaces the
// built-in base multiple (epic 29.1). A base multiple the platform owner set in
// platform_settings.valuation_model still wins, since that was a deliberate choice.
func (s *ValuationService) coefficientsFor(ctx context.Context, category string) valuation.Coefficients {
	base := s.coefficients(ctx)
	if category == "" || s.categoryOverridden(ctx, category) {
		return base
	}
	m, ok, err := soldMarketMultiple(ctx, s.pool, category)
	if err != nil {
		slog.WarnContext(ctx, "valuation: sold multiples unavailable", "category", category, "err", err)
		return base
	}
	if !ok {
		return base
	}
	overlay := make(map[string]float64, len(base.CategoryBase)+1)
	for k, v := range base.CategoryBase {
		overlay[k] = v
	}
	overlay[category] = m
	base.CategoryBase = overlay
	return base
}

// categoryOverridden reports whether platform_settings sets this category's base multiple.
func (s *ValuationService) categoryOverridden(ctx context.Context, category string) bool {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'valuation_model'`).Scan(&raw); err != nil {
		return false
	}
	var overlay struct {
		CategoryBase map[string]float64 `json:"categoryBase"`
	}
	if err := json.Unmarshal(raw, &overlay); err != nil {
		return false
	}
	_, set := overlay.CategoryBase[category]
	return set
}
