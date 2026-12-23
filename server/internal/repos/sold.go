package repos

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// ---- sale visibility and consent -----------------------------------------

// SetSaleVisibility records how a completed sale is shown. The first answer
// is stamped so the seller is asked only once.
func SetSaleVisibility(ctx context.Context, db DBTX, dealID uuid.UUID, visibility string) error {
	_, err := db.Exec(ctx, `
		UPDATE deals SET sale_visibility = $2,
		       sale_visibility_answered_at = COALESCE(sale_visibility_answered_at, now()),
		       updated_at = now()
		 WHERE id = $1`, dealID, visibility)
	return err
}

// SetCaseStudyConsent records one party's consent to a success story, or
// withdraws it (nil timestamp). role is "seller" or "buyer".
func SetCaseStudyConsent(ctx context.Context, db DBTX, dealID uuid.UUID, role string, consent bool) error {
	col := "case_study_buyer_consent_at"
	if role == "seller" {
		col = "case_study_seller_consent_at"
	}
	var at *time.Time
	if consent {
		now := time.Now()
		at = &now
	}
	// col is one of two constants above, never user input.
	_, err := db.Exec(ctx, `UPDATE deals SET `+col+` = $2, updated_at = now() WHERE id = $1`, dealID, at)
	return err
}

// SnapshotSaleMRR freezes the listing's current MRR on the deal, using the
// same rule as the listing page: the newest month, connector rows first.
// Without any metrics the column stays null and the sale has no multiple.
func SnapshotSaleMRR(ctx context.Context, db DBTX, dealID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE deals d SET sale_mrr_cents = latest.mrr_cents
		  FROM listings l,
		       LATERAL (
		         SELECT mrr_cents FROM (
		           SELECT DISTINCT ON (period) period, mrr_cents
		             FROM product_metrics WHERE product_id = l.product_id
		            ORDER BY period DESC, (source = 'self_reported'), id DESC
		         ) m ORDER BY period DESC LIMIT 1
		       ) latest
		 WHERE l.id = d.listing_id AND d.id = $1`, dealID)
	return err
}

// SaleIdentityConfidential reports whether the listing behind a deal keeps its
// identity confidential under an NDA. Such a sale can't name the business.
func SaleIdentityConfidential(ctx context.Context, db DBTX, dealID uuid.UUID) (bool, error) {
	var hidden bool
	err := db.QueryRow(ctx, `
		SELECT `+ndaHidesSQL(models.NDASectionIdentity)+`
		  FROM deals d JOIN listings l ON l.id = d.listing_id JOIN products p ON p.id = l.product_id
		 WHERE d.id = $1`, dealID).Scan(&hidden)
	return hidden, translate(err)
}

// ---- public sales --------------------------------------------------------

// soldSelectSQL returns one row per sale. The name is returned only for a
// full sale whose identity the NDA does not hide.
const soldSelectSQL = `
	SELECT d.id, d.sale_visibility,
	       CASE WHEN d.sale_visibility = 'full' AND NOT %s THEN p.name END,
	       d.amount_cents, d.currency, p.asset_type, p.category, p.billing_model, d.sale_mrr_cents,
	       FLOOR(EXTRACT(EPOCH FROM (d.completed_at - l.published_at)) / 86400)::int,
	       d.completed_at,
	       ARRAY(SELECT DISTINCT v.kind FROM product_verifications v
	              WHERE v.product_id = p.id AND v.status = 'passed' ORDER BY v.kind)
	  FROM deals d
	  JOIN listings l ON l.id = d.listing_id
	  JOIN products p ON p.id = l.product_id`

func soldSelect() string {
	return fmt.Sprintf(soldSelectSQL, ndaHidesSQL(models.NDASectionIdentity))
}

func scanSoldSale(row interface{ Scan(...any) error }) (models.SoldSale, error) {
	var s models.SoldSale
	var vis string
	var name *string
	var amount int64
	var mrr *int64
	var days *int
	var completed time.Time
	var badges []string
	err := row.Scan(&s.ID, &vis, &name, &amount, &s.Currency, &s.AssetType, &s.Category, &s.BusinessModel, &mrr,
		&days, &completed, &badges)
	if err != nil {
		return s, translate(err)
	}
	s.Currency = trimCurrency(s.Currency)
	s.Name = name
	s.Visibility = vis
	if vis == models.SaleFull && name == nil {
		s.Visibility = models.SaleAnonymous // identity is confidential under an NDA
	}
	if s.Visibility == models.SaleFull {
		price := amount
		s.PriceCents = &price
	}
	s.CategoryLabel = models.CategoryLabel(s.Category)
	s.MRRBand = models.MRRBand(mrr, s.Currency)
	s.PriceBand = models.PriceBand(amount, s.Currency)
	s.MultipleX100 = models.MultipleX100(amount, mrr)
	s.DaysToSell = days
	s.CompletedOn = completed
	s.Badges = badges
	if s.Badges == nil {
		s.Badges = []string{}
	}
	if s.AssetType == models.AssetSocialChannel {
		// No MRR, multiple or billing model: those columns are about software.
		s.BusinessModel = models.AssetNoun(s.AssetType)
		s.MRRBand, s.MultipleX100 = models.MRRBandNotShown, nil
		s.Badges = slices.DeleteFunc(s.Badges, func(b string) bool { return b == models.VerificationRevenue })
	}
	return s, nil
}

// soldWhere restricts to completed sales that are not hidden.
const soldWhere = ` WHERE d.status = 'completed' AND d.completed_at IS NOT NULL AND d.sale_visibility <> 'hidden'`

// SoldSales lists public sales, newest first. An empty category means all.
func SoldSales(ctx context.Context, db DBTX, category string, limit int) ([]models.SoldSale, error) {
	rows, err := db.Query(ctx, soldSelect()+soldWhere+
		` AND ($1 = '' OR p.category = $1) ORDER BY d.completed_at DESC, d.id LIMIT $2`, category, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.SoldSale{}
	for rows.Next() {
		s, err := scanSoldSale(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SoldSaleByDeal returns one completed sale, including a hidden one. The
// caller decides what to show.
func SoldSaleByDeal(ctx context.Context, db DBTX, dealID uuid.UUID) (models.SoldSale, error) {
	return scanSoldSale(db.QueryRow(ctx, soldSelect()+
		` WHERE d.id = $1 AND d.status = 'completed' AND d.completed_at IS NOT NULL`, dealID))
}

// SoldCategoryAggregates returns each category's public sample size and
// medians, or just one category when category is not empty. Medians ignore
// sales with no revenue or no recorded time to sell. The caller hides medians
// below models.SoldMinSample. Channels sell on other terms, so they are not
// counted: these figures feed the valuation of software.
func SoldCategoryAggregates(ctx context.Context, db DBTX, category string) ([]models.SoldCategoryStats, error) {
	rows, err := db.Query(ctx, `
		WITH s AS (
		  SELECT p.category,
		         d.amount_cents::float8 / NULLIF(d.sale_mrr_cents * 12, 0) AS mult,
		         FLOOR(EXTRACT(EPOCH FROM (d.completed_at - l.published_at)) / 86400)::float8 AS days
		    FROM deals d
		    JOIN listings l ON l.id = d.listing_id
		    JOIN products p ON p.id = l.product_id
		   WHERE d.status = 'completed' AND d.completed_at IS NOT NULL AND d.sale_visibility <> 'hidden'
		     AND ($1 = '' OR p.category = $1) AND `+notChannelSQL+`
		)
		SELECT category, count(*)::int,
		       ROUND(percentile_cont(0.5) WITHIN GROUP (ORDER BY mult) * 100)::int,
		       ROUND(percentile_cont(0.5) WITHIN GROUP (ORDER BY days))::int
		  FROM s GROUP BY category`, category)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.SoldCategoryStats{}
	for rows.Next() {
		var c models.SoldCategoryStats
		if err := rows.Scan(&c.Category, &c.SampleSize, &c.MedianMultipleX100, &c.MedianDaysToSell); err != nil {
			return nil, err
		}
		c.Label = models.CategoryLabel(c.Category)
		out = append(out, c)
	}
	return out, rows.Err()
}

// PublicSaleIDs lists visible sale ids for the sitemap, newest first.
func PublicSaleIDs(ctx context.Context, db DBTX, limit int) ([]SitemapSale, error) {
	rows, err := db.Query(ctx, `
		SELECT d.id, d.completed_at FROM deals d
		 WHERE d.status = 'completed' AND d.completed_at IS NOT NULL AND d.sale_visibility <> 'hidden'
		 ORDER BY d.completed_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SitemapSale
	for rows.Next() {
		var s SitemapSale
		if err := rows.Scan(&s.ID, &s.CompletedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SitemapSale is a sold listing the sitemap announces.
type SitemapSale struct {
	ID          uuid.UUID
	CompletedAt time.Time
}

// ---- case studies --------------------------------------------------------

// DealTimeline returns the milestones a success story shows, in order.
func DealTimeline(ctx context.Context, db DBTX, dealID uuid.UUID) ([]models.CaseStudyEvent, error) {
	rows, err := db.Query(ctx, `
		SELECT kind, created_at FROM deal_events
		 WHERE deal_id = $1 AND kind = ANY($2)
		 ORDER BY created_at, id`, dealID, models.CaseStudyEventKinds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.CaseStudyEvent{}
	for rows.Next() {
		var kind string
		var at time.Time
		if err := rows.Scan(&kind, &at); err != nil {
			return nil, err
		}
		out = append(out, models.CaseStudyEvent{At: at, Label: models.CaseStudyEventLabel(kind)})
	}
	return out, rows.Err()
}

// InsertCaseStudy stores a draft success story. quotes and timeline are
// marshalled here so the repo owns the JSON shape.
func InsertCaseStudy(ctx context.Context, db DBTX, dealID, createdBy uuid.UUID, headline, summary string,
	quotes []models.CaseStudyQuote, timeline []models.CaseStudyEvent, multipleX100 *int) (uuid.UUID, error) {
	q, err := json.Marshal(quotes)
	if err != nil {
		return uuid.Nil, err
	}
	t, err := json.Marshal(timeline)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = db.QueryRow(ctx, `
		INSERT INTO case_studies (deal_id, headline, summary, quotes, timeline, multiple_x100, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		dealID, headline, summary, q, t, multipleX100, createdBy).Scan(&id)
	return id, translate(err)
}

// SetCaseStudyPublished publishes or unpublishes a story.
func SetCaseStudyPublished(ctx context.Context, db DBTX, id uuid.UUID, publish bool) error {
	tag, err := db.Exec(ctx, `
		UPDATE case_studies SET published_at = CASE WHEN $2 THEN COALESCE(published_at, now()) END,
		       updated_at = now()
		 WHERE id = $1`, id, publish)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const caseStudySelect = `
	SELECT cs.id, cs.deal_id, d.number, cs.headline, cs.summary, cs.quotes, cs.timeline,
	       cs.multiple_x100, cs.published_at,
	       d.case_study_seller_consent_at IS NOT NULL, d.case_study_buyer_consent_at IS NOT NULL
	  FROM case_studies cs
	  JOIN deals d ON d.id = cs.deal_id`

func scanCaseStudy(row interface{ Scan(...any) error }) (models.CaseStudy, error) {
	var cs models.CaseStudy
	var number int64
	var quotes, timeline []byte
	err := row.Scan(&cs.ID, &cs.DealID, &number, &cs.Headline, &cs.Summary, &quotes, &timeline,
		&cs.MultipleX100, &cs.PublishedAt, &cs.SellerConsent, &cs.BuyerConsent)
	if err != nil {
		return cs, translate(err)
	}
	cs.DealRef = DealReference(number)
	if err := json.Unmarshal(quotes, &cs.Quotes); err != nil {
		return cs, err
	}
	if err := json.Unmarshal(timeline, &cs.Timeline); err != nil {
		return cs, err
	}
	if cs.Quotes == nil {
		cs.Quotes = []models.CaseStudyQuote{}
	}
	if cs.Timeline == nil {
		cs.Timeline = []models.CaseStudyEvent{}
	}
	return cs, nil
}

// publicCaseStudyWhere is true for a story anyone may read: published, both
// parties still consent, and the sale is not hidden.
const publicCaseStudyWhere = ` WHERE cs.published_at IS NOT NULL
	AND d.case_study_seller_consent_at IS NOT NULL AND d.case_study_buyer_consent_at IS NOT NULL
	AND d.sale_visibility <> 'hidden' AND d.status = 'completed'`

// PublicCaseStudies lists published stories, newest first.
func PublicCaseStudies(ctx context.Context, db DBTX, limit int) ([]models.CaseStudy, error) {
	rows, err := db.Query(ctx, caseStudySelect+publicCaseStudyWhere+` ORDER BY cs.published_at DESC, cs.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.CaseStudy{}
	for rows.Next() {
		cs, err := scanCaseStudy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cs)
	}
	return out, rows.Err()
}

// PublicCaseStudy returns one published story.
func PublicCaseStudy(ctx context.Context, db DBTX, id uuid.UUID) (models.CaseStudy, error) {
	return scanCaseStudy(db.QueryRow(ctx, caseStudySelect+publicCaseStudyWhere+` AND cs.id = $1`, id))
}

// CaseStudyByID returns a story whatever its state, for staff.
func CaseStudyByID(ctx context.Context, db DBTX, id uuid.UUID) (models.CaseStudy, error) {
	return scanCaseStudy(db.QueryRow(ctx, caseStudySelect+` WHERE cs.id = $1`, id))
}

// AllCaseStudies lists every story for staff, newest first.
func AllCaseStudies(ctx context.Context, db DBTX) ([]models.CaseStudy, error) {
	rows, err := db.Query(ctx, caseStudySelect+` ORDER BY cs.created_at DESC, cs.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.CaseStudy{}
	for rows.Next() {
		cs, err := scanCaseStudy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cs)
	}
	return out, rows.Err()
}
