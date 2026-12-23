package service

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// WithDeals lets staff open and resolve deal disputes.
func (s *AdminService) WithDeals(d *DealService) *AdminService {
	s.deals = d
	return s
}

var errDisputeNotFound = apierr.NotFound("Dispute not found.")

// Disputes lists disputes, oldest first. status is open, resolved, or empty for all.
func (s *AdminService) Disputes(ctx context.Context, actorID uuid.UUID, status, cursor string) (models.AdminDisputePage, error) {
	if _, err := s.AuthorizeStaff(ctx, actorID); err != nil {
		return models.AdminDisputePage{}, err
	}
	if status != "" && status != "open" && status != "resolved" {
		return models.AdminDisputePage{}, apierr.Validation("Status must be open or resolved.")
	}
	return repos.AdminDisputes(ctx, s.pool, status, cursor, 50)
}

// DisputeDetail returns a dispute with the whole deal room. Each view is
// written to the audit log, since deal rooms are otherwise private to the parties.
func (s *AdminService) DisputeDetail(ctx context.Context, actorID, disputeID uuid.UUID) (models.AdminDisputeDetail, error) {
	role, err := s.AuthorizeStaff(ctx, actorID)
	if err != nil {
		return models.AdminDisputeDetail{}, err
	}
	var out models.AdminDisputeDetail
	row, err := repos.AdminDispute(ctx, s.pool, disputeID)
	if errors.Is(err, repos.ErrNotFound) {
		return out, errDisputeNotFound
	}
	if err != nil {
		return out, err
	}
	out.AdminDisputeRow = row
	if s.deals == nil {
		return out, errors.New("admin service has no deal service")
	}
	if out.Deal, err = s.deals.StaffDeal(ctx, row.DealID); err != nil {
		return out, err
	}
	if out.Documents, err = titled(repos.StaffExecutedDocuments(ctx, s.pool, row.DealID)); err != nil {
		return out, err
	}
	if out.Notes, err = repos.DisputeNotes(ctx, s.pool, disputeID); err != nil {
		return out, err
	}
	if out.BuyerCheck, err = repos.PartyCheckFor(ctx, s.pool, row.Buyer.ID); err != nil {
		return out, err
	}
	if out.SellerCheck, err = repos.PartyCheckFor(ctx, s.pool, row.Seller.ID); err != nil {
		return out, err
	}
	funded, err := repos.DealFundedAt(ctx, s.pool, row.DealID)
	if err != nil {
		return out, err
	}
	out.Funded = funded != nil || out.Deal.Escrow != nil
	out.CanResolve = role == models.RoleAdmin && row.Status == "open"
	return out, repos.AddAudit(ctx, s.pool, actorID, "deal.staff_viewed", "deal", row.DealID, map[string]any{"disputeId": disputeID})
}

// AddDisputeNote adds a note. Internal notes stay with staff; notes visible to
// the parties join the deal timeline and are emailed to both of them.
func (s *AdminService) AddDisputeNote(ctx context.Context, actorID, disputeID uuid.UUID, body, visibility string) error {
	if _, err := s.AuthorizeStaff(ctx, actorID); err != nil {
		return err
	}
	body = strings.TrimSpace(body)
	if err := checkLen("Note", body, 1, 4000); err != nil {
		return err
	}
	if visibility != models.NoteInternal && visibility != models.NoteParties {
		return apierr.Validation("Visibility must be internal or parties.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		dealID, err := repos.DisputeDealID(ctx, tx, disputeID)
		if errors.Is(err, repos.ErrNotFound) {
			return errDisputeNotFound
		}
		if err != nil {
			return err
		}
		// The note refers to the deal and the dispute: lock them in that order.
		if _, err := repos.LockDeal(ctx, tx, dealID); err != nil {
			return err
		}
		id, err := repos.AddDisputeNote(ctx, tx, disputeID, dealID, actorID, body, visibility)
		if err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "deal.dispute_note", "deal", dealID,
			map[string]any{"disputeId": disputeID, "visibility": visibility}); err != nil {
			return err
		}
		if visibility != models.NoteParties {
			return nil
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.DealSupportMessage, to: []string{"buyer", "seller"}, suffix: ":" + strconv.FormatInt(id, 10),
			title: "Product Exit support wrote on {Listing}", body: plainPreview(body, 140),
			extra: map[string]string{"Message": body},
		})
	})
}

// ResolveDispute resolves a dispute with an outcome. Admin only.
func (s *AdminService) ResolveDispute(ctx context.Context, actorID, disputeID uuid.UUID, outcome, note string) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	if s.deals == nil {
		return errors.New("admin service has no deal service")
	}
	return s.deals.ResolveDispute(ctx, actorID, disputeID, outcome, note)
}

// MessageReports lists reported messages with their context. status is open or closed.
func (s *AdminService) MessageReports(ctx context.Context, actorID uuid.UUID, status string) ([]models.ReportedMessage, error) {
	if _, err := s.AuthorizeStaff(ctx, actorID); err != nil {
		return nil, err
	}
	if status != "open" && status != "closed" {
		return nil, apierr.Validation("Status must be open or closed.")
	}
	ids, err := repos.ReportedMessageIDs(ctx, s.pool, status, 50)
	if err != nil {
		return nil, err
	}
	out := make([]models.ReportedMessage, 0, len(ids))
	for _, id := range ids {
		m, err := repos.ReportedMessage(ctx, s.pool, id)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

var errNoOpenReports = apierr.Conflict("This message has no open reports.")

// ResolveMessageReport decides every open report on one message together.
// suspend_sender uses the normal suspension flow, which needs a reason the
// sender will see.
func (s *AdminService) ResolveMessageReport(ctx context.Context, actorID, messageID uuid.UUID, action, reason string) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	if !slices.Contains([]string{models.ReportDismiss, models.ReportRemoveMessage, models.ReportSuspendSender}, action) {
		return apierr.Validation("Action must be dismiss, remove_message, or suspend_sender.")
	}
	reason = strings.TrimSpace(reason)
	if action == models.ReportSuspendSender && reason == "" {
		return apierr.Validation("Give a reason. The sender will see it.")
	}
	if action == models.ReportSuspendSender {
		// First, so a refused suspension leaves the report open to decide again.
		if err := s.suspendReportedSender(ctx, actorID, messageID, reason); err != nil {
			return err
		}
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, listingName, err := repos.ChatMessageSender(ctx, tx, messageID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Message not found.")
		}
		if err != nil {
			return err
		}
		if action != models.ReportDismiss {
			if err := repos.RemoveChatMessage(ctx, tx, messageID, actorID); err != nil {
				return err
			}
		}
		reporters, err := repos.CloseMessageReports(ctx, tx, messageID, actorID, action)
		if err != nil {
			return err
		}
		if len(reporters) == 0 {
			return errNoOpenReports
		}
		if err := repos.AddAudit(ctx, tx, actorID, "message.report_"+action, "conversation_message", messageID,
			map[string]any{"reports": len(reporters)}); err != nil {
			return err
		}
		if action == models.ReportDismiss {
			return nil
		}
		for _, reporter := range reporters {
			if err := repos.InsertNotification(ctx, tx, repos.NewNotification{
				UserID: reporter, Kind: "report_actioned", Title: "We acted on your report",
				Body: "A message you reported on " + listingName + " was removed.", Link: "/messages",
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// suspendReportedSender suspends the sender of a message with open reports.
// A sender someone already suspended is fine: the report can still be closed.
func (s *AdminService) suspendReportedSender(ctx context.Context, actorID, messageID uuid.UUID, reason string) error {
	sender, _, err := repos.ChatMessageSender(ctx, s.pool, messageID)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.NotFound("Message not found.")
	}
	if err != nil {
		return err
	}
	if open, err := repos.HasOpenMessageReports(ctx, s.pool, messageID); err != nil {
		return err
	} else if !open {
		return errNoOpenReports
	}
	if _, err := s.Suspend(ctx, actorID, sender, reason); err != nil && !errors.Is(err, errAlreadySuspended) {
		return err
	}
	return nil
}
