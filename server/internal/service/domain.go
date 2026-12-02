package service

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/dnsverify"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// TXTLookup resolves TXT records. Tests replace it; production uses the system resolver.
type TXTLookup func(ctx context.Context, name string) ([]string, error)

func systemLookupTXT(ctx context.Context, name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return net.DefaultResolver.LookupTXT(ctx, name)
}

func presentChallenge(row repos.DomainChallengeRow) *models.DomainChallenge {
	return &models.DomainChallenge{
		Domain:      row.Domain,
		RecordHost:  dnsverify.RecordHost(row.Domain),
		RecordType:  dnsverify.RecordType,
		RecordValue: dnsverify.RecordValue(row.Token),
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

// StartDomainCheck saves a TXT token for domain. The product is not verified
// until CheckDomain sees that token in DNS.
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

// CheckDomain looks up the TXT record for the product's open check and, when
// it matches, marks the domain verified.
func (s *StudioService) CheckDomain(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	row, err := s.ownedChallenge(ctx, ownerID, productID)
	if err != nil {
		return models.StudioProduct{}, err
	}
	if !row.ExpiresAt.After(time.Now()) {
		_ = repos.DeleteDomainChallenge(ctx, s.pool, productID)
		return models.StudioProduct{}, apierr.Validation("This TXT check expired. Start again to get a new value.")
	}

	name := dnsverify.RecordHost(row.Domain)
	lookup := s.lookupTXT
	if lookup == nil {
		lookup = systemLookupTXT
	}
	records, err := lookup(ctx, name)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return models.StudioProduct{}, apierr.Validation(missingTXT(name))
		}
		if ctx.Err() != nil {
			return models.StudioProduct{}, ctx.Err()
		}
		slog.Warn("domain txt lookup failed", "name", name, "err", err)
		return models.StudioProduct{}, apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Couldn't look up that DNS record. Try again in a minute.")
	}
	if len(records) == 0 {
		return models.StudioProduct{}, apierr.Validation(missingTXT(name))
	}
	if !dnsverify.Match(records, row.Token) {
		return models.StudioProduct{}, apierr.Validation("The TXT record at " + name + " is different from the value shown. Copy it again, wait for DNS to update, and check again.")
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOwnedEditable(ctx, tx, ownerID, productID); err != nil {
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
			return apierr.Validation("This check was replaced. Use the TXT value shown now.")
		}
		if !current.ExpiresAt.After(time.Now()) {
			if err := repos.DeleteDomainChallenge(ctx, tx, productID); err != nil {
				return err
			}
			return apierr.Validation("This TXT check expired. Start again to get a new value.")
		}
		detail := row.Domain + " · DNS TXT record"
		if err := repos.MarkDomainVerified(ctx, tx, productID, row.Domain, detail); err != nil {
			if errors.Is(err, repos.ErrConflict) {
				return apierr.Conflict("That domain is already verified on another product.")
			}
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "product.domain_verified", "product", productID, map[string]any{"domain": row.Domain})
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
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
