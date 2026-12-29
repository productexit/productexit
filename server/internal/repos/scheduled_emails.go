package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

const scheduledEmailColumns = `id, kind, send_at, status, recipients, note, finished_at`

func scanScheduledEmail(row pgx.Row) (models.ScheduledEmail, error) {
	var e models.ScheduledEmail
	err := row.Scan(&e.ID, &e.Kind, &e.SendAt, &e.Status, &e.Recipients, &e.Note, &e.FinishedAt)
	return e, translate(err)
}

// ScheduledEmails lists the waiting sends, soonest first, then the latest finished ones.
func ScheduledEmails(ctx context.Context, db DBTX, finished int) ([]models.ScheduledEmail, error) {
	rows, err := db.Query(ctx, `
		(SELECT `+scheduledEmailColumns+` FROM scheduled_emails WHERE status = 'scheduled' ORDER BY send_at)
		UNION ALL
		(SELECT `+scheduledEmailColumns+` FROM scheduled_emails WHERE status <> 'scheduled' ORDER BY finished_at DESC, id LIMIT $1)`, finished)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ScheduledEmail{}
	for rows.Next() {
		e, err := scanScheduledEmail(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// InsertScheduledEmail queues a send. It returns ErrNotFound when one of that
// kind already waits on the same UTC day.
func InsertScheduledEmail(ctx context.Context, db DBTX, actorID uuid.UUID, kind string, sendAt time.Time) (models.ScheduledEmail, error) {
	return scanScheduledEmail(db.QueryRow(ctx, `
		INSERT INTO scheduled_emails (kind, send_at, created_by) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING RETURNING `+scheduledEmailColumns, kind, sendAt, actorID))
}

// CancelScheduledEmail stops a send that hasn't gone out, or returns ErrNotFound.
func CancelScheduledEmail(ctx context.Context, db DBTX, id uuid.UUID) (models.ScheduledEmail, error) {
	return scanScheduledEmail(db.QueryRow(ctx, `
		UPDATE scheduled_emails SET status = 'cancelled', finished_at = now()
		WHERE id = $1 AND status = 'scheduled' RETURNING `+scheduledEmailColumns, id))
}

// DueScheduledEmails lists the sends whose time has come.
func DueScheduledEmails(ctx context.Context, db DBTX, now time.Time) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT id FROM scheduled_emails WHERE status = 'scheduled' AND send_at <= $1 ORDER BY send_at`, now)
	if err != nil {
		return nil, err
	}
	return scanIDs(rows)
}

// LockScheduledEmail locks a send that is still waiting. It returns ErrNotFound
// when it was cancelled or sent, or another instance is sending it.
func LockScheduledEmail(ctx context.Context, tx DBTX, id uuid.UUID) (models.ScheduledEmail, error) {
	return scanScheduledEmail(tx.QueryRow(ctx, `
		SELECT `+scheduledEmailColumns+` FROM scheduled_emails
		WHERE id = $1 AND status = 'scheduled' FOR UPDATE SKIP LOCKED`, id))
}

// FinishScheduledEmail records how a send ended.
func FinishScheduledEmail(ctx context.Context, tx DBTX, id uuid.UUID, status string, recipients int, note string) error {
	_, err := tx.Exec(ctx, `
		UPDATE scheduled_emails SET status = $2, recipients = $3, note = $4, finished_at = now() WHERE id = $1`,
		id, status, recipients, note)
	return err
}

// EmailsQueuedInTx counts the emails of one template that this transaction put
// in the outbox to send (created_at is the transaction's start). Skipped ones
// don't count.
func EmailsQueuedInTx(ctx context.Context, tx DBTX, templateKey string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*)::int FROM email_outbox
		WHERE template_key = $1 AND status = 'pending' AND created_at = now()`, templateKey).Scan(&n)
	return n, err
}

// DigestIssuedOn reports whether a digest was already made on a UTC date.
func DigestIssuedOn(ctx context.Context, db DBTX, date string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM newsletter_issues WHERE week = $1::date)`, date).Scan(&ok)
	return ok, err
}

// DigestReach counts the people an issue would go to.
func DigestReach(ctx context.Context, db DBTX) (int, error) {
	var n int
	err := db.QueryRow(ctx, `WITH `+digestRecipientsSQL+` SELECT count(*)::int FROM recipients`).Scan(&n)
	return n, err
}

// ReportReach counts the listings whose sellers would get a report.
func ReportReach(ctx context.Context, db DBTX) (int, error) {
	var n int
	err := db.QueryRow(ctx, `
		SELECT count(*)::int FROM listings l JOIN products p ON p.id = l.product_id JOIN users u ON u.id = p.owner_id
		WHERE l.status = 'published' AND u.suspended_at IS NULL AND u.notify_reports AND u.email_suppressed_at IS NULL`).Scan(&n)
	return n, err
}
