package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/plausible"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const (
	trafficSyncEvery       = 24 * time.Hour
	trafficSyncLease       = 20 * time.Minute
	trafficSyncRetry       = time.Hour
	trafficHistoryMonths   = 24
	trafficMaxSyncsPerTick = 20
	trafficKindPlausible   = "plausible"
)

// TrafficService links a seller's Plausible site with a read-only Stats API
// key and imports monthly visitors and pageviews as verified traffic (F-12).
type TrafficService struct {
	pool     *pgxpool.Pool
	settings Settings
	sealer   Sealer
	logger   *slog.Logger
	now      func() time.Time
	base     string // test override of PLAUSIBLE_API_BASE
}

// NewTrafficService creates a TrafficService. The Plausible base URL (for a
// self-hosted instance) is read live from settings.
func NewTrafficService(pool *pgxpool.Pool, settings Settings, sealer Sealer, logger *slog.Logger) *TrafficService {
	if logger == nil {
		logger = slog.Default()
	}
	return &TrafficService{pool: pool, settings: settings, sealer: sealer, logger: logger, now: time.Now}
}

// WithPlausibleBase points the client at another server (tests).
func (s *TrafficService) WithPlausibleBase(base string) *TrafficService {
	s.base = base
	return s
}

func (s *TrafficService) client() *plausible.Client {
	base := s.base
	if base == "" && s.settings != nil {
		base = s.settings.Get("PLAUSIBLE_API_BASE")
	}
	return plausible.New(base)
}

var (
	errTrafficDomainUnverified = apierr.New(409, "DOMAIN_NOT_VERIFIED", "Verify your domain first. Plausible traffic counts only for a site on that domain.")
	errTrafficSiteMismatch     = apierr.New(400, "SITE_DOMAIN_MISMATCH", "That Plausible site isn't on your verified domain.")
)

// ConnectPlausible checks the key against Plausible for site, which must be
// the product's verified domain or a subdomain of it, then stores it sealed.
// The key is never returned or logged.
func (s *TrafficService) ConnectPlausible(ctx context.Context, ownerID, productID uuid.UUID, apiKey, site string) error {
	owner, _, err := repos.LockProductOwner(ctx, s.pool, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
		return errProductNotFound
	}
	if err != nil {
		return err
	}
	if err := requireNotChannel(ctx, s.pool, productID); err != nil {
		return err
	}
	if err := s.heldSellerTraffic(ctx, productID); err != nil {
		return err
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" || len(apiKey) > 2048 || strings.ContainsAny(apiKey, " \t\r\n") {
		return apierr.New(400, "INVALID_API_KEY", "Paste the Plausible Stats API key exactly as it was created.")
	}
	site = plausible.NormalizeSite(site)
	if site == "" {
		return apierr.New(400, "INVALID_SITE", "Enter the site's domain as it appears in Plausible, such as example.com.")
	}
	domain, err := repos.VerifiedDomain(ctx, s.pool, productID)
	if err != nil {
		return err
	}
	if domain == "" {
		return errTrafficDomainUnverified
	}
	if !plausible.SiteMatchesDomain(site, domain) {
		return errTrafficSiteMismatch
	}
	err = s.client().Validate(ctx, apiKey, site)
	switch {
	case errors.Is(err, plausible.ErrInvalidKey):
		return apierr.New(400, "INVALID_API_KEY", "Plausible didn't accept that key for "+site+". Check the key and that its account can see the site.")
	case err != nil:
		s.logger.WarnContext(ctx, "traffic connect: plausible check failed", "err", err)
		return apierr.Unavailable("Couldn't reach Plausible to check the key. Try again in a moment.")
	}
	sealed, err := s.sealer.Seal(apiKey)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.ConnectTrafficSource(ctx, tx, productID, trafficKindPlausible, site, sealed); err != nil {
			if errors.Is(err, repos.ErrConflict) {
				return apierr.New(409, "SOURCE_ALREADY_LINKED", "That Plausible site is already connected to another product.")
			}
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "product.traffic_connected", "product", productID, map[string]any{"source": trafficKindPlausible})
	})
}

// DisconnectPlausible wipes the key, keeps past months marked as no longer
// verified and withdraws the traffic verification. After a sale the seller and
// the new owner may each disconnect only their own connection.
func (s *TrafficService) DisconnectPlausible(ctx context.Context, userID, productID uuid.UUID) error {
	if err := sourceDisconnectAllowed(ctx, s.pool, userID, productID, trafficKindPlausible); err != nil {
		return err
	}
	src, err := repos.RevenueSource(ctx, s.pool, productID, trafficKindPlausible)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && (src.DisconnectedAt != nil || src.TokenEnc == "")) {
		return apierr.NotFound("Plausible isn't connected to this product.")
	}
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.DisconnectTrafficSource(ctx, tx, productID, trafficKindPlausible); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, userID, "product.traffic_disconnected", "product", productID, map[string]any{"source": trafficKindPlausible})
	})
}

// heldSellerTraffic refuses a new connection while the seller's key is still
// on a sold product, as for revenue (F-19).
func (s *TrafficService) heldSellerTraffic(ctx context.Context, productID uuid.UUID) error {
	former, err := repos.ProductFormerOwner(ctx, s.pool, productID)
	if err != nil || former == uuid.Nil {
		return err
	}
	src, err := repos.RevenueSource(ctx, s.pool, productID, trafficKindPlausible)
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	held, err := repos.SourceSellerHeld(ctx, s.pool, productID, trafficKindPlausible)
	if err != nil {
		return err
	}
	if held && src.DisconnectedAt == nil && src.TokenEnc != "" {
		return apierr.Conflict("The seller still has a Plausible connection on this product. They disconnect it from their archive before you connect your own.")
	}
	return nil
}

// RunImporter imports due traffic sources until ctx ends. It runs in every API
// instance; leases taken with SKIP LOCKED keep two from importing one source.
func (s *TrafficService) RunImporter(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	loop := metrics.NewLoop("traffic_importer", every)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			loop.Run(ctx, func(ctx context.Context) {
				safego.Run(ctx, "traffic importer", func() {
					s.SyncDue(ctx)
				})
			})
		}
	}
}

// SyncDue imports every traffic source whose time has come and returns how many ran.
func (s *TrafficService) SyncDue(ctx context.Context) int {
	n := 0
	for n < trafficMaxSyncsPerTick {
		src, ok, err := repos.ClaimDueTrafficSource(ctx, s.pool, trafficSyncLease)
		if err != nil {
			metrics.Fail(ctx, err)
			s.logger.ErrorContext(ctx, "traffic sync: claim failed", "err", err)
			return n
		}
		if !ok {
			return n
		}
		n++
		safego.Run(ctx, "traffic sync", func() { s.syncSource(ctx, src) })
	}
	return n
}

func (s *TrafficService) syncSource(ctx context.Context, src repos.SourceRow) {
	now := s.now().UTC()
	fail := func(public string, err error) {
		metrics.Fail(ctx, fmt.Errorf("traffic sync %s: %w", src.Kind, err))
		s.logger.WarnContext(ctx, "traffic sync failed", "product", src.ProductID, "source", src.Kind, "err", err)
		if ferr := repos.FinishSync(ctx, s.pool, src.ID, public, "", now.Add(trafficSyncRetry)); ferr != nil {
			metrics.Fail(ctx, ferr)
			s.logger.ErrorContext(ctx, "traffic sync: could not record failure", "err", ferr)
		}
	}
	// disconnect ends the link for a reason the seller must act on.
	disconnect := func(note string) {
		derr := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if ok, err := repos.LockSourceForImport(ctx, tx, src.ID, src.TokenEnc); err != nil || !ok {
				return err // a newer key may be fine
			}
			if err := repos.DisconnectTrafficSource(ctx, tx, src.ProductID, src.Kind); err != nil {
				return err
			}
			return repos.FinishSync(ctx, tx, src.ID, note, "", now.Add(trafficSyncEvery))
		})
		if derr != nil {
			metrics.Fail(ctx, derr)
			s.logger.ErrorContext(ctx, "traffic sync: could not disconnect a source", "product", src.ProductID, "err", derr)
		}
	}
	key, err := s.sealer.Open(src.TokenEnc)
	if err != nil {
		fail("Reconnect Plausible: the saved key can't be read.", err)
		return
	}
	domain, err := repos.VerifiedDomain(ctx, s.pool, src.ProductID)
	if err != nil {
		fail("Sync failed. We'll try again soon.", err)
		return
	}
	if !plausible.SiteMatchesDomain(src.ExternalRef, domain) {
		disconnect("The site is no longer on a verified domain. Verify the domain and connect Plausible again.")
		return
	}
	since := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -trafficHistoryMonths, 0)
	months, err := s.client().Monthly(ctx, key, src.ExternalRef, since, now)
	if errors.Is(err, plausible.ErrRevoked) {
		disconnect("Plausible access was revoked. Connect again to resume syncing.")
		return
	}
	if err != nil {
		fail("Plausible didn't answer. We'll try again soon.", err)
		return
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if ok, err := repos.LockSourceForImport(ctx, tx, src.ID, src.TokenEnc); err != nil || !ok {
			return err // disconnected or reconnected meanwhile: these figures are no longer its
		}
		if err := repos.SaveTraffic(ctx, tx, src.ProductID, src.Kind, months); err != nil {
			return err
		}
		return repos.FinishSync(ctx, tx, src.ID, "", "", now.Add(trafficSyncEvery))
	})
	if err != nil {
		fail("Sync failed. We'll try again soon.", err)
	}
}
