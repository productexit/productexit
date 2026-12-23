package repos

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// Listing sort orders.
const (
	SortNewest     = "newest"
	SortPriceAsc   = "price_asc"
	SortPriceDesc  = "price_desc"
	SortMRRDesc    = "mrr_desc"
	SortEndingSoon = "ending_soon"
	SortProfitDesc = "profit_desc"
	SortGrowthDesc = "growth_desc"
)

// priceSQL is what a buyer would pay now: the fixed price, or an auction's
// current bid (its starting bid before anyone bids). Filters and sorts use it.
const priceSQL = `(CASE WHEN l.listing_type = 'auction' THEN COALESCE(l.current_bid_cents, l.asking_price_cents) ELSE l.asking_price_cents END)`

// ListingFilter selects published listings. Zero values mean "no filter".
type ListingFilter struct {
	Query         string
	Categories    []string
	BillingModels []string
	AssetTypes    []string
	Stage         string
	ListingType   string
	// MinPriceCents and MaxPriceCents bound the price in the listing's own currency.
	MinPriceCents int64
	MaxPriceCents int64
	// Currency is the viewer's currency. Price bounds given in it are converted per listing currency
	// by the service and arrive here as PriceRanges, which takes precedence over the bounds above.
	Currency        string
	PriceRanges     map[string]PriceBounds
	RevenueVerified bool
	CodeScanPassed  bool
	// SaaS metric filters, in basis points; nil means no filter. Listings that
	// hide their financials behind an NDA never match them.
	MaxChurnBps  *int
	MinNRRBps    *int
	MinGrowthBps *int
	MinMarginBps *int
	TechStack    []string // matches listings using any of these
	IDs          []uuid.UUID
	// EarlyAccess includes listings not yet public. The service sets it from the
	// viewer's membership; it is never read from a request.
	EarlyAccess bool
	Sort        string
	Limit       int
	Offset      int
}

// where builds the shared WHERE clause and its arguments.
func (f ListingFilter) where() (string, []any) {
	conds := []string{"l.status = 'published'"}
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if !f.EarlyAccess {
		conds = append(conds, listingPublicSQL)
	}

	if f.Query != "" {
		p := arg("%" + escapeLike(f.Query) + "%")
		// Confidential fields must not match, or a search would confirm them.
		// Substring matches and (for queries of 4+ characters with no %, _ or \\) typo-tolerant
		// matches share the trigram indexes from migration 068. The fuzzy
		// match covers only name and tagline; the name stays masked.
		fuzzy := ""
		if utf8.RuneCountInString(f.Query) >= 4 && escapeLike(f.Query) == f.Query {
			raw := arg(f.Query)
			fuzzy = fmt.Sprintf(` OR (%[1]s <%% p.name AND NOT %[2]s) OR %[1]s <%% p.tagline`, raw, ndaHidesSQL(models.NDASectionIdentity))
		}
		conds = append(conds, fmt.Sprintf(
			`((p.name ILIKE %[1]s AND NOT %[2]s) OR p.tagline ILIKE %[1]s OR replace(p.category, '_', ' ') ILIKE %[1]s
			  OR (pe_tech_text(p.tech_stack) ILIKE %[1]s AND NOT %[3]s)%[4]s)`,
			p, ndaHidesSQL(models.NDASectionIdentity), ndaHidesSQL(models.NDASectionTech), fuzzy))
	}
	if len(f.IDs) > 0 {
		conds = append(conds, "l.id = ANY("+arg(f.IDs)+")")
	}
	if len(f.Categories) > 0 {
		conds = append(conds, "p.category = ANY("+arg(f.Categories)+")")
	}
	if len(f.BillingModels) > 0 {
		// A channel has no billing model; the column only holds a placeholder.
		conds = append(conds, "p.billing_model = ANY("+arg(f.BillingModels)+") AND "+notChannelSQL)
	}
	if len(f.AssetTypes) > 0 {
		conds = append(conds, "p.asset_type = ANY("+arg(f.AssetTypes)+")")
	}
	if f.Stage != "" {
		conds = append(conds, "p.stage = "+arg(f.Stage))
	}
	if f.ListingType != "" {
		conds = append(conds, "l.listing_type = "+arg(f.ListingType))
	}
	if f.PriceRanges != nil {
		conds = append(conds, priceRangesSQL(f.PriceRanges, arg))
	} else {
		if f.MinPriceCents > 0 {
			conds = append(conds, priceSQL+" >= "+arg(f.MinPriceCents))
		}
		if f.MaxPriceCents > 0 {
			conds = append(conds, priceSQL+" <= "+arg(f.MaxPriceCents))
		}
	}
	if f.RevenueVerified {
		conds = append(conds, verifiedSQL(models.VerificationRevenue))
	}
	if f.CodeScanPassed {
		conds = append(conds, verifiedSQL(models.VerificationCodeScan))
	}
	for _, c := range []struct {
		v      *int
		column string
		op     string
	}{
		{f.MaxChurnBps, "gross_churn_bps", "<="}, {f.MinNRRBps, "nrr_bps", ">="},
		{f.MinGrowthBps, "growth_bps", ">="}, {f.MinMarginBps, "margin_bps", ">="},
	} {
		if c.v != nil {
			// column and op are constants above, never user input.
			conds = append(conds, `EXISTS (SELECT 1 FROM product_metric_summary s WHERE s.product_id = p.id AND s.`+
				c.column+` `+c.op+` `+arg(*c.v)+`) AND `+notChannelSQL+` AND NOT `+ndaHidesSQL(models.NDASectionFinancials))
		}
	}
	if len(f.TechStack) > 0 {
		conds = append(conds, "p.tech_stack && "+arg(f.TechStack)+"::text[] AND NOT "+ndaHidesSQL(models.NDASectionTech))
	}
	return strings.Join(conds, " AND "), args
}

func verifiedSQL(kind string) string {
	// kind is a package constant, never user input.
	passed := `EXISTS (SELECT 1 FROM product_verifications v
	                WHERE v.product_id = p.id AND v.kind = '` + kind + `' AND v.status = 'passed')`
	if kind == models.VerificationRevenue {
		// Staff check a channel's revenue exports by hand; that is never "verified".
		return `(` + notChannelSQL + ` AND ` + passed + `)`
	}
	return passed
}

// summarySortSQL is a derived metric as a sort key. Listings whose financials
// are hidden by an NDA yield NULL, so they sort last, as the MRR sort does.
func summarySortSQL(column string) string {
	return `(SELECT s.` + column + ` FROM product_metric_summary s WHERE s.product_id = p.id AND ` + notChannelSQL + ` AND NOT ` +
		ndaHidesSQL(models.NDASectionFinancials) + `)`
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// priceEURSQL is a listing's price in euros (as a NUMERIC), from the latest
// fx_rates snapshot (quote units per EUR). Euros order the same as dollars, so
// this is the one cross-currency price expression. It is NULL when the
// listing's currency has no rate, which is never guessed.
const priceEURSQL = `(` + priceSQL + `::numeric / CASE WHEN l.currency = 'EUR' THEN 1::numeric
	ELSE (SELECT fr.rate_numeric FROM fx_rates fr WHERE fr.base = 'EUR' AND fr.quote = l.currency) END)`

// priceOrderSQL sorts by converted price; listings with no rate come last in
// either direction, with the id as a stable tiebreaker.
func priceOrderSQL(dir string) string {
	return "(" + priceEURSQL + " IS NULL), " + priceEURSQL + " " + dir + " NULLS LAST, l.id"
}

func orderBy(sort string) string {
	switch sort {
	case SortPriceAsc:
		return priceOrderSQL("ASC")
	case SortPriceDesc:
		return priceOrderSQL("DESC")
	case SortEndingSoon:
		return "(l.listing_type = 'auction') DESC, l.ends_at ASC NULLS LAST, l.published_at DESC, l.id"
	case SortProfitDesc:
		return summarySortSQL("annual_profit_cents") + " DESC NULLS LAST, l.published_at DESC, l.id"
	case SortGrowthDesc:
		return summarySortSQL("growth_bps") + " DESC NULLS LAST, l.published_at DESC, l.id"
	case SortMRRDesc:
		return "m.mrr_cents DESC NULLS LAST, l.published_at DESC, l.id"
	default:
		// Newest first. Within one day, paid plans lead; they never pass a
		// newer day, and featuring doesn't affect the order at all.
		return "date_trunc('day', l.published_at AT TIME ZONE 'UTC') DESC, " + planRankSQL + " DESC, l.published_at DESC, l.id"
	}
}

// SearchPublishedListings returns one page of published listings and the
// total number that match f.
func SearchPublishedListings(ctx context.Context, db DBTX, f ListingFilter) ([]models.ListingSummary, int, error) {
	where, args := f.where()

	var total int
	if err := db.QueryRow(ctx,
		`SELECT count(*) FROM listings l JOIN products p ON p.id = l.product_id WHERE `+where,
		args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []models.ListingSummary{}, 0, nil
	}

	limit := fmt.Sprintf("$%d", len(args)+1)
	offset := fmt.Sprintf("$%d", len(args)+2)
	rows, err := db.Query(ctx, summarySelectSQL()+`
		WHERE `+where+`
		ORDER BY `+orderBy(f.Sort)+`
		LIMIT `+limit+` OFFSET `+offset,
		append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	listings, err := scanListingSummaries(rows)
	return listings, total, err
}

// domainUnverifiedSQL is true for a product that has no verifiable domain and has not
// verified one. It reads only the flag and the verification, never the domain itself.
// A channel has no domain step and no flag, so it is never reported.
const domainUnverifiedSQL = `(p.no_domain_kind IS NOT NULL AND NOT EXISTS (
	SELECT 1 FROM product_verifications dv WHERE dv.product_id = p.id AND dv.kind = 'domain' AND dv.status = 'passed'))`

// summarySelectSQL selects marketplace cards: join it to a WHERE or a further
// JOIN. Names, MRR and the like are masked by scanListingSummaries.
func summarySelectSQL() string {
	return `
		SELECT l.id, p.id, p.name, p.logo_file, p.updated_at, p.tagline, p.category, p.billing_model, p.asset_type, ` + listingChannelSQL + `, p.stage, p.tech_stack,
		       l.listing_type, l.asking_price_cents, l.current_bid_cents, l.bid_count, l.ends_at,
		       COALESCE(l.current_bid_cents >= l.reserve_price_cents, false),
		       l.currency, l.published_at,
		       (EXTRACT(YEAR FROM age(current_date, p.started_on)) * 12
		        + EXTRACT(MONTH FROM age(current_date, p.started_on)))::int,
		       m.mrr_cents, m.paying_customers,
		       COALESCE((SELECT jsonb_agg(jsonb_build_object('label', t.label, 'value', t.value) ORDER BY t.position, t.id)
		                 FROM traction_signals t WHERE t.product_id = p.id), '[]'::jsonb),
		       ` + verifiedSQL(models.VerificationRevenue) + `,
		       ` + verifiedSQL(models.VerificationCodeScan) + `,
		       p.nda_mode, p.nda_hidden, l.status,
		       NOT COALESCE(` + listingPublicSQL + `, true),
		       ` + effectivePlanSQL + `,
		       ` + domainUnverifiedSQL + `
		FROM listings l
		JOIN products p ON p.id = l.product_id
		LEFT JOIN LATERAL (
		    SELECT pm.mrr_cents, pm.paying_customers
		    FROM product_metrics pm
		    WHERE pm.product_id = p.id AND p.stage = 'post_revenue' AND ` + notChannelSQL + ` AND NOT ` + ndaHidesSQL(models.NDASectionFinancials) + `
		    ORDER BY pm.period DESC, (pm.source = 'self_reported'), pm.id DESC
		    LIMIT 1
		) m ON true`
}

// scanListingSummaries reads rows from summarySelectSQL and applies the NDA
// mask, so a hidden name or figure never leaves the repository.
func scanListingSummaries(rows pgx.Rows) ([]models.ListingSummary, error) {
	defer rows.Close()
	listings := []models.ListingSummary{}
	for rows.Next() {
		var s models.ListingSummary
		var currency, logoFile string
		var productUpdated time.Time
		var productID uuid.UUID
		var a models.AuctionSummary
		var nda models.NDASettings
		if err := rows.Scan(&s.ID, &productID, &s.Name, &logoFile, &productUpdated, &s.Tagline, &s.Category, &s.BillingModel, &s.AssetType, &s.Channel, &s.Stage, &s.TechStack,
			&s.ListingType, &s.AskingPriceCents, &a.CurrentBidCents, &a.BidCount, &a.EndsAt, &a.ReserveMet,
			&currency, &s.PublishedAt, &s.AgeMonths,
			&s.MRRCents, &s.PayingCustomers, &s.Traction, &s.RevenueVerified, &s.CodeScanPassed,
			&nda.Mode, &nda.Hidden, &s.Status, &s.EarlyAccess, &s.Plan, &s.DomainUnverified); err != nil {
			return nil, err
		}
		s.Currency = strings.TrimSpace(currency)
		s.LogoURL = models.LogoURL(productID, logoFile, productUpdated)
		if s.ListingType == models.ListingTypeAuction {
			a.StartingBidCents = s.AskingPriceCents
			s.Auction = &a
		}
		if s.TechStack == nil {
			s.TechStack = []string{}
		}
		s.Path = models.ListingPathFor(s.AssetType, s.ID, s.Name, nda.Hides(models.NDASectionIdentity))
		nda.MaskSummary(&s)
		listings = append(listings, s)
	}
	return listings, rows.Err()
}

// ListingMatches reports whether one published listing satisfies a marketplace
// filter. It runs the same WHERE clause as the marketplace query, so saved-search
// alerts and search results can't disagree.
func ListingMatches(ctx context.Context, db DBTX, listingID uuid.UUID, f ListingFilter) (bool, error) {
	where, args := f.where()
	args = append(args, listingID)
	var ok bool
	err := db.QueryRow(ctx, fmt.Sprintf(
		`SELECT EXISTS (SELECT 1 FROM listings l JOIN products p ON p.id = l.product_id WHERE %s AND l.id = $%d)`,
		where, len(args)), args...).Scan(&ok)
	return ok, err
}

// ListingSummariesByID returns the marketplace cards of the given published listings.
func ListingSummariesByID(ctx context.Context, db DBTX, ids []uuid.UUID) ([]models.ListingSummary, error) {
	if len(ids) == 0 {
		return []models.ListingSummary{}, nil
	}
	rows, err := db.Query(ctx, summarySelectSQL()+` WHERE l.id = ANY($1) ORDER BY l.published_at DESC, l.id`, ids)
	if err != nil {
		return nil, err
	}
	return scanListingSummaries(rows)
}

// TopTechStacks returns the technologies used by the most published listings.
func TopTechStacks(ctx context.Context, db DBTX, earlyAccess bool, limit int) ([]models.TechStackCount, error) {
	rows, err := db.Query(ctx, `
		SELECT tech, count(*)::int
		FROM listings l
		JOIN products p ON p.id = l.product_id
		CROSS JOIN LATERAL unnest(p.tech_stack) AS tech
		WHERE l.status = 'published' AND ($2 OR `+listingPublicSQL+`) AND NOT `+ndaHidesSQL(models.NDASectionTech)+`
		GROUP BY tech
		ORDER BY count(*) DESC, lower(tech)
		LIMIT $1`, limit, earlyAccess)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.TechStackCount{}
	for rows.Next() {
		var t models.TechStackCount
		if err := rows.Scan(&t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// PriceBounds limits a price in one currency. A nil bound is unlimited.
type PriceBounds struct {
	Min *int64
	Max *int64
}

// priceRangesSQL matches a listing when its currency has a range and its price is inside it.
// A currency with no range is left out, so a listing that cannot be converted never matches.
func priceRangesSQL(ranges map[string]PriceBounds, arg func(any) string) string {
	currencies := make([]string, 0, len(ranges))
	for c := range ranges {
		currencies = append(currencies, c)
	}
	sort.Strings(currencies)
	parts := make([]string, 0, len(currencies))
	for _, c := range currencies {
		b := ranges[c]
		terms := []string{"l.currency = " + arg(c)}
		if b.Min != nil {
			terms = append(terms, priceSQL+" >= "+arg(*b.Min))
		}
		if b.Max != nil {
			terms = append(terms, priceSQL+" <= "+arg(*b.Max))
		}
		parts = append(parts, "("+strings.Join(terms, " AND ")+")")
	}
	if len(parts) == 0 {
		return "FALSE"
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}
