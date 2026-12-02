package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/repos"
)

const (
	// requeueMaxAge keeps stale mail (offers, auctions that moved on) out of a
	// requeue: the dedupe key stops a fresh email for the same event, so an old
	// one would arrive late and wrong.
	requeueMaxAge = 7 * 24 * time.Hour
	// requeueBatchLimit caps one call; repeat it for more.
	requeueBatchLimit = 500
)

// RequeueEmailsInput picks failed outbox rows: either ids (one row or a few)
// or every failed row of one template.
type RequeueEmailsInput struct {
	IDs      []uuid.UUID `json:"ids"`
	Template string      `json:"template"`
}

// RequeueEmailsResult says how many rows went back in the queue.
type RequeueEmailsResult struct {
	Requeued int `json:"requeued"`
}

// RequeueFailedEmails returns failed outbox rows to pending with their
// attempts reset, so the sender tries them again. Only rows that are failed
// and created in the last seven days move; anything else is left as it is.
// Each requeued row is audited as email.requeued (ids and template only,
// never the recipient).
func (s *AdminService) RequeueFailedEmails(ctx context.Context, actorID uuid.UUID, in RequeueEmailsInput) (RequeueEmailsResult, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return RequeueEmailsResult{}, err
	}
	in.Template = strings.TrimSpace(in.Template)
	switch {
	case len(in.IDs) > 0 && in.Template != "":
		return RequeueEmailsResult{}, apierr.Validation("Give either ids or a template, not both.")
	case len(in.IDs) > requeueBatchLimit:
		return RequeueEmailsResult{}, apierr.Validation("Requeue at most 500 emails at a time.")
	case len(in.IDs) == 0 && in.Template == "":
		return RequeueEmailsResult{}, apierr.Validation("Give the ids of the emails, or a template.")
	case in.Template != "":
		if _, err := s.templateDef(in.Template); err != nil {
			return RequeueEmailsResult{}, apierr.Validation("That isn't an email template.")
		}
	}
	var out RequeueEmailsResult
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ids, err := repos.RequeueFailedEmails(ctx, tx, in.IDs, in.Template, time.Now().Add(-requeueMaxAge), requeueBatchLimit)
		if err != nil {
			return err
		}
		bulk := in.Template != ""
		for _, id := range ids {
			data := map[string]any{"bulk": bulk}
			if bulk {
				data["template"] = in.Template
			}
			if err := repos.AddAudit(ctx, tx, actorID, "email.requeued", "email_outbox", id, data); err != nil {
				return err
			}
		}
		out.Requeued = len(ids)
		return nil
	})
	return out, err
}
