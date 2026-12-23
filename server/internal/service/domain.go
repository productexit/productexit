package service

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/dnsverify"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/siteinfo"
)

// TXTLookup resolves TXT records. Tests replace it; production uses the system resolver.
type TXTLookup func(ctx context.Context, name string) ([]string, error)

func systemLookupTXT(ctx context.Context, name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return net.DefaultResolver.LookupTXT(ctx, name)
}

// PageFetch downloads a web page. Tests replace it; production uses siteinfo,
// which dials public addresses only.
type PageFetch func(ctx context.Context, u *url.URL) (siteinfo.Page, error)

func presentChallenge(row repos.DomainChallengeRow) *models.DomainChallenge {
	return &models.DomainChallenge{
		Domain:      row.Domain,
		RecordHost:  dnsverify.RecordHost(row.Domain),
		RecordType:  dnsverify.RecordType,
		RecordValue: dnsverify.RecordValue(row.Token),
		MetaTag:     dnsverify.MetaTag(row.Token),
		ExpiresAt:   row.ExpiresAt,
	}
}

func (s *StudioService) attachDomainChallenge(ctx context.Context, productID uuid.UUID, p *models.StudioProduct) error {
	row, err := repos.DomainChallenge(ctx, s.pool, productID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	p.DomainChallenge = presentChallenge(row)
	return nil
}

// StartDomainCheck saves a token for domain. The product is not verified
// until CheckDomain finds that token in DNS or on the site.
func (s *StudioService) StartDomainCheck(ctx context.Context, ownerID, productID uuid.UUID, domain string) (models.StudioProduct, error) {
	host, err := dnsverify.NormalizeDomain(domain)
	if err != nil {
		return models.StudioProduct{}, apierr.Validation("Enter a domain like example.com.")
	}
	token, err := dnsverify.NewToken()
	if err != nil {
		return models.StudioProduct{}, err
	}
	expires := time.Now().Add(dnsverify.ChallengeTTL)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOwnedEditable(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if err := requireNotChannel(ctx, tx, productID); err != nil {
			return err
		}
		if err := refuseIfNoDomain(ctx, tx, productID); err != nil {
			return err
		}
		return repos.UpsertDomainChallenge(ctx, tx, productID, host, token, expires)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// CheckDomain looks for the product's open check where method says it is
// published and, when it matches, marks the domain verified. An empty method
// means DNS.
func (s *StudioService) CheckDomain(ctx context.Context, ownerID, productID uuid.UUID, method dnsverify.Method) (models.StudioProduct, error) {
	switch method {
	case "":
		method = dnsverify.MethodDNS
	case dnsverify.MethodDNS, dnsverify.MethodMeta:
	default:
		return models.StudioProduct{}, apierr.Validation("Choose how to verify the domain.")
	}
	row, err := s.ownedChallenge(ctx, ownerID, productID)
	if err != nil {
		return models.StudioProduct{}, err
	}
	if !row.ExpiresAt.After(time.Now()) {
		_ = repos.DeleteDomainChallenge(ctx, s.pool, productID)
		return models.StudioProduct{}, apierr.Validation("This domain check expired. Start again to get a new value.")
	}

	var proof string
	switch method {
	case dnsverify.MethodDNS:
		proof = "DNS TXT record"
		err = s.checkTXT(ctx, row)
	case dnsverify.MethodMeta:
		proof = "Meta tag"
		err = s.checkMetaTag(ctx, row)
	}
	if err != nil {
		return models.StudioProduct{}, err
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOwnedEditable(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if err := requireNotChannel(ctx, tx, productID); err != nil {
			return err
		}
		if err := refuseIfNoDomain(ctx, tx, productID); err != nil {
			return err
		}
		current, err := repos.DomainChallenge(ctx, tx, productID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Validation("Start a domain check first.")
		}
		if err != nil {
			return err
		}
		if current.Token != row.Token || current.Domain != row.Domain {
			return apierr.Validation("This check was replaced. Use the value shown now.")
		}
		if !current.ExpiresAt.After(time.Now()) {
			if err := repos.DeleteDomainChallenge(ctx, tx, productID); err != nil {
				return err
			}
			return apierr.Validation("This domain check expired. Start again to get a new value.")
		}
		detail := row.Domain + " · " + proof
		if err := repos.MarkDomainVerified(ctx, tx, productID, row.Domain, detail); err != nil {
			if errors.Is(err, repos.ErrConflict) {
				return apierr.Conflict("That domain is already verified on another product.")
			}
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "product.domain_verified", "product", productID, map[string]any{"domain": row.Domain, "method": method})
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// checkTXT returns nil when the check's TXT record is published.
func (s *StudioService) checkTXT(ctx context.Context, row repos.DomainChallengeRow) error {
	name := dnsverify.RecordHost(row.Domain)
	lookup := s.lookupTXT
	if lookup == nil {
		lookup = systemLookupTXT
	}
	records, err := lookup(ctx, name)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return apierr.Validation(missingTXT(name))
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.Warn("domain txt lookup failed", "name", name, "err", err)
		return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Couldn't look up that DNS record. Try again in a minute.")
	}
	if len(records) == 0 {
		return apierr.Validation(missingTXT(name))
	}
	if !dnsverify.Match(records, row.Token) {
		return apierr.Validation("The TXT record at " + name + " is different from the value shown. Copy it again, wait for DNS to update, and check again.")
	}
	return nil
}

// checkMetaTag returns nil when the domain's home page carries the check's
// meta tag. The fetcher dials public addresses only.
func (s *StudioService) checkMetaTag(ctx context.Context, row repos.DomainChallengeRow) error {
	home := dnsverify.HomePage(row.Domain)
	page, err := s.fetchPage(ctx, home)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.Info("domain meta tag fetch failed", "domain", row.Domain, "err", err)
		return apierr.Validation("Couldn't load a web page at " + home.String() + ". Make sure it opens in a browser over https without signing in, then check again.")
	}
	if !dnsverify.SameSite(page.URL, row.Domain) {
		return apierr.Validation(home.String() + " redirects to a different site or to one without https. Verify the domain it redirects to, or use the DNS record instead.")
	}
	if !dnsverify.MatchMeta(page.HTML, row.Token) {
		return apierr.Validation("The tag isn't in the <head> of " + home.String() + " yet. Publish it in the page's own HTML (a tag added by JavaScript isn't seen), clear any cache, and check again.")
	}
	return nil
}

// ownedChallenge loads the check for a product the caller owns. A missing
// product is 404. A product with no check is a validation error.
func (s *StudioService) ownedChallenge(ctx context.Context, ownerID, productID uuid.UUID) (repos.DomainChallengeRow, error) {
	var owner uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT owner_id FROM products WHERE id = $1`, productID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != ownerID) {
		return repos.DomainChallengeRow{}, errProductNotFound
	}
	if err != nil {
		return repos.DomainChallengeRow{}, err
	}
	row, err := repos.DomainChallenge(ctx, s.pool, productID)
	if errors.Is(err, repos.ErrNotFound) {
		return row, apierr.Validation("Start a domain check first.")
	}
	return row, err
}

func missingTXT(name string) string {
	return "No TXT record at " + name + " yet. Add the value shown, then check again. DNS can take a few minutes."
}

// refuseIfNoDomain stops a domain check on a product the seller marked as having
// no verifiable domain: the two routes are exclusive, so the badge can't sit
// next to a claimed domain. Clear the flag first to verify one.
func refuseIfNoDomain(ctx context.Context, tx pgx.Tx, productID uuid.UUID) error {
	kind, err := repos.NoDomainKind(ctx, tx, productID)
	if err != nil {
		return err
	}
	if kind != nil {
		return apierr.Conflict("This product is marked as having no domain. Clear that first to verify a domain.")
	}
	return nil
}

// SetNoDomain marks a product as having no verifiable domain (kind) or, with a
// nil kind, clears the mark so verify_domain is required again. Setting it is
// refused while a domain is verified, so the flag can't hide a verified domain,
// and it follows the same edit lock as the domain check (drafts only).
func (s *StudioService) SetNoDomain(ctx context.Context, ownerID, productID uuid.UUID, kind *string) (models.StudioProduct, error) {
	if kind != nil && !models.Valid(*kind, models.NoDomainKinds) {
		return models.StudioProduct{}, apierr.Validation("Choose what kind of product this is.")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOwnedEditable(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if err := requireNotChannel(ctx, tx, productID); err != nil {
			return err
		}
		if kind != nil {
			verified, err := repos.DomainIsVerified(ctx, tx, productID)
			if err != nil {
				return err
			}
			if verified {
				return apierr.Conflict("This product already has a verified domain, so it can't be marked as having none.")
			}
			// An unfinished check would otherwise outlive the choice.
			if err := repos.DeleteDomainChallenge(ctx, tx, productID); err != nil {
				return err
			}
		}
		if err := repos.SetNoDomainKind(ctx, tx, productID, kind); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "product.no_domain_set", "product", productID, map[string]any{"kind": kind})
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}
