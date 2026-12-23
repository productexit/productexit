package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Decisions on a channel's revenue review.
const (
	ChannelReviewApprove = "approve"
	ChannelReviewDecline = "decline"
)

var errChannelReviewNotFound = apierr.NotFound("Revenue review not found.")

// ChannelReviews lists revenue reviews of social channels. An empty status
// means the pending ones. Admins only: the exports are private financial records.
func (s *AdminService) ChannelReviews(ctx context.Context, actorID uuid.UUID, status string) ([]models.AdminChannelReview, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return nil, err
	}
	switch status {
	case "":
		status = models.ChannelReviewPending
	case models.ChannelReviewPending, models.ChannelReviewApproved, models.ChannelReviewDeclined:
	default:
		return nil, apierr.Validation("Status must be pending, approved or declined.")
	}
	return repos.AdminChannelReviews(ctx, s.pool, status)
}

// ChannelReviewFile returns an uploaded export to an admin and audits it.
func (s *AdminService) ChannelReviewFile(ctx context.Context, actorID, reviewID, fileID uuid.UUID) (repos.NewAttachment, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return repos.NewAttachment{}, err
	}
	f, err := repos.ChannelReviewFile(ctx, s.pool, reviewID, fileID)
	if errors.Is(err, repos.ErrNotFound) {
		return f, apierr.NotFound("That file is no longer available.")
	}
	if err != nil {
		return f, err
	}
	return f, repos.AddAudit(ctx, s.pool, actorID, "channel_review.file_downloaded", "channel_revenue_review", reviewID,
		map[string]any{"fileId": fileID})
}

// DecideChannelReview approves or declines a pending revenue review and tells
// the seller. Approval never touches product_verifications: it is a person's
// check on a date, not verified revenue.
func (s *AdminService) DecideChannelReview(ctx context.Context, actorID, reviewID uuid.UUID, decision, reason string) (models.AdminChannelReview, error) {
	var none models.AdminChannelReview
	if err := s.Authorize(ctx, actorID); err != nil {
		return none, err
	}
	reason = strings.TrimSpace(reason)
	var status string
	switch decision {
	case ChannelReviewApprove:
		status, reason = models.ChannelReviewApproved, "" // the reason is only for a decline
	case ChannelReviewDecline:
		status = models.ChannelReviewDeclined
		if err := checkLen("A reason", reason, 1, 1000); err != nil {
			return none, err
		}
	default:
		return none, apierr.Validation("Decision must be approve or decline.")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		r, err := repos.LockChannelReview(ctx, tx, reviewID)
		if errors.Is(err, repos.ErrNotFound) {
			return errChannelReviewNotFound
		}
		if err != nil {
			return err
		}
		if r.Status != models.ChannelReviewPending {
			return apierr.Conflict("This review isn't waiting any more. Reload the page.")
		}
		if err := repos.DecideChannelReview(ctx, tx, reviewID, actorID, status, reason); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "channel_review."+status, "channel_revenue_review", reviewID,
			map[string]any{"productId": r.ProductID, "reason": reason}); err != nil {
			return err
		}
		n := notice{
			userID: r.SellerID, key: emailtpl.ChannelReviewApproved, dedupe: reviewID.String(), path: studioListingPath(r.ProductID),
			title: "Revenue reviewed for " + r.ProductName, body: "Your listing shows the date of our review.",
			data: map[string]string{"Listing": r.ProductName},
		}
		if status == models.ChannelReviewDeclined {
			n.key = emailtpl.ChannelReviewDeclined
			n.title, n.body = "Revenue review declined for "+r.ProductName, plainPreview(reason, 140)
			n.data["Reason"] = reason
		}
		return enqueue(ctx, tx, n)
	})
	if err != nil {
		return none, err
	}
	return repos.AdminChannelReview(ctx, s.pool, reviewID)
}

// ChannelListings is the admin view of platform_settings.channel_listings_enabled.
type ChannelListings struct {
	Enabled bool `json:"enabled"`
}

// ChannelListings returns whether social channels can be listed. Admins only.
func (s *AdminService) ChannelListings(ctx context.Context, actorID uuid.UUID) (ChannelListings, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return ChannelListings{}, err
	}
	on, err := channelListingsEnabled(ctx, s.pool)
	return ChannelListings{Enabled: on}, err
}

// SetChannelListings turns new social channels on or off and audits the
// change. Channels already live stay live. Admins only.
func (s *AdminService) SetChannelListings(ctx context.Context, actorID uuid.UUID, enabled bool) (ChannelListings, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return ChannelListings{}, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		before, err := channelListingsEnabled(ctx, tx)
		if err != nil {
			return err
		}
		if err := repos.SetSetting(ctx, tx, "channel_listings_enabled", enabled); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "settings.channel_listings_changed", "platform_setting", uuid.Nil,
			map[string]any{"key": "channel_listings_enabled", "from": before, "to": enabled})
	})
	return ChannelListings{Enabled: enabled}, err
}
