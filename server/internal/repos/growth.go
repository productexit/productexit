package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// ---- newsletter -----------------------------------------------------------

// NewsletterSubscriber is one signup.
type NewsletterSubscriber struct {
	ID               uuid.UUID
	Email            string
	ConfirmedAt      *time.Time
	UnsubscribedAt   *time.Time
	SuppressedAt     *time.Time
	SuppressedReason string
}

// Active reports whether the address currently receives the digest.
// A hard bounce or complaint suppresses it without counting as an unsubscribe.
func (s NewsletterSubscriber) Active() bool {
	return s.ConfirmedAt != nil && s.UnsubscribedAt == nil && s.SuppressedAt == nil
}

// SubscribeRequest records a signup awaiting confirmation. It reports false,
// changing nothing, when the address is already subscribed. An address that
// unsubscribed stays unsubscribed until the new link is opened.
func SubscribeRequest(ctx context.Context, db DBTX, email, source, tokenHash string, expires time.Time) (bool, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO newsletter_subscribers (email, source, confirm_token_hash, confirm_expires_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (email) DO UPDATE SET confirm_token_hash = $3, confirm_expires_at = $4
		WHERE newsletter_subscribers.confirmed_at IS NULL OR newsletter_subscribers.unsubscribed_at IS NOT NULL`,
		email, source, tokenHash, expires)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ConfirmSubscriber spends a confirmation token and returns the address.
func ConfirmSubscriber(ctx context.Context, db DBTX, tokenHash string) (string, error) {
	var email string
	err := db.QueryRow(ctx, `
		UPDATE newsletter_subscribers
		SET confirmed_at = now(), unsubscribed_at = NULL, confirm_token_hash = NULL, confirm_expires_at = NULL
		WHERE confirm_token_hash = $1 AND confirm_expires_at > now()
		RETURNING email`, tokenHash).Scan(&email)
	return email, translate(err)
}

// OptInAccountByEmail turns the digest on for the account with this address, if any.
func OptInAccountByEmail(ctx context.Context, db DBTX, email string) error {
	_, err := db.Exec(ctx, `UPDATE users SET notify_digest = true, updated_at = now()
		WHERE lower(email) = $1 AND deleted_at IS NULL`, email)
	return err
}

// GetSubscriber loads a signup by address.
func GetSubscriber(ctx context.Context, db DBTX, email string) (NewsletterSubscriber, error) {
	var s NewsletterSubscriber
	err := db.QueryRow(ctx, `
		SELECT id, email, confirmed_at, unsubscribed_at, suppressed_at, COALESCE(suppressed_reason, '')
		FROM newsletter_subscribers WHERE email = $1`, email).
		Scan(&s.ID, &s.Email, &s.ConfirmedAt, &s.UnsubscribedAt, &s.SuppressedAt, &s.SuppressedReason)
	return s, translate(err)
}

// UnsubscribeSubscriber stops the digest for a signup. Repeating it is harmless.
func UnsubscribeSubscriber(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE newsletter_subscribers
		SET unsubscribed_at = COALESCE(unsubscribed_at, now()), confirm_token_hash = NULL, confirm_expires_at = NULL
		WHERE id = $1`, id)
	return err
}

// UnsubscribeAccountEmail stops the signup that shares an account's address.
func UnsubscribeAccountEmail(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE newsletter_subscribers
		SET unsubscribed_at = COALESCE(unsubscribed_at, now()), confirm_token_hash = NULL, confirm_expires_at = NULL
		WHERE email = (SELECT lower(email) FROM users WHERE id = $1)`, userID)
	return err
}

// PruneUnconfirmedSubscribers deletes signups never confirmed.
func PruneUnconfirmedSubscribers(ctx context.Context, db DBTX, cutoff time.Time) error {
	_, err := db.Exec(ctx, `DELETE FROM newsletter_subscribers
		WHERE confirmed_at IS NULL AND created_at < $1 AND COALESCE(confirm_expires_at, created_at) < now()`, cutoff)
	return err
}

// ---- weekly digest --------------------------------------------------------

// ClaimDigestIssue creates the week's issue. It reports false when it already
// exists; a concurrent claim waits for the first to commit.
func ClaimDigestIssue(ctx context.Context, db DBTX, week string, coversTo time.Time) (bool, error) {
	tag, err := db.Exec(ctx, `INSERT INTO newsletter_issues (week, covers_to) VALUES ($1::date, $2) ON CONFLICT (week) DO NOTHING`, week, coversTo)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// PreviousDigestCutoff is the newest covers_to of an issue before week, if any.
func PreviousDigestCutoff(ctx context.Context, db DBTX, week string) (*time.Time, error) {
	var at *time.Time
	err := db.QueryRow(ctx, `SELECT max(covers_to) FROM newsletter_issues WHERE week < $1::date`, week).Scan(&at)
	return at, err
}

// DigestListingIDs picks the listings that became public in (since, until],
// best first: paid plans, then verified revenue, completeness and photos. A
// channel can't have a tech stack or metrics, so it isn't marked down for them.
func DigestListingIDs(ctx context.Context, db DBTX, since, until time.Time, limit int) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.status = 'published'
		  AND COALESCE(l.public_at, l.published_at) > $1 AND COALESCE(l.public_at, l.published_at) <= $2
		ORDER BY `+planRankSQL+` DESC,
		         `+verifiedSQL(models.VerificationRevenue)+` DESC,
		         ((p.tagline <> '')::int + (p.description <> '')::int + (l.sale_reason <> '')::int
		          + (p.logo_file <> '')::int + (cardinality(p.tech_stack) > 0 OR NOT `+notChannelSQL+`)::int + (p.video_url <> '')::int
		          + (EXISTS (SELECT 1 FROM product_metrics m WHERE m.product_id = p.id) OR NOT `+notChannelSQL+`)::int) DESC,
		         (SELECT count(*) FROM product_images i WHERE i.product_id = p.id) DESC,
		         l.published_at DESC, l.id
		LIMIT $3`, since, until, limit)
	if err != nil {
		return nil, err
	}
	return scanIDs(rows)
}

// DigestQueue is one issue's email, ready to copy to every recipient.
type DigestQueue struct {
	TemplateKey string
	Week        string
	Data        []byte
	Start       time.Time
	// PerMinute spreads the emails out: this many become due each minute.
	PerMinute int
}

// digestRecipientsSQL is the CTEs behind who an issue goes to: every account that
// wants the digest, and every active subscriber without such an account.
const digestRecipientsSQL = `accounts AS (
			SELECT users.id, lower(users.email) AS email FROM users
			WHERE users.email_verified_at IS NOT NULL AND users.suspended_at IS NULL AND users.deleted_at IS NULL
			  AND users.email_suppressed_at IS NULL
			  AND ` + digestWantedSQL + `
		), recipients AS (
			SELECT id AS user_id, NULL::uuid AS subscriber_id, id::text AS key FROM accounts
			UNION ALL
			SELECT NULL, s.id, 's-' || s.id::text FROM newsletter_subscribers s
			WHERE s.confirmed_at IS NOT NULL AND s.unsubscribed_at IS NULL AND s.suppressed_at IS NULL
			  AND NOT EXISTS (SELECT 1 FROM accounts a WHERE a.email = s.email)
		)`

// QueueDigest writes an outbox row for every account that wants the digest and
// every active subscriber without such an account, staggered into batches.
func QueueDigest(ctx context.Context, db DBTX, q DigestQueue) (int, error) {
	tag, err := db.Exec(ctx, `
		WITH `+digestRecipientsSQL+`, numbered AS (
			SELECT *, row_number() OVER (ORDER BY key) - 1 AS n FROM recipients
		)
		INSERT INTO email_outbox (user_id, subscriber_id, template_key, data, dedupe_key, send_after)
		SELECT user_id, subscriber_id, $1::text, $2::jsonb, $1::text || ':' || $3::text || ':' || key,
		       $4::timestamptz + make_interval(mins => (n / $5::int)::int)
		FROM numbered
		ON CONFLICT (dedupe_key) DO NOTHING`,
		q.TemplateKey, q.Data, q.Week, q.Start, q.PerMinute)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// SetDigestRecipients records how many emails an issue queued.
func SetDigestRecipients(ctx context.Context, db DBTX, week string, n int) error {
	_, err := db.Exec(ctx, `UPDATE newsletter_issues SET recipients = $2 WHERE week = $1::date`, week, n)
	return err
}

// NewsletterOverview counts the digest's signups by where they came from, who
// the next issue would reach, and the last issue sent, if any.
func NewsletterOverview(ctx context.Context, db DBTX) (models.NewsletterOverview, error) {
	out := models.NewsletterOverview{Sources: []models.NewsletterSource{}}
	if err := db.QueryRow(ctx, `WITH `+digestRecipientsSQL+` SELECT count(*)::int FROM recipients`).Scan(&out.NextIssueRecipients); err != nil {
		return out, err
	}
	var last models.NewsletterIssue
	err := db.QueryRow(ctx, `SELECT week::text, recipients FROM newsletter_issues ORDER BY week DESC LIMIT 1`).Scan(&last.Week, &last.Recipients)
	switch {
	case err == nil:
		out.LastIssue = &last
	case !errors.Is(err, pgx.ErrNoRows):
		return out, err
	}
	rows, err := db.Query(ctx, `
		SELECT source,
		       (count(*) FILTER (WHERE confirmed_at IS NOT NULL AND unsubscribed_at IS NULL AND suppressed_at IS NULL))::int AS active,
		       (count(*) FILTER (WHERE confirmed_at IS NULL AND unsubscribed_at IS NULL))::int,
		       (count(*) FILTER (WHERE unsubscribed_at IS NOT NULL))::int
		FROM newsletter_subscribers GROUP BY source ORDER BY active DESC, source`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var s models.NewsletterSource
		if err := rows.Scan(&s.Source, &s.Active, &s.Waiting, &s.Unsubscribed); err != nil {
			return out, err
		}
		out.Sources = append(out.Sources, s)
	}
	return out, rows.Err()
}
