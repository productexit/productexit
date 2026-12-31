package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// CodePlanPaymentRequired is returned when publishing with a plan not yet paid for.
const CodePlanPaymentRequired = "PLAN_PAYMENT_REQUIRED"

const (
	// featuredSlots is how many featured listings are shown at once.
	featuredSlots = 6
	// featuredRotation is how long one selection stays before the next.
	featuredRotation = 5 * time.Minute
	// featuredEndingNotice is how long before the end the seller is told.
	featuredEndingNotice = 48 * time.Hour
	taskReviewCall       = "review_call"
)

// planConfig is one entry of platform_settings.listing_plans. The price lives
// in the billing catalog under ProductKey.
type planConfig struct {
	ProductKey   string `json:"productKey"`
	FeeBps       *int   `json:"feeBps"`
	HomepageDays int    `json:"homepageDays"`
}

type listingPlans map[string]planConfig

// loadPlans reads the paid plans. A missing or unreadable setting leaves only
// the free basic plan, so publishing never breaks on a bad edit.
func loadPlans(ctx context.Context, db repos.DBTX) (listingPlans, error) {
	var raw json.RawMessage
	if err := repos.GetSetting(ctx, db, "listing_plans", &raw); errors.Is(err, repos.ErrNotFound) {
		return listingPlans{}, nil
	} else if err != nil {
		return nil, err
	}
	var all listingPlans
	if err := json.Unmarshal(raw, &all); err != nil {
		slog.ErrorContext(ctx, "platform_settings.listing_plans is not valid; only the basic plan is offered", "err", err)
		return listingPlans{}, nil
	}
	out := listingPlans{}
	for _, plan := range models.PaidPlans {
		c, ok := all[plan]
		if !ok || c.ProductKey == "" {
			continue
		}
		if c.FeeBps != nil && (*c.FeeBps < 0 || *c.FeeBps > 10000) {
			slog.ErrorContext(ctx, "platform_settings.listing_plans has an invalid feeBps; ignoring it", "plan", plan)
			c.FeeBps = nil
		}
		c.HomepageDays = min(max(c.HomepageDays, 0), 365)
		out[plan] = c
	}
	return out, nil
}

// planFor is the plan a catalog entry buys, or "".
func (p listingPlans) planFor(product models.BillingProduct) string {
	for _, plan := range models.PaidPlans {
		if c, ok := p[plan]; ok && (product.Key == c.ProductKey || product.Grants() == c.ProductKey) {
			return plan
		}
	}
	return ""
}

// checkPromotionProduct keeps catalog entries for plans and featuring sellable
// as what they are.
func checkPromotionProduct(ctx context.Context, db repos.DBTX, p models.BillingProduct) error {
	plans, err := loadPlans(ctx, db)
	if err != nil {
		return err
	}
	oneTimeListing := p.Kind == models.BillingKindOneTime && p.Subject() == models.SubjectListing
	switch {
	case plans.planFor(p) != "" && (!oneTimeListing || p.DurationDays() != 0):
		return apierr.Validation("A listing plan is a one-time purchase for a listing, with no duration.")
	case p.IsFeatured() && (!oneTimeListing || p.DurationDays() <= 0):
		return apierr.Validation("A featured placement is a one-time purchase for a listing, with duration_days.")
	}
	return checkBoostProduct(p)
}

// choosePlan settles the plan of a draft being published and returns it. A
// plan already on the listing is never downgraded. An empty plan takes the best
// one paid for; a named paid plan fails without its entitlement.
func choosePlan(ctx context.Context, tx pgx.Tx, ownerID, productID, listingID uuid.UUID, plan string) (string, error) {
	state, err := repos.GetListingPlan(ctx, tx, listingID)
	if err != nil {
		return "", err
	}
	higher := func(p string) bool { return models.PlanRank(p) > models.PlanRank(state.Plan) }
	var candidates []string
	if plan == "" {
		candidates = slices.DeleteFunc(slices.Clone(models.PaidPlans), func(p string) bool { return !higher(p) })
	} else if higher(plan) {
		candidates = []string{plan}
	}
	if len(candidates) > 0 {
		plans, err := loadPlans(ctx, tx)
		if err != nil {
			return "", err
		}
		for _, c := range candidates {
			cfg, ok := plans[c]
			if !ok {
				continue
			}
			ent, err := repos.UnusedPlanEntitlement(ctx, tx, ownerID, productID, cfg.ProductKey)
			if errors.Is(err, repos.ErrNotFound) {
				continue
			}
			if err != nil {
				return "", err
			}
			return c, applyPlan(ctx, tx, listingID, c, ent, cfg)
		}
	}
	if plan != "" && higher(plan) {
		return "", apierr.New(http.StatusConflict, CodePlanPaymentRequired,
			"Pay for the "+models.PlanName(plan)+" plan to publish with it.")
	}
	return state.Plan, nil
}

func applyPlan(ctx context.Context, tx pgx.Tx, listingID uuid.UUID, plan string, entitlementID uuid.UUID, cfg planConfig) error {
	if err := repos.SetListingPlan(ctx, tx, listingID, plan, entitlementID, cfg.FeeBps, cfg.HomepageDays); err != nil {
		return err
	}
	if plan != models.PlanPremium {
		return nil
	}
	return repos.InsertStaffTask(ctx, tx, taskReviewCall, listingID)
}

// scheduleFeatured sets when a new featured placement runs: after any already
// bought, and not while the listing is still in early access, so no paid day is
// wasted.
func scheduleFeatured(ctx context.Context, tx repos.DBTX, e *models.Entitlement, product models.BillingProduct, now time.Time) error {
	days := product.DurationDays()
	if e.SubjectType != models.SubjectListing || !product.IsFeatured() || days <= 0 {
		return nil
	}
	// The product lock keeps two payments from taking the same days.
	if _, _, err := repos.LockProductOwner(ctx, tx, e.SubjectID); errors.Is(err, repos.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	start, err := repos.FeaturedStart(ctx, tx, e.SubjectID, now)
	if err != nil {
		return err
	}
	end := start.AddDate(0, 0, days)
	e.StartsAt, e.EndsAt = start, &end
	return nil
}

// listingPlanGranted acts on a new plan entitlement, in the transaction that
// created it. A draft whose seller went to Checkout for this plan is
// published; a listing already live or in review is upgraded. Otherwise the
// entitlement waits for the seller to publish.
func listingPlanGranted(ctx context.Context, tx pgx.Tx, e models.Entitlement, entitlementID uuid.UUID, product models.BillingProduct) error {
	if e.SubjectType != models.SubjectListing {
		return nil
	}
	plans, err := loadPlans(ctx, tx)
	if err != nil {
		return err
	}
	plan := plans.planFor(product)
	if plan == "" {
		return nil
	}
	owner, name, err := repos.LockProductOwner(ctx, tx, e.SubjectID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != e.UserID) {
		return nil
	}
	if err != nil {
		return err
	}
	listing, err := repos.CurrentListing(ctx, tx, e.SubjectID, true)
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	switch listing.Status {
	case models.ListingPublished, models.ListingUnderOffer, models.ListingPendingReview:
		if models.PlanRank(plan) > models.PlanRank(listing.Plan) {
			return applyPlan(ctx, tx, listing.ID, plan, entitlementID, plans[plan])
		}
	case models.ListingDraft:
		state, err := repos.GetListingPlan(ctx, tx, listing.ID)
		if err != nil || e.Source != models.EntitlementCheckout || state.RequestedPlan != plan {
			return err
		}
		// A savepoint: if the listing can't be published, the payment is still recorded.
		err = pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error { return publishTx(ctx, sp, e.UserID, e.SubjectID, plan) })
		var refused *apierr.Error
		if !errors.As(err, &refused) {
			return err
		}
		return enqueue(ctx, tx, notice{
			userID: e.UserID, key: emailtpl.PlanNotPublished, dedupe: entitlementID.String(),
			path: studioListingPath(e.SubjectID), title: name + " isn't published yet", body: refused.Message,
			data: map[string]string{"Listing": name, "Reason": refused.Message},
		})
	}
	return nil
}

// checkListingPurchase refuses a plan or placement that couldn't be used, and
// remembers which plan a draft is being paid for.
func checkListingPurchase(ctx context.Context, tx pgx.Tx, userID, productID uuid.UUID, product models.BillingProduct) error {
	plans, err := loadPlans(ctx, tx)
	if err != nil {
		return err
	}
	if plan := plans.planFor(product); plan != "" {
		listing, err := publishableListing(ctx, tx, userID, productID)
		if err != nil {
			return err
		}
		_, err = repos.UnusedPlanEntitlement(ctx, tx, userID, productID, plans[plan].ProductKey)
		if err == nil || models.PlanRank(listing.Plan) >= models.PlanRank(plan) {
			return apierr.Conflict("You already have this plan. Publish the listing to use it.")
		}
		if !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		return repos.SetRequestedPlan(ctx, tx, listing.ID, plan)
	}
	if product.IsBoost() {
		return checkBoostPurchase(ctx, tx, productID)
	}
	if product.IsFeatured() {
		listing, err := repos.CurrentListing(ctx, tx, productID, false)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && listing.Status != models.ListingPublished) {
			return apierr.Conflict("Only a published listing can be featured.")
		}
		return err
	}
	if product.Key == valuationKey {
		if channel, err := repos.IsChannel(ctx, tx, productID); err != nil {
			return err
		} else if channel {
			return errNoChannelReport
		}
	}
	return nil
}

// PromotionService serves listing plans and featured placements.
type PromotionService struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
	now    func() time.Time
}

// NewPromotionService creates a PromotionService.
func NewPromotionService(pool *pgxpool.Pool, logger *slog.Logger) *PromotionService {
	return &PromotionService{pool: pool, logger: logger, now: time.Now}
}

// rotate picks n of the items for a time slot. Over len(items) slots every item
// is shown the same number of times.
func rotate[T any](items []T, slot int64, n int) []T {
	total := int64(len(items))
	if total == 0 {
		return items
	}
	step := int64(n)
	if total <= step {
		step = 1 // all are shown; only the order moves
	}
	start := (slot % total) * step % total
	out := make([]T, 0, min(len(items), n))
	for i := range int64(min(len(items), n)) {
		out = append(out, items[(start+i)%total])
	}
	return out
}

// Featured returns the featured strip: the homepage's, or a category's.
func (s *PromotionService) Featured(ctx context.Context, category string) ([]models.ListingSummary, error) {
	if category != "" && !models.Valid(category, models.Categories) {
		return nil, apierr.Validation("Unknown category.")
	}
	ids, err := repos.FeaturedListingIDs(ctx, s.pool, category)
	if err != nil {
		return nil, err
	}
	ids = rotate(ids, s.now().Unix()/int64(featuredRotation.Seconds()), featuredSlots)
	cards, err := repos.ListingSummariesByID(ctx, s.pool, ids)
	if err != nil {
		return nil, err
	}
	for i := range cards {
		cards[i].Featured = true
	}
	slices.SortFunc(cards, func(a, b models.ListingSummary) int { return slices.Index(ids, a.ID) - slices.Index(ids, b.ID) })
	return cards, nil
}

// featuredOptions are the featured placements on sale, shortest first.
func featuredOptions(catalog []models.BillingProduct) []models.BoostOption {
	var out []models.BoostOption
	for _, p := range catalog {
		if p.IsFeatured() && p.Active && p.Synced && p.DurationDays() > 0 {
			out = append(out, models.BoostOption{
				ProductKey: p.Key, Name: p.Name, Days: p.DurationDays(), AmountCents: p.AmountCents, Currency: p.Currency,
			})
		}
	}
	slices.SortStableFunc(out, func(a, b models.BoostOption) int { return a.Days - b.Days })
	return out
}

// featureOffer is the shortest featured placement to offer a listing's seller,
// or nil when none is on sale or the listing is featured already: by a
// placement (also one still to start), its plan's homepage days or an admin.
func featureOffer(ctx context.Context, db repos.DBTX, productID, listingID uuid.UUID, now time.Time) (*models.BoostOption, error) {
	catalog, err := repos.ListBillingProducts(ctx, db, true)
	if err != nil {
		return nil, err
	}
	options := featuredOptions(catalog)
	if len(options) == 0 {
		return nil, nil
	}
	if _, until, err := repos.FeaturedWindow(ctx, db, productID); err != nil || until != nil {
		return nil, err
	}
	if promo, err := repos.GetListingPromotion(ctx, db, listingID); err != nil || (promo != nil && promo.Active) {
		return nil, err
	}
	plan, err := repos.GetListingPlan(ctx, db, listingID)
	if err != nil {
		return nil, err
	}
	if plan.HomepageUntil != nil && plan.HomepageUntil.After(now) && plan.Plan != models.PlanBasic {
		return nil, nil
	}
	return &options[0], nil
}

// Studio is the plan and featuring panel of one of the seller's products.
func (s *PromotionService) Studio(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioPromotion, error) {
	out := models.StudioPromotion{Plan: models.PlanBasic, Plans: []models.PlanOption{}, Boosts: []models.BoostOption{}}
	owns, err := repos.OwnsProduct(ctx, s.pool, ownerID, productID)
	if err != nil {
		return out, err
	}
	if !owns {
		return out, errProductNotFound
	}
	var listingID uuid.UUID
	listing, err := repos.CurrentListing(ctx, s.pool, productID, false)
	switch {
	case err == nil:
		listingID, out.Plan = listing.ID, listing.Plan
		promo, err := repos.GetListingPromotion(ctx, s.pool, listingID)
		if err != nil {
			return out, err
		}
		if promo != nil && promo.Active {
			out.AdminFeature = &models.AdminFeature{EndsAt: promo.EndsAt}
			if listing.PublicAt != nil && listing.PublicAt.After(s.now()) {
				out.AdminFeature.PublicAt = listing.PublicAt
			}
		}
		state, err := repos.GetListingPlan(ctx, s.pool, listingID)
		if err != nil {
			return out, err
		}
		if state.HomepageUntil != nil && state.HomepageUntil.After(s.now()) && state.Plan != models.PlanBasic {
			out.HomepageUntil = state.HomepageUntil
		}
	case !errors.Is(err, repos.ErrNotFound):
		return out, err
	}
	var baseFee int
	if err := repos.GetSetting(ctx, s.pool, "success_fee_bps", &baseFee); err != nil {
		return out, err
	}
	plans, err := loadPlans(ctx, s.pool)
	if err != nil {
		return out, err
	}
	catalog, err := repos.ListBillingProducts(ctx, s.pool, false)
	if err != nil {
		return out, err
	}
	out.Plans = append(out.Plans, models.PlanOption{
		Plan: models.PlanBasic, Name: models.PlanName(models.PlanBasic), Currency: "usd",
		Available: true, Paid: true, FeeBps: baseFee,
	})
	for _, plan := range []string{models.PlanPlus, models.PlanPremium} {
		cfg, ok := plans[plan]
		if !ok {
			continue
		}
		o := models.PlanOption{
			Plan: plan, Name: models.PlanName(plan), ProductKey: cfg.ProductKey, Currency: "usd",
			FeeBps: baseFee, HomepageDays: cfg.HomepageDays, ReviewCall: plan == models.PlanPremium,
		}
		if cfg.FeeBps != nil {
			o.FeeBps = *cfg.FeeBps
		}
		for _, p := range catalog {
			if p.Key == cfg.ProductKey {
				o.AmountCents, o.Currency, o.Available = p.AmountCents, p.Currency, p.Active && p.Synced
			}
		}
		if out.Plan == plan {
			o.Paid = true
			if listing.PlanFeeBps != nil {
				o.FeeBps = *listing.PlanFeeBps
			}
		} else if _, err := repos.UnusedPlanEntitlement(ctx, s.pool, ownerID, productID, cfg.ProductKey); err == nil {
			o.Paid = true
		} else if !errors.Is(err, repos.ErrNotFound) {
			return out, err
		}
		o.Available = o.Available || o.Paid
		out.Plans = append(out.Plans, o)
	}
	out.Boosts = append(out.Boosts, featuredOptions(catalog)...)
	out.FeaturedFrom, out.FeaturedUntil, err = repos.FeaturedWindow(ctx, s.pool, productID)
	return out, err
}

// RunScheduler sends the "featured ending" notices until ctx is cancelled.
// Every instance runs it; the outbox dedupe key sends each notice once.
func (s *PromotionService) RunScheduler(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("promotion_scheduler", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "promotion scheduler", func() {
				if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "promotion scheduler", "err", err)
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

// Tick tells sellers whose placement ends within two days.
func (s *PromotionService) Tick(ctx context.Context) error {
	ending, err := repos.FeaturesEnding(ctx, s.pool, featuredEndingNotice)
	if err != nil {
		return err
	}
	return safego.Each(ctx, "featured ending notice", ending, func(f repos.EndingFeature) error {
		date := f.EndsAt.UTC().Format("January 2, 2006")
		return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			return enqueue(ctx, tx, notice{
				userID: f.SellerID, key: emailtpl.FeaturedEnding, dedupe: f.EntitlementID.String(),
				path: studioListingPath(f.ProductID), title: f.ProductName + " stops being featured soon", body: "Ends " + date + ".",
				data: map[string]string{"Listing": f.ProductName, "Ends": date},
			})
		})
	})
}

// BillingReport is the admin's money view. The handler requires an admin.
type BillingReport struct {
	Products   []models.ProductRevenue `json:"products"`
	RefundsDue []models.RefundDue      `json:"refundsDue"`
	Tasks      []models.StaffTask      `json:"tasks"`
	// Boosts are the boost go/no-go numbers for the last Boosts.PeriodDays.
	Boosts models.BoostReport `json:"boosts"`
}

// Report returns revenue by product, refunds owed, staff tasks and the boost
// numbers for the last boostDays (30 when 0).
func (s *PromotionService) Report(ctx context.Context, boostDays int) (BillingReport, error) {
	var r BillingReport
	var err error
	if r.Boosts, err = NewBoostService(s.pool, s.logger, nil, nil, "", nil).Report(ctx, boostDays); err != nil {
		return r, err
	}
	if r.Products, err = repos.RevenueByProduct(ctx, s.pool); err != nil {
		return r, err
	}
	if r.RefundsDue, err = repos.RefundsDue(ctx, s.pool); err != nil {
		return r, err
	}
	r.Tasks, err = repos.StaffTasks(ctx, s.pool)
	return r, err
}

// CompleteTask marks a staff task done. The handler requires an admin.
func (s *PromotionService) CompleteTask(ctx context.Context, actorID, taskID uuid.UUID, note string) error {
	note = strings.TrimSpace(note)
	if err := checkLen("Note", note, 0, 2000); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.CompleteStaffTask(ctx, tx, taskID, actorID, note); errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Task not found, or already done.")
		} else if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "billing.task_completed", "staff_task", taskID, nil)
	})
}
