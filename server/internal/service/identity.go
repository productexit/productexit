package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripeidentity"
)

// IdentityOptions configures Stripe Identity.
type IdentityOptions struct {
	// ReturnURL is where Stripe sends the user after the hosted flow.
	ReturnURL string
	// LoginURL is where they return after a check that finishes a two-factor reset.
	LoginURL              string
	WebhookSecret         string
	AllowUnsignedWebhooks bool
}

// IdentityService runs Stripe Identity document checks. A verified session
// sets kyc_status = verified, which shows the identity badge.
type IdentityService struct {
	pool                  *pgxpool.Pool
	stripe                *stripeidentity.Client
	returnURL             string
	loginURL              string
	webhookSecret         string
	allowUnsignedWebhooks bool
	now                   func() time.Time
	settings              Settings
	stripeCache           cachedClient[*stripeidentity.Client]
	// mfa completes a support reset of two-factor once the account is verified again (epic 25.4).
	mfa *MFAService
}

// WithMFAReset lets a fresh verification complete a pending two-factor reset.
func (s *IdentityService) WithMFAReset(m *MFAService) *IdentityService {
	s.mfa = m
	return s
}

// NewIdentityService creates an IdentityService. A nil client disables
// starting verifications; webhooks still apply when they arrive.
func NewIdentityService(pool *pgxpool.Pool, client *stripeidentity.Client, opts IdentityOptions) *IdentityService {
	return &IdentityService{
		pool:                  pool,
		stripe:                client,
		returnURL:             opts.ReturnURL,
		loginURL:              opts.LoginURL,
		webhookSecret:         opts.WebhookSecret,
		allowUnsignedWebhooks: opts.AllowUnsignedWebhooks,
		now:                   time.Now,
	}
}

// WithSettings makes the Stripe key and webhook secret follow live settings,
// so an admin's change applies without a restart.
func (s *IdentityService) WithSettings(settings Settings) *IdentityService {
	s.settings = settings
	return s
}

// stripeConfig returns the current client (nil when no secret key is set) and
// webhook secret.
func (s *IdentityService) stripeConfig() (*stripeidentity.Client, string) {
	if s.settings == nil {
		return s.stripe, s.webhookSecret
	}
	key, base := s.settings.Get("STRIPE_SECRET_KEY"), s.settings.Get("STRIPE_API_BASE")
	client := s.stripeCache.get(key+"\x00"+base, key != "", func() *stripeidentity.Client { return stripeidentity.New(key, base) })
	return client, s.settings.Get("STRIPE_WEBHOOK_SECRET")
}

// Start returns a Stripe-hosted link to verify the user's ID. It resumes the
// current session when Stripe allows that, so retries don't start over. The
// link is empty when there is nothing left for the user to do (Stripe is
// already processing or has verified them); the returned user says which.
func (s *IdentityService) Start(ctx context.Context, userID uuid.UUID) (models.User, string, error) {
	return s.start(ctx, userID, s.returnURL)
}

func (s *IdentityService) start(ctx context.Context, userID uuid.UUID, returnURL string) (models.User, string, error) {
	stripe, _ := s.stripeConfig()
	if stripe == nil {
		return models.User{}, "", apierr.Unavailable("Identity verification is not configured. Add a Stripe secret key to enable it.")
	}
	var user models.User
	var link string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		u, err := repos.LockUser(ctx, tx, userID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Unauthorized("Account not found.")
		}
		if err != nil {
			return err
		}
		atRequest, resetPending, err := repos.PendingMFAReset(ctx, tx, userID)
		if err != nil {
			return err
		}
		// A verified account only starts again when support has asked for a two-factor reset.
		if u.KYCStatus == models.KYCVerified && !resetPending {
			return apierr.Conflict("Your identity is already verified.")
		}
		user = u

		// The session on file when a reset was asked for can't finish it.
		if u.StripeIdentitySessionID != "" && (!resetPending || u.StripeIdentitySessionID != atRequest) {
			sess, err := stripe.GetSession(ctx, u.StripeIdentitySessionID)
			var apiErr *stripeidentity.APIError
			switch {
			case errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound:
				// The session is gone (for example, a key from another account). Start fresh.
			case err != nil:
				return stripeFailure(ctx, err)
			default:
				user, err = s.applySession(ctx, tx, u, sess)
				if err != nil {
					return err
				}
				switch sess.Status {
				case stripeidentity.StatusVerified, stripeidentity.StatusProcessing:
					return nil
				case stripeidentity.StatusRequiresInput:
					if sess.URL != "" {
						if !stripeHostedURL(sess.URL) {
							return badStripeLink(ctx)
						}
						link = sess.URL
						return nil
					}
				}
			}
		}

		// A reset needs a new session, so its idempotency key can't reuse the verified one on file.
		key := "identity-" + u.ID.String() + "-" + u.StripeIdentitySessionID
		if resetPending {
			key += "-reset-" + strconv.FormatInt(time.Now().UnixNano(), 36)
		}
		sess, err := stripe.CreateSession(ctx, u.ID.String(), returnURL, key)
		if err != nil {
			return stripeFailure(ctx, err)
		}
		if !stripeHostedURL(sess.URL) {
			return badStripeLink(ctx)
		}
		user, err = repos.SaveIdentitySession(ctx, tx, userID, sess.ID)
		if err != nil {
			return err
		}
		link = sess.URL
		return repos.AddAudit(ctx, tx, userID, "user.identity_verification_started", "user", userID, map[string]any{})
	})
	return user, link, err
}

// StartReset is Start for someone who can't give a second factor: they have
// entered their password (challengeToken is what login answered) and support has
// asked for their two-factor to be reset. done means the check has passed and
// two-factor is off, so they can sign in again. With neither a link nor done,
// Stripe is still working on the check.
func (s *IdentityService) StartReset(ctx context.Context, challengeToken string) (link string, done bool, err error) {
	if s.mfa == nil {
		return "", false, apierr.Unavailable("Two-factor resets are not available.")
	}
	_, userID, err := s.mfa.ChallengeClaims(challengeToken)
	if err != nil {
		return "", false, err
	}
	finished := func() (bool, error) {
		on, err := repos.MFAEnabled(ctx, s.pool, userID)
		return !on, err
	}
	_, pending, err := repos.PendingMFAReset(ctx, s.pool, userID)
	if err != nil {
		return "", false, err
	}
	if !pending {
		if done, err := finished(); err != nil || done {
			return "", done, err // the webhook got here first
		}
		return "", false, apierr.Conflict("There is no two-factor reset to finish. Contact support to ask for one.")
	}
	_, link, err = s.start(ctx, userID, s.loginURL)
	if err != nil {
		return "", false, err
	}
	done, err = finished()
	return link, done, err
}

// Refresh asks Stripe for the current session status. The profile page calls
// it when the user comes back from Stripe, in case the webhook hasn't arrived.
func (s *IdentityService) Refresh(ctx context.Context, userID uuid.UUID) (models.User, error) {
	u, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.User{}, apierr.Unauthorized("Account not found.")
	}
	stripe, _ := s.stripeConfig()
	if err != nil || stripe == nil || u.StripeIdentitySessionID == "" {
		return u, err
	}
	if u.KYCStatus == models.KYCVerified && !s.resetPending(ctx, s.pool, userID) {
		return u, nil
	}
	sess, err := stripe.GetSession(ctx, u.StripeIdentitySessionID)
	if err != nil {
		// The stored status is still correct as of the last webhook.
		var apiErr *stripeidentity.APIError
		if errors.As(err, &apiErr) {
			slog.ErrorContext(ctx, "stripe identity refresh failed", "status", apiErr.Status)
		} else {
			slog.ErrorContext(ctx, "stripe identity refresh failed", "err", err)
		}
		return u, nil
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		u, err = s.applySession(ctx, tx, u, sess)
		return err
	})
	return u, err
}

// HandleWebhook applies a signed Stripe event. Events that aren't about a
// known verification session are acknowledged and ignored. The body is not
// stored.
func (s *IdentityService) HandleWebhook(ctx context.Context, body []byte, signature string) error {
	_, webhookSecret := s.stripeConfig()
	if webhookSecret == "" {
		if !s.allowUnsignedWebhooks {
			return apierr.Unauthorized("Webhook signature is not configured.")
		}
	} else if !stripeidentity.ValidSignature(webhookSecret, signature, body, s.now()) {
		return apierr.Unauthorized("Invalid Stripe signature.")
	}
	ev, err := stripeidentity.ParseEvent(body)
	if err != nil {
		return apierr.BadRequest("Invalid Stripe event.")
	}
	if ev.SessionID == "" {
		return nil
	}
	user, err := repos.GetUserByStripeIdentitySession(ctx, s.pool, ev.SessionID)
	if errors.Is(err, repos.ErrNotFound) {
		slog.InfoContext(ctx, "stripe identity webhook for unknown session", "type", ev.Type)
		return nil
	}
	if err != nil {
		return err
	}
	next, changed := stripeidentity.NextKYC(user.KYCStatus, ev)
	verified := ev.Type == stripeidentity.EventVerified
	if !changed && !verified {
		return nil
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// An account verified before stays verified, but the check may be the one
		// that finishes a two-factor reset.
		if verified && s.mfa != nil {
			if err := s.mfa.completeResetIfFresh(ctx, tx, user.ID, ev.SessionID); err != nil {
				return err
			}
		}
		if !changed {
			return nil
		}
		_, err := s.apply(ctx, tx, user, ev.SessionID, next, ev.LastError)
		return err
	})
}

func (s *IdentityService) applySession(ctx context.Context, tx pgx.Tx, u models.User, sess stripeidentity.Session) (models.User, error) {
	if sess.Status == stripeidentity.StatusVerified && s.mfa != nil {
		if err := s.mfa.completeResetIfFresh(ctx, tx, u.ID, sess.ID); err != nil {
			return u, err
		}
	}
	next, changed := stripeidentity.KYCForSession(u.KYCStatus, sess)
	if !changed {
		return u, nil
	}
	return s.apply(ctx, tx, u, sess.ID, next, sess.LastError)
}

func (s *IdentityService) apply(ctx context.Context, tx pgx.Tx, u models.User, sessionID, next, errorCode string) (models.User, error) {
	updated, err := repos.ApplyIdentityStatus(ctx, tx, sessionID, next, errorCode)
	if errors.Is(err, repos.ErrNotFound) {
		// The user started a newer session in the meantime.
		return u, nil
	}
	if err != nil {
		return models.User{}, err
	}
	return updated, repos.AddAudit(ctx, tx, updated.ID, "user.identity_verification", "user", updated.ID, map[string]any{
		"from": u.KYCStatus,
		"to":   next,
	})
}

func stripeFailure(ctx context.Context, err error) error {
	var apiErr *stripeidentity.APIError
	if errors.As(err, &apiErr) {
		body := apiErr.Body
		if len(body) > 200 {
			body = body[:200]
		}
		slog.ErrorContext(ctx, "stripe identity request failed", "status", apiErr.Status, "body", body)
	} else {
		slog.ErrorContext(ctx, "stripe identity request failed", "err", err)
	}
	return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Stripe couldn't start identity verification. Try again shortly.")
}

// badStripeLink refuses a link that isn't Stripe's. The URL itself is not
// logged: it is a single-use credential for the user's session.
func badStripeLink(ctx context.Context) error {
	slog.ErrorContext(ctx, "stripe identity url rejected")
	return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Stripe returned an unexpected verification link.")
}

func stripeHostedURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "verify.stripe.com" || strings.HasSuffix(host, ".stripe.com")
}

// resetPending reports whether support has asked for a two-factor reset that waits on verification.
func (s *IdentityService) resetPending(ctx context.Context, db repos.DBTX, userID uuid.UUID) bool {
	_, found, err := repos.PendingMFAReset(ctx, db, userID)
	return err == nil && found
}
