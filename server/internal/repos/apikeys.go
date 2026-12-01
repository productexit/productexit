package repos

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

const apiKeyColumns = `id, name, owner, key_prefix, scopes, rate_limit, created_at, last_used_at, revoked_at` //nolint:gosec // column names, not a credential

func scanAPIKey(row pgx.Row) (models.APIKey, error) {
	var k models.APIKey
	err := row.Scan(&k.ID, &k.Name, &k.Owner, &k.Prefix, &k.Scopes, &k.RateLimit, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	return k, translate(err)
}

// InsertAPIKey stores a new key's hash.
func InsertAPIKey(ctx context.Context, db DBTX, k models.APIKey, hash string, createdBy uuid.UUID) (models.APIKey, error) {
	return scanAPIKey(db.QueryRow(ctx, `INSERT INTO api_keys (name, owner, key_hash, key_prefix, scopes, rate_limit, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+apiKeyColumns,
		k.Name, k.Owner, hash, k.Prefix, k.Scopes, k.RateLimit, createdBy))
}

// APIKeys lists every key, live ones first.
func APIKeys(ctx context.Context, db DBTX) ([]models.APIKey, error) {
	rows, err := db.Query(ctx, `SELECT `+apiKeyColumns+` FROM api_keys
		ORDER BY revoked_at IS NOT NULL, created_at DESC, id LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.APIKey{}
	for rows.Next() {
		k, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// LiveAPIKey finds an unrevoked key by its hash.
func LiveAPIKey(ctx context.Context, db DBTX, hash string) (models.APIKey, error) {
	return scanAPIKey(db.QueryRow(ctx, `SELECT `+apiKeyColumns+` FROM api_keys WHERE key_hash = $1 AND revoked_at IS NULL`, hash))
}

// TouchAPIKey records that a key was used, at most once a minute.
func TouchAPIKey(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE api_keys SET last_used_at = now()
		WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, id)
	return err
}

// RevokeAPIKey ends a key. ErrNotFound when it is unknown or already revoked.
func RevokeAPIKey(ctx context.Context, db DBTX, id uuid.UUID) error {
	tag, err := db.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
