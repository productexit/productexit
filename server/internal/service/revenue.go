package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/dodopayments"
	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/lemonsqueezy"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/paddle"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/revenue"
	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/stripeconnect"
	"github.com/productexit/productexit/server/internal/stripeidentity"
)

// Sealer encrypts the seller's processor token at rest.
type Sealer interface {
	Seal(plain string) (string, error)
	Open(sealed string) (string, error)
}

const (
	revenueStateTTL        = 10 * time.Minute
	revenueSyncEvery       = 24 * time.Hour
	revenueSyncLease       = 20 * time.Minute
	revenueSyncRetry       = time.Hour
	revenueHistoryMonths   = 24
	revenueMaxSyncsPerTick = 20
)

// ErrSourceAlreadyLinked is returned when a Stripe account backs another product.
var errSourceAlreadyLinked = apierr.New(409, "SOURCE_ALREADY_LINKED", "That Stripe account is already connected to another product.")

// RevenueService links sellers' Stripe accounts read-only and imports their metrics.
type RevenueService struct {
	pool     *pgxpool.Pool
	client   *stripeconnect.Client
	paddle   *paddle.Client
	lemon    *lemonsqueezy.Client
	dodo     *dodopayments.Client
	settings Settings
	sealer   Sealer
	key      []byte // signs OAuth state
	logger   *slog.Logger
	now      func() time.Time

	allowUnsignedWebhooks bool
}

// RevenueOptions configure a RevenueService.
type RevenueOptions struct {
	// StateKey signs the OAuth state parameter (the JWT secret).
	StateKey string
	// RedirectURI is the OAuth callback registered in the Stripe dashboard.
	RedirectURI           string
	AllowUnsignedWebhooks bool
}

// NewRevenueService creates a RevenueService. Stripe credentials are read live
// from settings, so portal edits apply without a restart.
func NewRevenueService(pool *pgxpool.Pool, settings Settings, sealer Sealer, logger *slog.Logger, opt RevenueOptions) *RevenueService {
	if logger == nil {
		logger = slog.Default()
	}
	s := &RevenueService{pool: pool, settings: settings, sealer: sealer, logger: logger, now: time.Now,
		key: []byte("productexit/oauth-state/v1:" + opt.StateKey), allowUnsignedWebhooks: opt.AllowUnsignedWebhooks}
	s.paddle = paddle.New("")
	s.lemon = lemonsqueezy.New("")
	s.dodo = dodopayments.New("")
	s.client = stripeconnect.New(func() stripeconnect.Config {
		return stripeconnect.Config{
			ClientID:    s.settings.Get("STRIPE_CONNECT_CLIENT_ID"),
			SecretKey:   s.settings.Get("STRIPE_SECRET_KEY"),
			APIBase:     s.settings.Get("STRIPE_API_BASE"),
			RedirectURI: opt.RedirectURI,
		}
	})
	return s
}

// WithClient replaces the Stripe client (tests).
func (s *RevenueService) WithClient(c *stripeconnect.Client) *RevenueService {
	s.client = c
	return s
}

// WithAPIKeyProviders points the Paddle, Lemon Squeezy and Dodo Payments
// clients at other base URLs (tests).
func (s *RevenueService) WithAPIKeyProviders(paddleBase, lemonBase, dodoBase string) *RevenueService {
	s.paddle, s.lemon, s.dodo = paddle.New(paddleBase), lemonsqueezy.New(lemonBase), dodopayments.New(dodoBase)
	return s
}

// providerName is the provider's display name.
func providerName(kind string) string {
	switch kind {
	case "paddle":
		return "Paddle"
	case "lemon_squeezy":
		return "Lemon Squeezy"
	case dodopayments.Kind:
		return "Dodo Payments"
	case trafficKindPlausible:
		return "Plausible"
	default:
		return "Stripe"
	}
}

// apiKeyKind reports whether a revenue source links with a pasted API key.
func apiKeyKind(kind string) bool {
	return kind == "stripe" || kind == "paddle" || kind == "lemon_squeezy" || kind == dodopayments.Kind
}

// ConnectAPIKey links a Stripe, Paddle, Lemon Squeezy or Dodo Payments account with the seller's
// read-only API key. The key is checked against the provider first, sealed
// before it is stored, and never returned or logged.
func (s *RevenueService) ConnectAPIKey(ctx context.Context, ownerID, productID uuid.UUID, kind, apiKey string) error {
	name := providerName(kind)
	if !apiKeyKind(kind) {
		return apierr.BadRequest("That source doesn't use an API key.")
	}
	if err := s.connectableProduct(ctx, ownerID, productID); err != nil {
		return err
	}
	if err := s.heldSellerRevenue(ctx, productID, kind); err != nil {
		return err
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" || len(apiKey) > 2048 || strings.ContainsAny(apiKey, " \t\r\n") {
		return apierr.New(400, "INVALID_API_KEY", "Paste the "+name+" API key exactly as it was created.")
	}
	var ref string
	var err error
	switch kind {
	case "stripe":
		ref, err = s.client.ValidateKey(ctx, apiKey)
	case "paddle":
		ref, err = s.paddle.Validate(ctx, apiKey)
	case "lemon_squeezy":
		ref, err = s.lemon.Validate(ctx, apiKey)
	default:
		ref, err = s.dodo.Validate(ctx, apiKey)
	}
	var missing *stripeconnect.MissingPermissionError
	switch {
	case errors.Is(err, stripeconnect.ErrTestKey):
		return apierr.New(400, "INVALID_API_KEY", "That is a Stripe test-mode key. Create a live key that starts with rk_live_.")
	case errors.Is(err, stripeconnect.ErrFullAccessKey):
		return apierr.New(400, "INVALID_API_KEY", "That Stripe key has full access to your account, so we didn't use or save it. Create a read-only key that starts with rk_live_.")
	case errors.As(err, &missing):
		return apierr.New(400, "INVALID_API_KEY", "That Stripe key can't read "+missing.Permission+". It needs Read access to Subscriptions, Invoices, and Charges and Refunds.")
	case errors.Is(err, paddle.ErrSandboxKey):
		return apierr.New(400, "INVALID_API_KEY", "That is a Paddle sandbox key. Create a live read-only key.")
	case errors.Is(err, dodopayments.ErrTestKey):
		return apierr.New(400, "INVALID_API_KEY", "That is a Dodo Payments test-mode key. Create a live key with Read access to Subscriptions, Payments, Refunds and Discounts.")
	case errors.Is(err, revenue.ErrInvalidKey):
		return apierr.New(400, "INVALID_API_KEY", name+" didn't accept that key. Check it and its read permissions.")
	case err != nil:
		s.logger.WarnContext(ctx, "revenue connect: provider check failed", "source", kind, "err", err)
		return apierr.Unavailable("Couldn't reach " + name + " to check the key. Try again in a moment.")
	}
	sealed, err := s.sealer.Seal(apiKey)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.ConnectRevenueSource(ctx, tx, productID, kind, ref, sealed); err != nil {
			if errors.Is(err, repos.ErrConflict) {
				return apierr.New(409, "SOURCE_ALREADY_LINKED", "That "+name+" account is already connected to another product.")
			}
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "product.revenue_connected", "product", productID, map[string]any{"source": kind})
	})
}

// DisconnectAPIKey ends a Stripe, Paddle, Lemon Squeezy or Dodo Payments link and wipes the key.
// Nothing is revoked on the provider's side: the seller deletes the key there.
func (s *RevenueService) DisconnectAPIKey(ctx context.Context, ownerID, productID uuid.UUID, kind string) error {
	if !apiKeyKind(kind) {
		return apierr.NotFound("That source can't be disconnected here.")
	}
	if kind == "stripe" {
		return s.DisconnectStripe(ctx, ownerID, productID)
	}
	if err := sourceDisconnectAllowed(ctx, s.pool, ownerID, productID, kind); err != nil {
		return err
	}
	src, err := repos.RevenueSource(ctx, s.pool, productID, kind)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && src.DisconnectedAt != nil) {
		return apierr.NotFound(providerName(kind) + " isn't connected to this product.")
	}
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.DisconnectRevenueSource(ctx, tx, productID, kind); err != nil {
			return err
		}
		if err := repos.RefreshMetricSummary(ctx, tx, productID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "product.revenue_disconnected", "product", productID, map[string]any{"source": kind})
	})
}

// connectableProduct returns nil when ownerID owns the product and it can have
// a revenue connector, which a social channel can't.
func (s *RevenueService) connectableProduct(ctx context.Context, ownerID, productID uuid.UUID) error {
	owner, _, err := repos.LockProductOwner(ctx, s.pool, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
		return errProductNotFound
	}
	if err != nil {
		return err
	}
	return requireNotChannel(ctx, s.pool, productID)
}

// heldSellerRevenue refuses a new connection of the same kind while the
// seller's token is still on the product (it is held only for an earnout, and
// retired once none needs it). Replacing it would hand the buyer the
// connector (F-19). Another provider can be connected meanwhile.
func (s *RevenueService) heldSellerRevenue(ctx context.Context, productID uuid.UUID, kind string) error {
	former, err := repos.ProductFormerOwner(ctx, s.pool, productID)
	if err != nil || former == uuid.Nil {
		return err
	}
	src, err := repos.RevenueSource(ctx, s.pool, productID, kind)
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if src.DisconnectedAt == nil && src.TokenEnc != "" {
		return apierr.Conflict("The seller's " + providerName(kind) + " connection still feeds this product's earnout. It ends automatically after the last measurement; connect a different provider until then.")
	}
	return nil
}

// signState binds an OAuth round trip to a product, a user and a moment.
func (s *RevenueService) signState(productID, userID uuid.UUID, at time.Time) string {
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	payload := strings.Join([]string{productID.String(), userID.String(),
		base64.RawURLEncoding.EncodeToString(nonce), strconv.FormatInt(at.Add(revenueStateTTL).Unix(), 10)}, "|")
	body := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *RevenueService) verifyState(state string, at time.Time) (productID, userID uuid.UUID, err error) {
	bad := apierr.BadRequest("That connection link is invalid or has expired. Start again from Studio.")
	body, sig, ok := strings.Cut(state, ".")
	if !ok {
		return productID, userID, bad
	}
	want := hmac.New(sha256.New, s.key)
	want.Write([]byte(body))
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, want.Sum(nil)) {
		return productID, userID, bad
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return productID, userID, bad
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 4 {
		return productID, userID, bad
	}
	exp, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil || at.Unix() > exp {
		return productID, userID, bad
	}
	if productID, err = uuid.Parse(parts[0]); err != nil {
		return productID, userID, bad
	}
	if userID, err = uuid.Parse(parts[1]); err != nil {
		return productID, userID, bad
	}
	return productID, userID, nil
}

// StripeConnectOffered reports whether sellers can connect Stripe by OAuth: the
// Connect client id and the platform's secret key are both set. Without it they
// paste a read-only key.
func (s *RevenueService) StripeConnectOffered() bool {
	return s.client.Configured()
}

// StripeAuthorizeURL starts the OAuth flow for one of the owner's products.
func (s *RevenueService) StripeAuthorizeURL(ctx context.Context, ownerID, productID uuid.UUID) (string, error) {
	if err := s.connectableProduct(ctx, ownerID, productID); err != nil {
		return "", err
	}
	if err := s.heldSellerRevenue(ctx, productID, "stripe"); err != nil {
		return "", err
	}
	u, err := s.client.AuthorizeURL(s.signState(productID, ownerID, s.now()))
	if errors.Is(err, stripeconnect.ErrNotConfigured) {
		return "", apierr.Unavailable("Connecting Stripe isn't set up on this site yet.")
	}
	return u, err
}

// StripeCallback finishes the OAuth flow. It returns the product it was for so
// the handler can send the seller back to its listing page. A failure comes
// back as an apierr; productID is still set when the state was valid.
func (s *RevenueService) StripeCallback(ctx context.Context, code, state string) (uuid.UUID, error) {
	productID, userID, err := s.verifyState(state, s.now())
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.connectableProduct(ctx, userID, productID); err != nil {
		return uuid.Nil, err
	}
	if err := s.heldSellerRevenue(ctx, productID, "stripe"); err != nil {
		return productID, err
	}
	if strings.TrimSpace(code) == "" {
		return productID, apierr.BadRequest("Stripe didn't send an authorization code.")
	}
	tok, err := s.client.Exchange(ctx, code)
	if err != nil {
		s.logger.WarnContext(ctx, "stripe connect: code exchange failed", "err", err)
		return productID, apierr.BadRequest("Stripe couldn't complete the connection. Try again.")
	}
	sealed, err := s.sealer.Seal(tok.AccessToken)
	if err != nil {
		return productID, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.ConnectRevenueSource(ctx, tx, productID, "stripe", tok.StripeUserID, sealed); err != nil {
			if errors.Is(err, repos.ErrConflict) {
				return errSourceAlreadyLinked
			}
			return err
		}
		return repos.AddAudit(ctx, tx, userID, "product.revenue_connected", "product", productID, map[string]any{"source": "stripe"})
	})
	return productID, err
}

// DisconnectStripe ends the link. An OAuth token is revoked at Stripe too; a
// pasted key can only be deleted there by the seller. Past months stay,
// marked with the date the feed stopped. A failure to revoke on Stripe's side
// is logged but doesn't keep the token: it is wiped locally either way.
func (s *RevenueService) DisconnectStripe(ctx context.Context, ownerID, productID uuid.UUID) error {
	if err := sourceDisconnectAllowed(ctx, s.pool, ownerID, productID, "stripe"); err != nil {
		return err
	}
	src, err := repos.RevenueSource(ctx, s.pool, productID, "stripe")
	if errors.Is(err, repos.ErrNotFound) || (err == nil && src.DisconnectedAt != nil) {
		return apierr.NotFound("Stripe isn't connected to this product.")
	}
	if err != nil {
		return err
	}
	if !s.stripeKeyLink(src) {
		if err := s.client.Deauthorize(ctx, src.ExternalRef); err != nil {
			s.logger.WarnContext(ctx, "stripe connect: revoke failed; disconnecting locally", "err", err)
		}
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.DisconnectRevenueSource(ctx, tx, productID, "stripe"); err != nil {
			return err
		}
		if err := repos.RefreshMetricSummary(ctx, tx, productID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "product.revenue_disconnected", "product", productID, map[string]any{"source": "stripe"})
	})
}

// stripeKeyLink reports whether a Stripe link uses a key the seller pasted
// rather than OAuth. A token that can't be read counts as OAuth, so a possible
// grant is still revoked.
func (s *RevenueService) stripeKeyLink(src repos.SourceRow) bool {
	token, err := s.sealer.Open(src.TokenEnc)
	return err == nil && stripeconnect.IsAPIKey(token)
}

// HandleConnectWebhook applies a Connect event. Only the seller revoking
// access (account.application.deauthorized) matters here; the rest are
// acknowledged and ignored.
func (s *RevenueService) HandleConnectWebhook(ctx context.Context, body []byte, signature string) error {
	secret := s.settings.Get("STRIPE_CONNECT_WEBHOOK_SECRET")
	if secret == "" {
		if !s.allowUnsignedWebhooks {
			return apierr.Unauthorized("Webhook signature is not configured.")
		}
	} else if !stripeidentity.ValidSignature(secret, signature, body, s.now()) {
		return apierr.Unauthorized("Invalid Stripe signature.")
	}
	var ev struct {
		Type    string `json:"type"`
		Account string `json:"account"`
	}
	if json.Unmarshal(body, &ev) != nil {
		return apierr.BadRequest("Invalid Stripe event.")
	}
	if ev.Type != "account.application.deauthorized" || ev.Account == "" {
		return nil
	}
	src, err := repos.ActiveSourceByAccount(ctx, s.pool, "stripe", ev.Account)
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.stripeKeyLink(src) {
		return nil // the OAuth grant ended, not the key this link reads with
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.DisconnectRevenueSource(ctx, tx, src.ProductID, "stripe"); err != nil {
			return err
		}
		return repos.RefreshMetricSummary(ctx, tx, src.ProductID)
	})
}

// Run imports due sources until ctx ends. It runs in every API instance;
// leases taken with SKIP LOCKED keep two from importing the same source.
func (s *RevenueService) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	loop := metrics.NewLoop("revenue_importer", every)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			loop.Run(ctx, func(ctx context.Context) {
				safego.Run(ctx, "revenue handover", func() {
					s.RetireSellerSources(ctx)
				})
				safego.Run(ctx, "revenue importer", func() {
					s.SyncDue(ctx)
				})
			})
		}
	}
}

// SyncDue imports every source whose time has come and returns how many ran.
func (s *RevenueService) SyncDue(ctx context.Context) int {
	n := 0
	for n < revenueMaxSyncsPerTick {
		src, ok, err := repos.ClaimDueSource(ctx, s.pool, revenueSyncLease)
		if err != nil {
			metrics.Fail(ctx, err)
			s.logger.ErrorContext(ctx, "revenue sync: claim failed", "err", err)
			return n
		}
		if !ok {
			return n
		}
		n++
		// The claim leased this source, so after a panic the next one is picked up.
		safego.Run(ctx, "revenue sync", func() { s.syncSource(ctx, src) })
	}
	return n
}

// Backfill computes the marketplace summary for products that have metrics but
// no summary yet (rows that predate it).
func (s *RevenueService) Backfill(ctx context.Context) {
	ids, err := repos.ProductsMissingSummary(ctx, s.pool, 500)
	if err != nil {
		metrics.Fail(ctx, err)
		s.logger.ErrorContext(ctx, "metric summary backfill failed", "err", err)
		return
	}
	for _, id := range ids {
		if err := repos.RefreshMetricSummary(ctx, s.pool, id); err != nil {
			metrics.Fail(ctx, err)
			s.logger.ErrorContext(ctx, "metric summary backfill failed", "product", id, "err", err)
		}
	}
}

func (s *RevenueService) syncSource(ctx context.Context, src repos.SourceRow) {
	fail := func(public string, err error) {
		metrics.Fail(ctx, fmt.Errorf("revenue sync %s: %w", src.Kind, err))
		s.logger.WarnContext(ctx, "revenue sync failed", "product", src.ProductID, "source", src.Kind, "err", err)
		if ferr := repos.FinishSync(ctx, s.pool, src.ID, public, "", s.now().Add(revenueSyncRetry)); ferr != nil {
			metrics.Fail(ctx, ferr)
			s.logger.ErrorContext(ctx, "revenue sync: could not record failure", "err", ferr)
		}
	}
	name := providerName(src.Kind)
	token, err := s.sealer.Open(src.TokenEnc)
	if err != nil {
		fail("Reconnect "+name+": the saved access can't be read.", err)
		return
	}
	currency, fx, err := s.listingCurrencyAndFX(ctx, src.ProductID)
	if err != nil {
		fail("Sync failed. We'll try again soon.", err)
		return
	}
	var conn interface {
		Compute(context.Context, time.Time) (revenue.Result, error)
	}
	switch src.Kind {
	case "stripe":
		conn = stripeconnect.NewConnector(s.client, token, currency, fx)
	case "paddle":
		conn = paddle.NewConnector(s.paddle, token, currency, fx)
	case "lemon_squeezy":
		conn = lemonsqueezy.NewConnector(s.lemon, token, currency, fx)
	case dodopayments.Kind:
		conn = dodopayments.NewConnector(s.dodo, token, currency, fx)
	default:
		fail("This source isn't supported yet.", fmt.Errorf("no connector for %s", src.Kind))
		return
	}
	now := s.now().UTC()
	since := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -revenueHistoryMonths, 0)
	res, err := conn.Compute(ctx, since)
	if errors.Is(err, stripeconnect.ErrRevoked) || errors.Is(err, revenue.ErrRevoked) {
		derr := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if ok, err := repos.LockSourceForImport(ctx, tx, src.ID, src.TokenEnc); err != nil || !ok {
				return err // a newer key may be fine
			}
			if err := repos.DisconnectRevenueSource(ctx, tx, src.ProductID, src.Kind); err != nil {
				return err
			}
			if err := repos.RefreshMetricSummary(ctx, tx, src.ProductID); err != nil {
				return err
			}
			return repos.FinishSync(ctx, tx, src.ID, name+" access was revoked. Connect again to resume syncing.", "", now.Add(revenueSyncEvery))
		})
		// A revoked key is the seller's choice; failing to act on it is ours.
		if derr != nil {
			metrics.Fail(ctx, derr)
			s.logger.ErrorContext(ctx, "revenue sync: could not disconnect a revoked source", "product", src.ProductID, "err", derr)
		}
		return
	}
	if err != nil {
		fail(name+" didn't answer. We'll try again soon.", err)
		return
	}
	note := strings.Join(res.Warnings, " ")
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if ok, err := repos.LockSourceForImport(ctx, tx, src.ID, src.TokenEnc); err != nil || !ok {
			return err // disconnected or reconnected meanwhile: these figures are no longer its
		}
		changed, err := repos.SaveConnectorMetrics(ctx, tx, src.ProductID, src.Kind, res.Months, src.ImportFrom)
		if err != nil {
			return err
		}
		if !changed.IsZero() {
			// Only figures that actually changed raise an event, once per month.
			listingID, err := repos.WatchableListingForProduct(ctx, tx, src.ProductID)
			if err == nil {
				if err := notifyWatchers(ctx, tx, listingID, WatchNewMetrics, "", "new_metrics:"+src.ProductID.String()+":"+changed.Format("2006-01")); err != nil {
					return err
				}
			} else if !errors.Is(err, repos.ErrNotFound) {
				return err
			}
		}
		return repos.FinishSync(ctx, tx, src.ID, "", note, now.Add(revenueSyncEvery))
	})
	if err != nil {
		fail("Sync failed. We'll try again soon.", err)
	}
}

func (s *RevenueService) listingCurrencyAndFX(ctx context.Context, productID uuid.UUID) (string, revenue.FX, error) {
	currency := "USD"
	err := s.pool.QueryRow(ctx, `SELECT currency FROM listings WHERE product_id = $1 ORDER BY created_at DESC LIMIT 1`, productID).Scan(&currency)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, err
	}
	// Month-end rates for the 26 months an import covers, from the ECB history.
	history, err := repos.LoadFXHistory(ctx, s.pool, s.now().AddDate(0, -26, 0))
	if err != nil {
		return "", nil, err
	}
	return strings.TrimSpace(currency), historicRates(history), nil
}

// historicRates converts with the ECB snapshot in force at the date asked:
// the latest feed day on or before it. A date before the first stored day uses
// the earliest one, because the feed was not recorded then. With no history at
// all there is no rate, so the currency is skipped and shown as a syncNote.
// Arithmetic is exact (fx.Rates, big.Rat).
type historicRates []fx.Rates // oldest first

func (h historicRates) Rate(from, to string, at time.Time) (*big.Rat, bool) {
	if len(h) == 0 {
		return nil, false
	}
	day := at.UTC().Truncate(24 * time.Hour)
	pick := h[0]
	for _, r := range h {
		if r.AsOf.After(day) {
			break
		}
		pick = r
	}
	return pick.Rate(strings.ToUpper(from), strings.ToUpper(to))
}

// RedirectAfterConnect is where the browser goes once the OAuth flow is over.
func RedirectAfterConnect(productID uuid.UUID, outcome string) string {
	if productID == uuid.Nil {
		return "/studio?" + url.Values{"stripe": {outcome}}.Encode()
	}
	return "/studio/listings/" + productID.String() + "?" + url.Values{"stripe": {outcome}}.Encode()
}

// StateProduct reads the product out of an OAuth state without acting on it,
// so a declined or failed connection can still send the seller back to it.
func (s *RevenueService) StateProduct(state string) (uuid.UUID, uuid.UUID, error) {
	return s.verifyState(state, s.now())
}
