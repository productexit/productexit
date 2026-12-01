package service

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/resend"
)

// Why an outbox row is skipped instead of sent.
const emailSuppressedSkip = "The address is suppressed after a hard bounce or complaint."

// ErrSuppressedAddress means the address must not be mailed. Password reset,
// email confirmation and suspension notices do not return it.
var ErrSuppressedAddress = errors.New("email address is suppressed")

// EmailSuppressionService applies Resend bounce and complaint webhooks.
type EmailSuppressionService struct {
	pool          *pgxpool.Pool
	settings      Settings
	allowUnsigned bool
	now           func() time.Time
}

// NewEmailSuppressionService creates the webhook handler. settings supplies
// RESEND_WEBHOOK_SECRET (the portal value overrides the environment). Unsigned
// deliveries are accepted only when allowUnsigned is set, which production is not.
func NewEmailSuppressionService(pool *pgxpool.Pool, settings Settings, allowUnsigned bool) *EmailSuppressionService {
	return &EmailSuppressionService{pool: pool, settings: settings, allowUnsigned: allowUnsigned, now: time.Now}
}

// HandleWebhook verifies a Resend delivery and suppresses every hard-bounced
// or complaining address. Soft bounces and other event types are acknowledged
// and change nothing. The same Svix id applied twice does not write again.
func (s *EmailSuppressionService) HandleWebhook(ctx context.Context, body []byte, h resend.Headers) error {
	secret := ""
	if s.settings != nil {
		secret = s.settings.Get("RESEND_WEBHOOK_SECRET")
	}
	if err := resend.Verify(secret, h, body, s.allowUnsigned, s.now()); err != nil {
		switch {
		case resend.NotConfigured(err):
			return apierr.Unauthorized("Webhook secret is not configured.")
		case resend.Stale(err):
			return apierr.Unauthorized("Resend webhook timestamp is too old.")
		default:
			return apierr.Unauthorized("Invalid Resend signature.")
		}
	}
	ev, err := resend.Parse(body)
	if err != nil {
		return apierr.BadRequest("Invalid Resend event.")
	}
	if ev.Ignore {
		return nil
	}
	eventID := h.ID
	if eventID == "" {
		return apierr.BadRequest("Missing webhook id.")
	}
	if utf8.RuneCountInString(eventID) > 200 {
		return apierr.BadRequest("Webhook id is too long.")
	}
	return s.apply(ctx, eventID, ev)
}

func (s *EmailSuppressionService) apply(ctx context.Context, eventID string, ev resend.Event) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, email := range ev.Emails {
			inserted, err := repos.InsertSuppressionEvent(ctx, tx, repos.SuppressionEvent{
				Email: email, Reason: ev.Reason, Provider: resend.Provider, EventID: eventID, Summary: ev.Summary,
			})
			if err != nil {
				return err
			}
			if !inserted {
				continue // this delivery was already applied
			}
			applied, err := repos.SuppressAddress(ctx, tx, email, ev.Reason)
			if err != nil {
				return err
			}
			if err := repos.SkipPendingEmail(ctx, tx, email, emailSuppressedSkip); err != nil {
				return err
			}
			for _, id := range applied.UserIDs {
				if err := repos.AddSystemAudit(ctx, tx, "email.suppressed", "user", id, map[string]any{
					"reason": ev.Reason, "provider": resend.Provider,
				}); err != nil {
					return err
				}
			}
			if applied.SubscriberID != uuid.Nil {
				if err := repos.AddSystemAudit(ctx, tx, "email.suppressed", "newsletter_subscriber", applied.SubscriberID, map[string]any{
					"reason": ev.Reason, "provider": resend.Provider,
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// recoveryEmail still goes out after a bounce so a person can reset a
// password, confirm an address, or learn that the account was suspended.
func recoveryEmail(templateKey string) bool {
	switch templateKey {
	case emailtpl.PasswordReset, emailtpl.VerifyEmail, emailtpl.AccountSuspended:
		return true
	default:
		return false
	}
}

// skipSuppressed reports whether templateKey must not be sent to email.
// Outbox mail does not use this: every outbox row is skipped, including ones
// that would be recovery mail if they were sent directly.
func skipSuppressed(ctx context.Context, db repos.DBTX, email, templateKey string) (bool, error) {
	if recoveryEmail(templateKey) {
		return false, nil
	}
	return repos.AddressSuppressed(ctx, db, email)
}

// logSkippedSuppressed records that a direct send did not reach SMTP.
func logSkippedSuppressed(ctx context.Context, templateKey string, userID uuid.UUID) {
	args := []any{"template", templateKey}
	if userID != uuid.Nil {
		args = append(args, "user_id", userID)
	}
	slog.InfoContext(ctx, "skipped email to a suppressed address", args...)
}
