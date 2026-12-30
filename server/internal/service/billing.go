package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripebilling"
	"github.com/productexit/productexit/server/internal/stripeidentity"
)

// BillingOptions configures BillingService.
type BillingOptions struct {
	// Origin is the SPA origin Checkout and the portal send people back to.
	Origin                string
	WebhookSecret         string
	AllowUnsignedWebhooks bool
}

// BillingService charges Product Exit's own users through Stripe Billing:
// the catalog, Checkout, the Customer Portal, and the webhooks that turn a
// payment into an entitlement. Nothing is granted from a browser redirect.
type BillingService struct {
	pool                  *pgxpool.Pool
	stripe                *stripebilling.Client
	origin                string
	webhookSecret         string
	allowUnsignedWebhooks bool
	now                   func() time.Time
	settings              Settings
	cache                 cachedClient[*stripebilling.Client]
	boosts                *BoostService
}

// NewBillingService creates a BillingService. A nil client means no Stripe
// key: the catalog can still be edited, but nothing can be sold.
func NewBillingService(pool *pgxpool.Pool, client *stripebilling.Client, opts BillingOptions) *BillingService {
	return &BillingService{
		pool: pool, stripe: client, origin: strings.TrimRight(opts.Origin, "/"),
		webhookSecret: opts.WebhookSecret, allowUnsignedWebhooks: opts.AllowUnsignedWebhooks, now: time.Now,
	}
}

// WithSettings makes the Stripe key and webhook secret follow live settings.
func (s *BillingService) WithSettings(settings Settings) *BillingService {
	s.settings = settings
	return s
}

// WithBoosts sets the service that turns a boost payment into a boost (it
// draws the creative). Without it a plain one is built on first use.
func (s *BillingService) WithBoosts(b *BoostService) *BillingService {
	s.boosts = b
	return s
}

func (s *BillingService) boostService() *BoostService {
	if s.boosts == nil {
		s.boosts = NewBoostService(s.pool, nil, nil, nil, s.origin, nil)
	}
	return s.boosts
}

func (s *BillingService) stripeConfig() (*stripebilling.Client, string) {
	if s.settings == nil {
		return s.stripe, s.webhookSecret
	}
	key, base := s.settings.Get("STRIPE_SECRET_KEY"), s.settings.Get("STRIPE_API_BASE")
	client := s.cache.get(key+"\x00"+base, key != "", func() *stripebilling.Client { return stripebilling.New(key, base) })
	return client, s.settings.Get("STRIPE_WEBHOOK_SECRET")
}

var errBillingNotConfigured = apierr.Unavailable("Payments are not configured. Add a Stripe secret key to enable them.")

func billingStripeFailure(ctx context.Context, what string, err error) error {
	var apiErr *stripebilling.APIError
	if errors.As(err, &apiErr) {
		body := apiErr.Body
		if len(body) > 200 {
			body = body[:200]
		}
		slog.ErrorContext(ctx, "stripe billing request failed", "what", what, "status", apiErr.Status, "body", body)
	} else {
		slog.ErrorContext(ctx, "stripe billing request failed", "what", what, "err", err)
	}
	return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Stripe couldn't complete that. Try again shortly.")
}

// --- Catalog ---

// Catalog lists what is for sale. Stripe ids are never returned.
func (s *BillingService) Catalog(ctx context.Context, activeOnly bool) ([]models.BillingProduct, error) {
	return repos.ListBillingProducts(ctx, s.pool, activeOnly)
}

// ProductInput is an admin's edit of a catalog entry.
type ProductInput struct {
	Name        string
	Description string
	Kind        string
	AmountCents int64
	Currency    string
	Interval    string
	Active      bool
	Metadata    map[string]any
}

var billingKeyRE = regexp.MustCompile(`^[a-z][a-z0-9_]{1,60}$`)

func (in *ProductInput) validate() error {
	in.Name, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	in.Currency = strings.ToLower(strings.TrimSpace(in.Currency))
	if in.Currency == "" {
		in.Currency = "usd"
	}
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 120:
		return apierr.Validation("Give the product a name of up to 120 characters.")
	case utf8.RuneCountInString(in.Description) > 500:
		return apierr.Validation("The description is limited to 500 characters.")
	case in.AmountCents <= 0 || in.AmountCents > 100_000_000:
		return apierr.Validation("The amount must be above zero.")
	case len(in.Currency) != 3:
		return apierr.Validation("Currency must be a three-letter code.")
	}
	switch in.Kind {
	case models.BillingKindOneTime:
		in.Interval = ""
	case models.BillingKindSubscription:
		if in.Interval != "month" && in.Interval != "year" {
			return apierr.Validation("A subscription needs an interval of month or year.")
		}
	default:
		return apierr.Validation("kind must be one_time or subscription.")
	}
	if in.Metadata == nil {
		in.Metadata = map[string]any{}
	}
	if v, ok := in.Metadata["subject"]; ok && v != models.SubjectListing && v != models.SubjectUser {
		return apierr.Validation("metadata.subject must be listing or user.")
	}
	if v, ok := in.Metadata["grants"]; ok {
		g, isString := v.(string)
		if !isString || !billingKeyRE.MatchString(g) {
			return apierr.Validation("metadata.grants must be a key such as buyer_pro.")
		}
		if g == models.BuyerPro && (in.Kind != models.BillingKindSubscription || in.Metadata["subject"] == models.SubjectListing) {
			return apierr.Validation("A buyer_pro plan is a subscription for the user.")
		}
	}
	if v, ok := in.Metadata["seats"]; ok {
		n, isNum := v.(float64)
		if !isNum || n < 1 || n > 1000 || n != float64(int(n)) {
			return apierr.Validation("metadata.seats must be a whole number from 1 to 1000.")
		}
	}
	if in.Metadata["grants"] == models.BuyerProSeat && in.Metadata["subject"] == models.SubjectListing {
		return apierr.Validation("A buyer_pro_seat add-on is for the user.")
	}
	for _, key := range []string{"media_budget_cents", "min_reach"} {
		if v, ok := in.Metadata[key]; ok {
			n, isNum := v.(float64)
			if !isNum || n < 0 || n > 1e12 || n != float64(int64(n)) {
				return apierr.Validation("metadata." + key + " must be a whole number.")
			}
		}
	}
	if v, ok := in.Metadata["duration_days"]; ok {
		n, isNum := v.(float64)
		if !isNum || n < 1 || n > 3660 || n != float64(int(n)) {
			return apierr.Validation("metadata.duration_days must be a whole number of days.")
		}
		if in.Kind == models.BillingKindSubscription {
			return apierr.Validation("A subscription lasts as long as it is paid; remove duration_days.")
		}
	}
	return nil
}

// SaveProduct creates or updates a catalog entry and syncs it to Stripe, so
// the price is never typed in only one place. Prices are immutable in Stripe:
// a changed amount, currency or interval makes a new price and archives the
// old one. Without a Stripe key the entry is saved unsynced and cannot be sold.
func (s *BillingService) SaveProduct(ctx context.Context, actorID uuid.UUID, key string, in ProductInput) (models.BillingProduct, error) {
	if !billingKeyRE.MatchString(key) {
		return models.BillingProduct{}, apierr.Validation("The key is lowercase letters, digits and underscores, such as listing_plan_pro.")
	}
	if err := in.validate(); err != nil {
		return models.BillingProduct{}, err
	}
	p := models.BillingProduct{
		Key: key, Name: in.Name, Description: in.Description, Kind: in.Kind, AmountCents: in.AmountCents,
		Currency: in.Currency, Interval: in.Interval, Active: in.Active, Metadata: in.Metadata,
	}
	if err := checkPromotionProduct(ctx, s.pool, p); err != nil {
		return models.BillingProduct{}, err
	}
	old, err := repos.GetBillingProduct(ctx, s.pool, key)
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return models.BillingProduct{}, err
	}
	existed := err == nil
	if existed {
		p.StripeProductID, p.StripePriceID = old.StripeProductID, old.StripePriceID
	}
	priceChanged := !existed || old.AmountCents != p.AmountCents || old.Currency != p.Currency || old.Interval != p.Interval

	client, _ := s.stripeConfig()
	oldPrice := ""
	switch {
	case client != nil:
		if p.StripeProductID == "" {
			if p.StripeProductID, err = client.CreateProduct(ctx, key, p.Name, p.Description); err != nil {
				return models.BillingProduct{}, billingStripeFailure(ctx, "create product", err)
			}
		} else if !existed || old.Name != p.Name || old.Description != p.Description {
			if err := client.UpdateProduct(ctx, p.StripeProductID, p.Name, p.Description); err != nil {
				return models.BillingProduct{}, billingStripeFailure(ctx, "update product", err)
			}
		}
		if priceChanged || p.StripePriceID == "" {
			oldPrice = p.StripePriceID
			p.StripePriceID, err = client.CreatePrice(ctx, stripebilling.Price{
				ProductID: p.StripeProductID, AmountCents: p.AmountCents, Currency: p.Currency, Interval: p.Interval, Key: key,
			})
			if err != nil {
				return models.BillingProduct{}, billingStripeFailure(ctx, "create price", err)
			}
		}
	case priceChanged:
		p.StripePriceID = "" // the old price no longer matches
	}

	var saved models.BillingProduct
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if saved, err = repos.SaveBillingProduct(ctx, tx, p); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "billing.product_saved", "billing_product", uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)), map[string]any{
			"key": key, "amountCents": p.AmountCents, "currency": p.Currency, "interval": p.Interval,
			"kind": p.Kind, "active": p.Active, "synced": saved.Synced,
		})
	})
	if err != nil {
		return models.BillingProduct{}, err
	}
	if client != nil && oldPrice != "" {
		if err := client.ArchivePrice(ctx, oldPrice); err != nil {
			slog.WarnContext(ctx, "could not archive replaced stripe price", "key", key)
		}
	}
	return saved, nil
}

// --- Checkout ---

// CheckoutInput is a request to buy a catalog entry.
type CheckoutInput struct {
	ProductKey string
	ProductID  *uuid.UUID // the Studio product a listing upgrade applies to
	ReturnPath string     // where the SPA should go after the payment settles
}

// CheckoutResult is where to send the user.
type CheckoutResult struct {
	URL       string `json:"url"`
	SessionID string `json:"sessionId"`
}

// Checkout creates a Stripe Checkout Session. The entitlement is granted later,
// by the webhook, never because the user came back from Stripe.
func (s *BillingService) Checkout(ctx context.Context, userID uuid.UUID, in CheckoutInput) (CheckoutResult, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return CheckoutResult{}, err
	}
	product, err := repos.GetBillingProduct(ctx, s.pool, in.ProductKey)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && !product.Active) {
		return CheckoutResult{}, apierr.NotFound("That item is not for sale.")
	}
	if err != nil {
		return CheckoutResult{}, err
	}
	if product.StripePriceID == "" {
		return CheckoutResult{}, apierr.Unavailable("That item is not available yet.")
	}
	// The assisted review is for a buyer in due diligence (epic 23.2).
	if product.Key == "dd_review" {
		if ok, err := repos.BuyerInDueDiligence(ctx, s.pool, userID); err != nil {
			return CheckoutResult{}, err
		} else if !ok {
			return CheckoutResult{}, apierr.Conflict("Assisted due diligence can be bought while you are in due diligence on a deal.")
		}
	}
	if product.Key == backgroundKey {
		if err := s.checkBackgroundCheckPurchase(ctx, userID); err != nil {
			return CheckoutResult{}, err
		}
	}
	subject := Subject{Type: models.SubjectUser, ID: userID}
	if product.Subject() == models.SubjectListing {
		if in.ProductID == nil {
			return CheckoutResult{}, apierr.Validation("Choose the listing this applies to.")
		}
		owns, err := repos.OwnsProduct(ctx, s.pool, userID, *in.ProductID)
		if err != nil {
			return CheckoutResult{}, err
		}
		if !owns {
			return CheckoutResult{}, apierr.NotFound("Listing not found.")
		}
		subject = ListingSubject(*in.ProductID)
	}
	// Team seats extend the buyer's own Pro membership, and more than one can be bought.
	if product.Grants() == models.BuyerProSeat {
		if has, err := repos.HasEntitlement(ctx, s.pool, userID, models.BuyerPro, models.SubjectUser, userID); err != nil {
			return CheckoutResult{}, err
		} else if !has {
			return CheckoutResult{}, apierr.Conflict("Team seats add to a Pro buyer membership. Subscribe to Pro first.")
		}
	} else if product.Kind == models.BillingKindSubscription {
		if has, err := repos.HasEntitlement(ctx, s.pool, userID, product.Grants(), subject.Type, subject.ID); err != nil {
			return CheckoutResult{}, err
		} else if has {
			return CheckoutResult{}, apierr.Conflict("You already have this. Manage it from your billing page.")
		}
		// Winning the dispute gives it back, so a second one would be charged twice.
		if disputed, err := repos.SubscriptionDisputed(ctx, s.pool, userID, product.Grants(), subject.Type, subject.ID); err != nil {
			return CheckoutResult{}, err
		} else if disputed {
			return CheckoutResult{}, apierr.Conflict("A payment for this is being disputed with your bank. You can subscribe again once that's decided.")
		}
	}
	client, _ := s.stripeConfig()
	if client == nil {
		return CheckoutResult{}, errBillingNotConfigured
	}
	// Money flows through us to ad platforms on the seller's behalf, so a boost
	// is screened like other paid market actions.
	if product.IsBoost() {
		if err := screenParty(ctx, s.pool, s.pool, userID, partyScreen{
			stage: "boost_checkout", entityType: "product", entityID: subject.ID, actor: &userID,
		}); err != nil {
			return CheckoutResult{}, err
		}
	}
	if subject.Type == models.SubjectListing {
		if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			return checkListingPurchase(ctx, tx, userID, subject.ID, product)
		}); err != nil {
			return CheckoutResult{}, err
		}
	}
	customerID, err := s.ensureCustomer(ctx, client, userID)
	if err != nil {
		return CheckoutResult{}, err
	}
	autoTax, err := s.automaticTax(ctx)
	if err != nil {
		return CheckoutResult{}, err
	}
	meta := map[string]string{
		"user_id": userID.String(), "product_key": product.Key,
		"subject_type": subject.Type, "subject_id": subject.ID.String(),
	}
	sess, err := client.CreateCheckoutSession(ctx, stripebilling.CheckoutParams{
		CustomerID: customerID, PriceID: product.StripePriceID, Subscription: product.Kind == models.BillingKindSubscription,
		UserID: userID.String(), Metadata: meta, AutomaticTax: autoTax,
		SuccessURL: s.returnURL("success", safeReturnPath(in.ReturnPath), true),
		CancelURL:  s.returnURL("cancelled", safeReturnPath(in.ReturnPath), false),
	})
	if err != nil {
		return CheckoutResult{}, billingStripeFailure(ctx, "create checkout session", err)
	}
	if !stripeCheckoutURL(sess.URL) {
		slog.ErrorContext(ctx, "stripe checkout url rejected")
		return CheckoutResult{}, apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Stripe returned an unexpected checkout link.")
	}
	if err := repos.InsertPendingPurchase(ctx, s.pool, userID, product.Key, subject.Type, subject.ID, product.AmountCents, product.Currency, sess.ID); err != nil {
		return CheckoutResult{}, err
	}
	return CheckoutResult{URL: sess.URL, SessionID: sess.ID}, nil
}

func (s *BillingService) returnURL(status, next string, withSession bool) string {
	q := "status=" + status
	if withSession {
		q += "&session_id={CHECKOUT_SESSION_ID}"
	}
	if next != "" {
		q += "&next=" + escapeQuery(next)
	}
	return s.origin + "/billing/return?" + q
}

func escapeQuery(v string) string {
	var b strings.Builder
	for _, c := range []byte(v) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '/':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// safeReturnPath keeps only a same-site path, so a Checkout return can't be an open redirect.
func safeReturnPath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.Contains(p, "\\") || len(p) > 300 {
		return ""
	}
	return p
}

func stripeCheckoutURL(raw string) bool {
	return stripeHostedURL(raw)
}

func (s *BillingService) ensureCustomer(ctx context.Context, client *stripebilling.Client, userID uuid.UUID) (string, error) {
	id, err := repos.BillingCustomerID(ctx, s.pool, userID)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, repos.ErrNotFound) {
		return "", err
	}
	u, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return "", err
	}
	// The idempotency key makes two first purchases at once share one customer.
	id, err = client.CreateCustomer(ctx, userID.String(), u.Email, u.DisplayName, "customer-"+userID.String())
	if err != nil {
		return "", billingStripeFailure(ctx, "create customer", err)
	}
	if err := repos.SaveBillingCustomer(ctx, s.pool, userID, id); err != nil {
		return "", err
	}
	return repos.BillingCustomerID(ctx, s.pool, userID)
}

// CheckoutStatus is what the return page polls.
type CheckoutStatus struct {
	Status     string `json:"status"` // pending | paid | refunded | expired
	ProductKey string `json:"productKey"`
}

// CheckoutStatus reports whether a purchase has settled. While it is pending
// it asks Stripe directly, which is as authoritative as the webhook and lets
// the page finish when the webhook is slow or not set up (as in dev). It
// never trusts the browser's claim of success.
func (s *BillingService) CheckoutStatus(ctx context.Context, userID uuid.UUID, sessionID string) (CheckoutStatus, error) {
	p, err := repos.GetPurchaseBySession(ctx, s.pool, userID, sessionID)
	if errors.Is(err, repos.ErrNotFound) {
		return CheckoutStatus{}, apierr.NotFound("Purchase not found.")
	}
	if err != nil {
		return CheckoutStatus{}, err
	}
	if p.Status == "pending" {
		if client, _ := s.stripeConfig(); client != nil {
			sess, err := client.GetCheckoutSession(ctx, sessionID)
			if err != nil {
				slog.ErrorContext(ctx, "stripe checkout refresh failed", "err", err)
			} else if s.settled(sess) {
				if err := s.fulfilWithFetch(ctx, client, sess); err != nil {
					return CheckoutStatus{}, err
				}
				if p, err = repos.GetPurchaseBySession(ctx, s.pool, userID, sessionID); err != nil {
					return CheckoutStatus{}, err
				}
			} else if sess.Status == "expired" {
				_ = repos.ExpirePurchase(ctx, s.pool, sessionID)
				p.Status = "expired"
			}
		}
	}
	return CheckoutStatus{Status: p.Status, ProductKey: p.ProductKey}, nil
}

// --- Account billing page and portal ---

// Mine returns the purchase history and entitlements for the account page.
func (s *BillingService) Mine(ctx context.Context, userID uuid.UUID) (models.MyBilling, error) {
	purchases, err := repos.ListPurchases(ctx, s.pool, userID)
	if err != nil {
		return models.MyBilling{}, err
	}
	ents, err := repos.ListEntitlements(ctx, s.pool, userID, true)
	if err != nil {
		return models.MyBilling{}, err
	}
	_, err = repos.BillingCustomerID(ctx, s.pool, userID)
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return models.MyBilling{}, err
	}
	return models.MyBilling{Purchases: purchases, Entitlements: ents, CanManage: err == nil}, nil
}

// PortalURL opens the Stripe Customer Portal, where payment methods,
// invoices and cancellations are managed.
func (s *BillingService) PortalURL(ctx context.Context, userID uuid.UUID) (string, error) {
	client, _ := s.stripeConfig()
	if client == nil {
		return "", errBillingNotConfigured
	}
	customerID, err := repos.BillingCustomerID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return "", apierr.NotFound("You haven't bought anything yet.")
	}
	if err != nil {
		return "", err
	}
	url, err := client.CreatePortalSession(ctx, customerID, s.origin+"/account/billing")
	if err != nil {
		return "", billingStripeFailure(ctx, "create portal session", err)
	}
	if !stripeCheckoutURL(url) {
		return "", apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Stripe returned an unexpected link.")
	}
	return url, nil
}

// --- Webhooks ---

func (s *BillingService) settled(sess stripebilling.CheckoutSession) bool {
	return sess.Status == "complete" && (sess.PaymentStatus == "paid" || sess.PaymentStatus == "no_payment_required")
}

// HandleWebhook applies a signed Stripe event. Each event id is applied once
// (stripe_events_processed, in the same transaction as its effects), so
// replays and retries are harmless; an error rolls back and Stripe retries.
func (s *BillingService) HandleWebhook(ctx context.Context, body []byte, signature string) error {
	client, secret := s.stripeConfig()
	if secret == "" {
		if !s.allowUnsignedWebhooks {
			return apierr.Unauthorized("Webhook signature is not configured.")
		}
	} else if !stripeidentity.ValidSignature(secret, signature, body, s.now()) {
		return apierr.Unauthorized("Invalid Stripe signature.")
	}
	ev, err := stripebilling.ParseEvent(body)
	if err != nil || ev.ID == "" {
		return apierr.BadRequest("Invalid Stripe event.")
	}
	switch ev.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		sess, err := ev.Session()
		if err != nil {
			return apierr.BadRequest("Invalid Stripe event.")
		}
		var sub *stripebilling.Subscription
		if s.settled(sess) || sess.PaymentStatus == "paid" {
			if sub, err = s.fetchSubscription(ctx, client, sess); err != nil {
				return err
			}
		}
		return s.applyEvent(ctx, ev, func(tx pgx.Tx) error { return s.fulfil(ctx, tx, sess, sub) })
	case "checkout.session.expired":
		sess, err := ev.Session()
		if err != nil {
			return apierr.BadRequest("Invalid Stripe event.")
		}
		return s.applyEvent(ctx, ev, func(tx pgx.Tx) error { return repos.ExpirePurchase(ctx, tx, sess.ID) })
	case "invoice.paid":
		inv, err := ev.Invoice()
		if err != nil {
			return apierr.BadRequest("Invalid Stripe event.")
		}
		return s.applyEvent(ctx, ev, func(tx pgx.Tx) error { return s.invoicePaid(ctx, tx, inv) })
	case "customer.subscription.updated", "customer.subscription.deleted":
		sub, err := ev.Subscription()
		if err != nil {
			return apierr.BadRequest("Invalid Stripe event.")
		}
		return s.applyEvent(ctx, ev, func(tx pgx.Tx) error { return s.subscriptionChanged(ctx, tx, ev.Type, sub) })
	case "charge.refunded":
		ch, err := ev.Charge()
		if err != nil {
			return apierr.BadRequest("Invalid Stripe event.")
		}
		return s.applyEvent(ctx, ev, func(tx pgx.Tx) error { return s.chargeRefunded(ctx, tx, ch) })
	case "charge.dispute.created", "charge.dispute.updated", "charge.dispute.funds_withdrawn", "charge.dispute.closed":
		d, err := ev.Dispute()
		if err != nil || d.ID == "" {
			return apierr.BadRequest("Invalid Stripe event.")
		}
		if err := s.linkPayment(ctx, client, d.PaymentIntent); err != nil {
			return err
		}
		return s.applyEvent(ctx, ev, func(tx pgx.Tx) error { return s.disputeChanged(ctx, tx, ev.Type, d) })
	}
	return nil
}

func (s *BillingService) applyEvent(ctx context.Context, ev stripebilling.Event, apply func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		fresh, err := repos.RecordStripeEvent(ctx, tx, ev.ID, ev.Type)
		if err != nil || !fresh {
			return err
		}
		return apply(tx)
	})
}

// fetchSubscription reads the subscription a subscription-mode session started,
// for its paid-through date. It runs before the transaction opens.
func (s *BillingService) fetchSubscription(ctx context.Context, client *stripebilling.Client, sess stripebilling.CheckoutSession) (*stripebilling.Subscription, error) {
	if sess.Subscription == "" {
		return nil, nil
	}
	if client == nil {
		return nil, errBillingNotConfigured
	}
	sub, err := client.GetSubscription(ctx, sess.Subscription)
	if err != nil {
		return nil, billingStripeFailure(ctx, "get subscription", err)
	}
	return &sub, nil
}

func (s *BillingService) fulfilWithFetch(ctx context.Context, client *stripebilling.Client, sess stripebilling.CheckoutSession) error {
	sub, err := s.fetchSubscription(ctx, client, sess)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.fulfil(ctx, tx, sess, sub) })
}

// fulfil turns a paid Checkout Session into an entitlement. It locks the
// purchase row, so the webhook and the return page can race safely.
func (s *BillingService) fulfil(ctx context.Context, tx pgx.Tx, sess stripebilling.CheckoutSession, sub *stripebilling.Subscription) error {
	if !s.settled(sess) && sess.PaymentStatus != "paid" {
		return nil // an async payment that hasn't cleared yet
	}
	purchase, err := repos.LockPurchaseBySession(ctx, tx, sess.ID, nil)
	if errors.Is(err, repos.ErrNotFound) {
		// A session we didn't record first (created elsewhere); rebuild it from its metadata.
		uid, uerr := uuid.Parse(sess.Metadata["user_id"])
		sid, serr := uuid.Parse(sess.Metadata["subject_id"])
		key := sess.Metadata["product_key"]
		if uerr != nil || serr != nil || key == "" {
			slog.WarnContext(ctx, "stripe checkout session without our metadata", "session", sess.ID)
			return nil
		}
		if err := repos.InsertPendingPurchase(ctx, tx, uid, key, sess.Metadata["subject_type"], sid, sess.AmountTotal, sess.Currency, sess.ID); err != nil {
			return err
		}
		purchase, err = repos.LockPurchaseBySession(ctx, tx, sess.ID, nil)
	}
	if err != nil {
		return err
	}
	if purchase.Status == "paid" || purchase.Status == "refunded" {
		return nil
	}
	product, err := repos.GetBillingProduct(ctx, tx, purchase.ProductKey)
	if err != nil {
		return err
	}
	now := s.now()
	ent := models.Entitlement{
		UserID: purchase.UserID, ProductKey: product.Key, SubjectType: purchase.SubjectType, SubjectID: purchase.SubjectID,
		StartsAt: now, Source: models.EntitlementCheckout,
	}
	ref := sess.PaymentIntent
	if ref == "" {
		ref = sess.ID
	}
	if product.Kind == models.BillingKindSubscription {
		ent.Source = models.EntitlementSubscription
		ref = sess.Subscription
		if ref == "" {
			return fmt.Errorf("subscription checkout %s has no subscription", sess.ID)
		}
		end := time.Time{}
		if sub != nil {
			end = sub.PeriodEnd()
		}
		if end.IsZero() { // a renewal event corrects this
			end = now.AddDate(0, 1, 0)
			if product.Interval == "year" {
				end = now.AddDate(1, 0, 0)
			}
		}
		ent.EndsAt = &end
	} else if d := product.DurationDays(); d > 0 && !product.IsBoost() {
		// A boost's days run on its boost row once it launches; the right
		// itself doesn't lapse (one entitlement makes one boost).
		end := now.AddDate(0, 0, d)
		ent.EndsAt = &end
	}
	if err := scheduleFeatured(ctx, tx, &ent, product, now); err != nil {
		return err
	}
	entID, err := repos.InsertEntitlement(ctx, tx, ent, ref)
	if err != nil {
		return err
	}
	if err := repos.MarkPurchasePaid(ctx, tx, purchase.ID, sess.AmountTotal, sess.Currency, sess.PaymentIntent, entID); err != nil {
		return err
	}
	if err := repos.AddSystemAudit(ctx, tx, "billing.purchase_paid", "entitlement", entID, map[string]any{
		"userId": purchase.UserID, "productKey": product.Key, "session": sess.ID,
	}); err != nil {
		return err
	}
	paid := moneyIn(max(sess.AmountTotal, 0), strings.ToUpper(sess.Currency))
	if err := alertPurchase(ctx, tx, product, paid); err != nil {
		return err
	}
	if err := listingPlanGranted(ctx, tx, ent, entID, product); err != nil {
		return err
	}
	// What was actually paid, after any discount: 0 for a 100% coupon, so a
	// refund is never more than the seller paid.
	return s.boostService().granted(ctx, tx, ent, entID, product, max(sess.AmountTotal, 0), false)
}

// invoicePaid extends a subscription's entitlement to the end of the period the invoice paid for.
func (s *BillingService) invoicePaid(ctx context.Context, tx pgx.Tx, inv stripebilling.Invoice) error {
	// A seller note's fee is invoiced by DealStructuresService (epic 28.2). This matches nothing for other invoices.
	if _, err := repos.MarkFeePaidByInvoice(ctx, tx, inv.ID); err != nil {
		return err
	}
	subID := inv.SubscriptionID()
	if subID == "" {
		return nil // not a subscription invoice (a one-time payment's receipt)
	}
	entID, err := repos.SubscriptionEntitlement(ctx, tx, subID)
	if errors.Is(err, repos.ErrNotFound) {
		if inv.BillingReason == "subscription_create" {
			// Checkout's own event hasn't been applied yet. Fail so Stripe retries.
			return fmt.Errorf("invoice %s arrived before its checkout session", inv.ID)
		}
		slog.WarnContext(ctx, "invoice for an unknown subscription", "invoice", inv.ID)
		return nil
	}
	if err != nil {
		return err
	}
	if end := inv.PeriodEnd(); !end.IsZero() {
		if err := repos.SetEntitlementEnd(ctx, tx, entID, end); err != nil {
			return err
		}
	}
	if inv.BillingReason == "subscription_create" {
		return repos.LinkFirstInvoice(ctx, tx, entID, inv.ID, inv.PaymentIntent)
	}
	ent, err := repos.GetEntitlement(ctx, tx, entID)
	if err != nil {
		return err
	}
	fresh, err := repos.InsertRenewalPurchase(ctx, tx, ent, inv.ID, inv.AmountPaid, inv.Currency, inv.PaymentIntent)
	if err != nil || !fresh {
		return err
	}
	return alertInvoice(ctx, tx, inv.BillingReason, moneyIn(inv.AmountPaid, strings.ToUpper(inv.Currency)))
}

// subscriptionChanged keeps the entitlement in step with the subscription: its end follows the paid
// period, and a cancelled or unpaid one ends access now. A failed payment (past_due) starts a grace
// period (platform_settings.billing_grace_days): access runs until it ends, even if Stripe gives up
// sooner, and a successful retry clears it.
func (s *BillingService) subscriptionChanged(ctx context.Context, tx pgx.Tx, typ string, sub stripebilling.Subscription) error {
	entID, err := repos.SubscriptionEntitlement(ctx, tx, sub.ID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil // checkout hasn't created it yet; it reads the current state itself
	}
	if err != nil {
		return err
	}
	switch {
	case typ != "customer.subscription.deleted" && sub.Status == "past_due":
		days := 7
		if err := repos.GetSetting(ctx, tx, "billing_grace_days", &days); err != nil && !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		return repos.StartGrace(ctx, tx, entID, s.now().AddDate(0, 0, max(days, 0)))
	case typ == "customer.subscription.deleted", sub.Status == "canceled", sub.Status == "unpaid", sub.Status == "incomplete_expired":
		if grace, err := repos.InGrace(ctx, tx, entID); err != nil || grace {
			return err // a payment failure lapses when the grace period does
		}
		if _, err := repos.RevokeEntitlement(ctx, tx, entID); err != nil {
			return err
		}
		return repos.AddSystemAudit(ctx, tx, "billing.subscription_ended", "entitlement", entID, map[string]any{"status": sub.Status})
	default:
		if end := sub.PeriodEnd(); !end.IsZero() {
			return repos.SetEntitlementEnd(ctx, tx, entID, end)
		}
	}
	return nil
}

// chargeRefunded revokes what a fully refunded payment bought. Refunds are
// issued in the Stripe dashboard; a partial refund leaves the entitlement.
func (s *BillingService) chargeRefunded(ctx context.Context, tx pgx.Tx, ch stripebilling.Charge) error {
	full := ch.Refunded || (ch.Amount > 0 && ch.AmountRefunded >= ch.Amount)
	// A boost's flagged refund is often partial (unspent media, a reach
	// shortfall): record it either way, so staff see it issued.
	if err := boostCharged(ctx, tx, ch.PaymentIntent, ch.AmountRefunded, full); err != nil {
		return err
	}
	if !full {
		return nil
	}
	n, err := repos.RefundPurchases(ctx, tx, ch.PaymentIntent)
	if err != nil || n == 0 {
		return err
	}
	return repos.AddSystemAudit(ctx, tx, "billing.purchase_refunded", "charge", uuid.NewSHA1(uuid.NameSpaceOID, []byte(ch.ID)), map[string]any{
		"charge": ch.ID, "paymentIntent": ch.PaymentIntent,
	})
}

// automaticTax reports whether Stripe Tax is on (platform_settings.billing_automatic_tax).
// Turn it on only once Stripe Tax is set up on the account.
func (s *BillingService) automaticTax(ctx context.Context) (bool, error) {
	var on bool
	if err := repos.GetSetting(ctx, s.pool, "billing_automatic_tax", &on); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return false, err
	}
	return on, nil
}
