package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/repos"
)

// MaxIdentityRequiredAmountCents bounds the identity threshold (USD 100,000,000.00).
const MaxIdentityRequiredAmountCents int64 = 10_000_000_000

// IdentityThreshold is the admin view of platform_settings.identity_required_amount_cents.
type IdentityThreshold struct {
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	Label       string `json:"label"`
}

func identityThresholdView(cents int64) IdentityThreshold {
	label := "Identity check turned off"
	if cents > 0 {
		label = formatUSD(cents)
	}
	return IdentityThreshold{AmountCents: cents, Currency: "USD", Label: label}
}

// IdentityThreshold returns the current threshold. Admins only.
func (s *AdminService) IdentityThreshold(ctx context.Context, actorID uuid.UUID) (IdentityThreshold, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return IdentityThreshold{}, err
	}
	v, err := identityRequiredAmount(ctx, s.pool)
	if err != nil {
		return IdentityThreshold{}, err
	}
	return identityThresholdView(v), nil
}

// SetIdentityThreshold stores a new threshold (USD cents, 0 turns the gate off)
// and audits the change. Admins only.
func (s *AdminService) SetIdentityThreshold(ctx context.Context, actorID uuid.UUID, cents int64) (IdentityThreshold, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return IdentityThreshold{}, err
	}
	if cents < 0 || cents > MaxIdentityRequiredAmountCents {
		return IdentityThreshold{}, apierr.Validation(fmt.Sprintf(
			"Enter an amount from 0 to %s, in cents. Use 0 to turn the check off.", formatUSD(MaxIdentityRequiredAmountCents)))
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		before, err := identityRequiredAmount(ctx, tx)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(cents)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO platform_settings (key, value) VALUES ('identity_required_amount_cents', $1)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, raw); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "settings.identity_threshold_changed", "platform_setting", uuid.Nil,
			map[string]any{"key": "identity_required_amount_cents", "from": before, "to": cents})
	})
	if err != nil {
		return IdentityThreshold{}, err
	}
	return identityThresholdView(cents), nil
}
