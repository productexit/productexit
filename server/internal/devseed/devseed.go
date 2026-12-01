// Package devseed loads demo data into a development database. It is used by
// `make seed` (cmd/seed) and, when SEED_DEMO_DATA=true, by the API at startup.
// It refuses to run when APP_ENV=production.
package devseed

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/seeds"
)

// versionKey stores a hash of the seed that was last applied.
const versionKey = "dev_seed_version"

// Result says what Apply did.
type Result struct {
	// Applied is false when the database already had this exact seed.
	Applied bool
	// Password for the demo logins (seeds.DemoUsers with Login set).
	Password string
}

// Options control Apply.
type Options struct {
	Env string
	// Password for the demo logins. Empty generates a random one.
	Password string
	// Force re-applies the seed even if this version was already applied.
	Force bool
}

// Apply inserts the demo users and data. The data is applied only when the
// seed changed since the last run (or Force is set), so restarting the API
// doesn't reset deals you're testing. Demo passwords are always updated.
func Apply(ctx context.Context, pool *pgxpool.Pool, opts Options) (Result, error) {
	if opts.Env == "production" {
		return Result{}, errors.New("refusing to seed demo data when APP_ENV=production")
	}
	password := opts.Password
	if password == "" {
		var err error
		if password, err = randomSecret(); err != nil {
			return Result{}, err
		}
	}
	loginHash, err := auth.HashPassword(password)
	if err != nil {
		return Result{}, err
	}
	hidden, err := randomSecret()
	if err != nil {
		return Result{}, err
	}
	hiddenHash, err := auth.HashPassword(hidden)
	if err != nil {
		return Result{}, err
	}

	sum := sha256.Sum256([]byte(seeds.DevSQL))
	version := hex.EncodeToString(sum[:])
	res := Result{Password: password}

	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, u := range seeds.DemoUsers {
			hash := hiddenHash
			if u.Login {
				hash = loginHash
			}
			role := u.PlatformRole
			if role == "" {
				role = "user"
			}
			// platform_role is set on insert only. A later grant must survive restarts.
			if _, err := tx.Exec(ctx, `
				INSERT INTO users (id, email, password_hash, display_name, headline, kyc_status, platform_role, email_verified_at,
				    residence_country, eligibility_attested_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, now(), 'US', now())
				ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, password_hash = EXCLUDED.password_hash,
				    display_name = EXCLUDED.display_name, headline = EXCLUDED.headline, kyc_status = EXCLUDED.kyc_status,
				    email_verified_at = COALESCE(users.email_verified_at, now()),
				    residence_country = COALESCE(users.residence_country, EXCLUDED.residence_country),
				    eligibility_attested_at = COALESCE(users.eligibility_attested_at, EXCLUDED.eligibility_attested_at)`,
				u.ID, u.Email, hash, u.Name, u.Headline, u.KYC, role); err != nil {
				return fmt.Errorf("demo user %s: %w", u.Email, err)
			}
		}

		if !opts.Force {
			var current string
			err := tx.QueryRow(ctx, `SELECT value #>> '{}' FROM platform_settings WHERE key = $1`, versionKey).Scan(&current)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if current == version {
				return nil
			}
		}

		if _, err := tx.Exec(ctx, seeds.DevSQL); err != nil {
			return fmt.Errorf("dev.sql: %w", err)
		}
		raw, err := json.Marshal(version)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO platform_settings (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, versionKey, raw); err != nil {
			return err
		}
		res.Applied = true
		return nil
	})
	return res, err
}

// Logins lists the demo accounts that can sign in.
func Logins() []seeds.DemoUser {
	var out []seeds.DemoUser
	for _, u := range seeds.DemoUsers {
		if u.Login {
			out = append(out, u)
		}
	}
	return out
}

func randomSecret() (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
