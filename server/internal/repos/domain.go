package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// DomainChallengeRow is a stored domain check. Token is what the seller
// publishes in a TXT record or a meta tag; only the owner may see it.
type DomainChallengeRow struct {
	Domain    string
	Token     string
	ExpiresAt time.Time
}

// UpsertDomainChallenge stores a new token for the product, replacing any
// check already in progress.
func UpsertDomainChallenge(ctx context.Context, db DBTX, productID uuid.UUID, domain, token string, expiresAt time.Time) error {
	_, err := db.Exec(ctx, `
		INSERT INTO domain_challenges (product_id, domain, token, expires_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (product_id) DO UPDATE
		    SET domain = EXCLUDED.domain, token = EXCLUDED.token, created_at = now(), expires_at = EXCLUDED.expires_at`,
		productID, domain, token, expiresAt)
	return err
}

// DomainChallenge returns the product's current check.
func DomainChallenge(ctx context.Context, db DBTX, productID uuid.UUID) (DomainChallengeRow, error) {
	var row DomainChallengeRow
	err := db.QueryRow(ctx, `
		SELECT domain, token, expires_at FROM domain_challenges WHERE product_id = $1`, productID).
		Scan(&row.Domain, &row.Token, &row.ExpiresAt)
	return row, translate(err)
}

// DeleteDomainChallenge removes the product's check.
func DeleteDomainChallenge(ctx context.Context, db DBTX, productID uuid.UUID) error {
	_, err := db.Exec(ctx, `DELETE FROM domain_challenges WHERE product_id = $1`, productID)
	return err
}

// MarkDomainVerified records a passed domain check and connects the domain
// source. ErrConflict means another product already verified that domain.
func MarkDomainVerified(ctx context.Context, db DBTX, productID uuid.UUID, domain, detail string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO product_sources (product_id, kind, external_ref, connected_at, last_synced_at)
		VALUES ($1, 'domain', $2, now(), now())
		ON CONFLICT (product_id, kind) DO UPDATE
		    SET external_ref = EXCLUDED.external_ref, last_synced_at = now()`, productID, domain)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrConflict
		}
		return err
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO product_verifications (product_id, kind, status, detail, verified_at)
		VALUES ($1, 'domain', 'passed', $2, now())
		ON CONFLICT (product_id, kind) DO UPDATE
		    SET status = 'passed', detail = EXCLUDED.detail, verified_at = now()`, productID, detail); err != nil {
		return err
	}
	return DeleteDomainChallenge(ctx, db, productID)
}

// NoDomainKind returns the product's "no verifiable domain" kind, nil when it claims a domain.
func NoDomainKind(ctx context.Context, db DBTX, productID uuid.UUID) (*string, error) {
	var kind *string
	err := db.QueryRow(ctx, `SELECT no_domain_kind FROM products WHERE id = $1`, productID).Scan(&kind)
	return kind, translate(err)
}

// SetNoDomainKind sets or (nil) clears the product's "no verifiable domain" kind.
func SetNoDomainKind(ctx context.Context, db DBTX, productID uuid.UUID, kind *string) error {
	_, err := db.Exec(ctx, `UPDATE products SET no_domain_kind = $2, updated_at = now() WHERE id = $1`, productID, kind)
	return err
}

// DomainIsVerified reports whether the product has a passed domain verification.
func DomainIsVerified(ctx context.Context, db DBTX, productID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_verifications WHERE product_id = $1 AND kind = 'domain' AND status = 'passed')`, productID).Scan(&ok)
	return ok, err
}
