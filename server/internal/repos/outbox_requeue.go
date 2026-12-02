package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// RequeueFailedEmails puts failed outbox rows back in the queue with a fresh
// set of attempts. Only rows that are failed and newer than since are touched:
// ids limits it to those rows, otherwise templateKey picks every such row of
// one template. It returns the ids it requeued, at most limit.
func RequeueFailedEmails(ctx context.Context, db DBTX, ids []uuid.UUID, templateKey string, since time.Time, limit int) ([]uuid.UUID, error) {
	if ids == nil {
		ids = []uuid.UUID{}
	}
	rows, err := db.Query(ctx, `
		UPDATE email_outbox SET status = 'pending', attempts = 0, last_error = '', send_after = now()
		WHERE id IN (
		    SELECT id FROM email_outbox
		    WHERE status = 'failed' AND created_at > $3
		      AND (CASE WHEN cardinality($1::uuid[]) > 0 THEN id = ANY($1) ELSE template_key = $2 END)
		    ORDER BY created_at
		    LIMIT $4
		    FOR UPDATE SKIP LOCKED)
		RETURNING id`, ids, templateKey, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
