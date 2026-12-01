package repos

import (
	"context"
	"time"
)

// OutboxCounts is the state of the email outbox, for monitoring.
type OutboxCounts struct {
	Pending, Due, Failed int64
	OldestDueAge         time.Duration
}

// EmailOutboxCounts counts waiting and failed emails.
func EmailOutboxCounts(ctx context.Context, db DBTX) (OutboxCounts, error) {
	var c OutboxCounts
	var age float64
	err := db.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'pending'),
		       count(*) FILTER (WHERE status = 'pending' AND send_after <= now()),
		       count(*) FILTER (WHERE status = 'failed'),
		       COALESCE(EXTRACT(EPOCH FROM now() - min(send_after)
		                FILTER (WHERE status = 'pending' AND send_after <= now())), 0)::float8
		FROM email_outbox
		WHERE status IN ('pending', 'failed')`).Scan(&c.Pending, &c.Due, &c.Failed, &age)
	if err != nil {
		return OutboxCounts{}, err
	}
	c.OldestDueAge = time.Duration(age * float64(time.Second))
	return c, nil
}
